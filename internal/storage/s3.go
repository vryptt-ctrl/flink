package storage

import (
	"context"
	"fmt"
	"io"
	"mime"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/feature/s3/manager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
)

const maxListAllObjects = 100000

const (
	partSize    = 8 * 1024 * 1024
	concurrency = 3
)

type S3Options struct {
	Endpoint   string
	AccessKey  string
	SecretKey  string
	Bucket     string
	RootPrefix string
}

type S3Store struct {
	client     *s3.Client
	presigner  *s3.PresignClient
	uploader   *manager.Uploader
	bucket     string
	rootPrefix string
}

func NewS3(opts S3Options) (*S3Store, error) {
	if opts.Endpoint == "" || opts.AccessKey == "" || opts.SecretKey == "" || opts.Bucket == "" {
		return nil, ErrNotConfigured
	}

	client := s3.New(s3.Options{
		Region:       "auto",
		BaseEndpoint: aws.String(strings.TrimSuffix(opts.Endpoint, "/")),
		UsePathStyle: true,
		Credentials:  credentials.NewStaticCredentialsProvider(opts.AccessKey, opts.SecretKey, ""),

		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	})

	root := ""
	if opts.RootPrefix != "" {
		root = strings.Trim(opts.RootPrefix, "/") + "/"
	}

	return &S3Store{
		client:     client,
		presigner:  s3.NewPresignClient(client),
		uploader:   manager.NewUploader(client, func(u *manager.Uploader) { u.PartSize = partSize; u.Concurrency = concurrency }),
		bucket:     opts.Bucket,
		rootPrefix: root,
	}, nil
}

func (s *S3Store) fullPrefix(prefix string) string {
	return s.rootPrefix + strings.TrimPrefix(prefix, "/")
}

func (s *S3Store) relative(key string) string {
	return strings.TrimPrefix(key, s.rootPrefix)
}

func (s *S3Store) List(ctx context.Context, prefix, continuation string) (ListResult, error) {
	full := s.fullPrefix(strings.TrimPrefix(prefix, "/"))

	input := &s3.ListObjectsV2Input{
		Bucket:    aws.String(s.bucket),
		Prefix:    aws.String(full),
		Delimiter: aws.String("/"),
	}
	if continuation != "" {
		input.ContinuationToken = aws.String(continuation)
	}

	page, err := s.client.ListObjectsV2(ctx, input)
	if err != nil {
		return ListResult{}, fmt.Errorf("list objects: %w", err)
	}

	var result ListResult
	for _, cp := range page.CommonPrefixes {
		if cp.Prefix == nil {
			continue
		}
		result.Folders = append(result.Folders, s.relative(*cp.Prefix))
	}

	for _, obj := range page.Contents {
		if obj.Key == nil {
			continue
		}
		key := s.relative(*obj.Key)

		if key == "" || strings.HasSuffix(key, "/") {
			continue
		}
		result.Objects = append(result.Objects, Object{
			Key:          key,
			Size:         aws.ToInt64(obj.Size),
			LastModified: aws.ToTime(obj.LastModified),
		})
	}

	result.NextToken = aws.ToString(page.NextContinuationToken)

	sort.Strings(result.Folders)
	sort.Slice(result.Objects, func(i, j int) bool { return result.Objects[i].Key < result.Objects[j].Key })
	return result, nil
}

func (s *S3Store) ListAll(ctx context.Context, prefix string) ([]Object, error) {
	full := s.fullPrefix(strings.TrimPrefix(prefix, "/"))

	var objects []Object
	paginator := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(s.bucket),
		Prefix: aws.String(full),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list all objects: %w", err)
		}
		for _, obj := range page.Contents {
			objects = append(objects, Object{
				Key:          s.relative(aws.ToString(obj.Key)),
				Size:         aws.ToInt64(obj.Size),
				LastModified: aws.ToTime(obj.LastModified),
			})
		}
		if len(objects) > maxListAllObjects {
			return nil, fmt.Errorf("too many objects (max %d)", maxListAllObjects)
		}
	}
	return objects, nil
}

func (s *S3Store) CreateFolder(ctx context.Context, prefix string) error {
	key := s.fullPrefix(strings.TrimPrefix(prefix, "/"))
	if !strings.HasSuffix(key, "/") {
		key += "/"
	}

	if _, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
		Body:   strings.NewReader(""),
	}); err != nil {
		return fmt.Errorf("create folder: %w", err)
	}
	return nil
}

func (s *S3Store) Upload(ctx context.Context, key string, body io.Reader, contentType string) error {
	key = s.fullPrefix(strings.TrimPrefix(key, "/"))
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	if _, err := s.uploader.Upload(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        body,
		ContentType: aws.String(contentType),
	}); err != nil {
		return fmt.Errorf("upload object: %w", err)
	}
	return nil
}

func (s *S3Store) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s.fullPrefix(strings.TrimPrefix(key, "/"))),
	})
	if err != nil {
		return nil, fmt.Errorf("get object %q: %w", key, err)
	}
	return out.Body, nil
}

func (s *S3Store) PresignGet(ctx context.Context, key, filename string, expiry time.Duration) (string, error) {
	return s.presign(ctx, key, contentDisposition(filename), "", expiry)
}

func (s *S3Store) PresignView(ctx context.Context, key string, expiry time.Duration) (string, error) {
	contentType := mime.TypeByExtension(strings.ToLower(path.Ext(key)))
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return s.presign(ctx, key, "", contentType, expiry)
}

func (s *S3Store) presign(ctx context.Context, key, disposition, contentType string, expiry time.Duration) (string, error) {
	input := &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(s.fullPrefix(strings.TrimPrefix(key, "/"))),
	}
	if disposition != "" {
		input.ResponseContentDisposition = aws.String(disposition)
	}
	if contentType != "" {
		input.ResponseContentType = aws.String(contentType)
	}

	out, err := s.presigner.PresignGetObject(ctx, input, s3.WithPresignExpires(expiry))
	if err != nil {
		return "", fmt.Errorf("presign %q: %w", key, err)
	}
	return out.URL, nil
}

func (s *S3Store) Copy(ctx context.Context, srcKey, dstKey string) error {
	src := s.fullPrefix(strings.TrimPrefix(srcKey, "/"))
	dst := s.fullPrefix(strings.TrimPrefix(dstKey, "/"))

	if _, err := s.client.CopyObject(ctx, &s3.CopyObjectInput{
		Bucket:     aws.String(s.bucket),
		Key:        aws.String(dst),
		CopySource: aws.String(copySource(s.bucket, src)),
	}); err != nil {
		return fmt.Errorf("copy object %q: %w", srcKey, err)
	}
	return nil
}

func (s *S3Store) Delete(ctx context.Context, keys ...string) error {
	for start := 0; start < len(keys); start += 1000 {
		chunk := keys[start:min(start+1000, len(keys))]

		ids := make([]types.ObjectIdentifier, len(chunk))
		for i, key := range chunk {
			ids[i] = types.ObjectIdentifier{Key: aws.String(s.fullPrefix(strings.TrimPrefix(key, "/")))}
		}

		out, err := s.client.DeleteObjects(ctx, &s3.DeleteObjectsInput{
			Bucket: aws.String(s.bucket),
			Delete: &types.Delete{Objects: ids, Quiet: aws.Bool(true)},
		})
		if err != nil {
			return fmt.Errorf("delete object: %w", err)
		}
		if len(out.Errors) > 0 {
			first := out.Errors[0]
			return fmt.Errorf("delete object %q: %s", aws.ToString(first.Key), aws.ToString(first.Message))
		}
	}
	return nil
}

func copySource(bucket, key string) string {
	segments := strings.Split(key, "/")
	for i, seg := range segments {
		segments[i] = url.PathEscape(seg)
	}
	return bucket + "/" + strings.Join(segments, "/")
}

func contentDisposition(filename string) string {
	fallback := strings.Map(func(r rune) rune {
		if r < 32 || r > 126 || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, filename)

	return fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, fallback, rfc5987Escape(filename))
}

func rfc5987Escape(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		c := value[i]
		if isAttrChar(c) {
			b.WriteByte(c)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", c)
	}
	return b.String()
}

func isAttrChar(c byte) bool {
	switch {
	case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		return true
	}
	return strings.IndexByte("!#$&+-.^_`|~", c) >= 0
}

package storage

import (
	"context"
	"io"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"
)

func newFakeS3(t *testing.T, rootPrefix string) *S3Store {
	t.Helper()

	server := httptest.NewServer(gofakes3.New(s3mem.New()).Server())
	t.Cleanup(server.Close)

	bucket := "flink-test-" + strconv.FormatInt(time.Now().UnixNano(), 10)

	store, err := NewS3(S3Options{
		Endpoint:   server.URL,
		AccessKey:  "test",
		SecretKey:  "test",
		Bucket:     bucket,
		RootPrefix: rootPrefix,
	})
	if err != nil {
		t.Fatalf("NewS3: %v", err)
	}

	if _, err := store.client.CreateBucket(context.Background(), &s3.CreateBucketInput{
		Bucket: aws.String(bucket),
	}); err != nil {
		t.Fatalf("CreateBucket: %v", err)
	}
	return store
}

func (s *S3Store) putTestObject(t *testing.T, key, body string) {
	t.Helper()
	if _, err := s.client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
		Body:   strings.NewReader(body),
	}); err != nil {
		t.Fatalf("PutObject %q: %v", key, err)
	}
}

func TestS3ListAndCreateFolder(t *testing.T) {
	store := newFakeS3(t, "")
	ctx := context.Background()

	store.putTestObject(t, "docs/a.txt", "hello")
	store.putTestObject(t, "docs/sub/b.txt", "world")
	store.putTestObject(t, "root.txt", "root")

	if err := store.CreateFolder(ctx, "baru/"); err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	if _, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(store.bucket),
		Key:    aws.String("baru/"),
	}); err != nil {
		t.Fatalf("folder marker new/ not found: %v", err)
	}

	root, err := store.List(ctx, "", "")
	if err != nil {
		t.Fatalf("List root: %v", err)
	}
	if !contains(root.Folders, "docs/") {
		t.Errorf("folder root = %v, want docs/", root.Folders)
	}
	if len(root.Objects) != 1 || root.Objects[0].Key != "root.txt" {
		t.Errorf("root objects = %+v, want only root.txt", root.Objects)
	}

	docs, err := store.List(ctx, "docs/", "")
	if err != nil {
		t.Fatalf("List docs: %v", err)
	}
	if !contains(docs.Folders, "docs/sub/") {
		t.Errorf("folder docs = %v, want docs/sub/", docs.Folders)
	}
	if len(docs.Objects) != 1 || docs.Objects[0].Key != "docs/a.txt" || docs.Objects[0].Size != 5 {
		t.Errorf("docs objects = %+v, want docs/a.txt with size 5", docs.Objects)
	}
}

func TestS3RootPrefix(t *testing.T) {
	store := newFakeS3(t, "app")
	ctx := context.Background()

	store.putTestObject(t, "app/outside.txt", "x")
	store.putTestObject(t, "other/y.txt", "y")

	res, err := store.List(ctx, "", "")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(res.Objects) != 1 || res.Objects[0].Key != "outside.txt" {
		t.Errorf("objects = %+v, want only outside.txt (relative to root prefix)", res.Objects)
	}
	if len(res.Folders) != 0 {
		t.Errorf("folders = %v, want empty (other/ is outside root prefix)", res.Folders)
	}
}

func TestS3UploadAndPresign(t *testing.T) {
	store := newFakeS3(t, "")
	ctx := context.Background()

	body := struct{ io.Reader }{strings.NewReader("halo dunia")}
	if err := store.Upload(ctx, "docs/up.txt", body, "text/plain"); err != nil {
		t.Fatalf("Upload: %v", err)
	}

	head, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(store.bucket),
		Key:    aws.String("docs/up.txt"),
	})
	if err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if got := aws.ToInt64(head.ContentLength); got != int64(len("halo dunia")) {
		t.Errorf("object size = %d, want %d", got, len("halo dunia"))
	}

	presigned, err := store.PresignGet(ctx, "docs/up.txt", "up.txt", 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignGet: %v", err)
	}
	if !strings.Contains(presigned, "docs/up.txt") || !strings.Contains(presigned, "X-Amz-Signature") {
		t.Errorf("unexpected presign URL: %s", presigned)
	}
}

func TestS3UploadMultipart(t *testing.T) {
	store := newFakeS3(t, "")
	ctx := context.Background()

	data := strings.Repeat("x", partSize+1024)
	body := struct{ io.Reader }{strings.NewReader(data)}
	if err := store.Upload(ctx, "big.bin", body, "application/octet-stream"); err != nil {
		t.Fatalf("Upload multipart: %v", err)
	}

	head, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(store.bucket),
		Key:    aws.String("big.bin"),
	})
	if err != nil {
		t.Fatalf("HeadObject: %v", err)
	}
	if got := aws.ToInt64(head.ContentLength); got != int64(len(data)) {
		t.Errorf("object size = %d, want %d", got, len(data))
	}
}

func TestS3CopyDeleteListAll(t *testing.T) {
	store := newFakeS3(t, "")
	ctx := context.Background()

	store.putTestObject(t, "docs/a.txt", "hello")
	store.putTestObject(t, "docs/sub/b.txt", "world")

	if err := store.Copy(ctx, "docs/a.txt", "docs/a-copy.txt"); err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if _, err := store.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(store.bucket),
		Key:    aws.String("docs/a-copy.txt"),
	}); err != nil {
		t.Fatalf("copy result not found: %v", err)
	}

	all, err := store.ListAll(ctx, "docs/")
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(all) != 3 {
		t.Errorf("ListAll = %d objects, want 3", len(all))
	}

	if err := store.Delete(ctx, "docs/a.txt", "docs/a-copy.txt"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	all, err = store.ListAll(ctx, "docs/")
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	if len(all) != 1 || all[0].Key != "docs/sub/b.txt" {
		t.Errorf("remaining objects = %+v, want only docs/sub/b.txt", all)
	}
}

func TestS3GetAndPresignView(t *testing.T) {
	store := newFakeS3(t, "")
	ctx := context.Background()

	store.putTestObject(t, "docs/a.txt", "hello")

	body, err := store.Get(ctx, "docs/a.txt")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	defer body.Close()

	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if string(data) != "hello" {
		t.Errorf("content = %q, want hello", data)
	}

	u, err := store.PresignView(ctx, "docs/a.txt", 15*time.Minute)
	if err != nil {
		t.Fatalf("PresignView: %v", err)
	}
	if strings.Contains(u, "response-content-disposition") {
		t.Error("presign view must not force attachment")
	}
	if !strings.Contains(u, "response-content-type=") {
		t.Error("presign view must force a content type")
	}
}

func contains(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

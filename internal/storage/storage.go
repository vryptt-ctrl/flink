package storage

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
)

var ErrNotConfigured = errors.New("storage is not configured")

type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
}

type ListResult struct {
	Folders   []string
	Objects   []Object
	Truncated bool
	NextToken string
}

type Store interface {
	List(ctx context.Context, prefix, continuation string) (ListResult, error)
	ListAll(ctx context.Context, prefix string) ([]Object, error)
	CreateFolder(ctx context.Context, prefix string) error
	Upload(ctx context.Context, key string, body io.Reader, contentType string) error
	Get(ctx context.Context, key string) (io.ReadCloser, error)
	PresignGet(ctx context.Context, key, filename string, expiry time.Duration) (string, error)
	PresignView(ctx context.Context, key string, expiry time.Duration) (string, error)
	Copy(ctx context.Context, srcKey, dstKey string) error
	Delete(ctx context.Context, keys ...string) error
}

func NormalizePath(p string) (string, bool) {
	p = strings.Trim(p, "/")
	if p == "" {
		return "", true
	}

	parts := strings.Split(p, "/")
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\x00\\") {
			return "", false
		}
	}
	return strings.Join(parts, "/") + "/", true
}

func NormalizeKey(k string) (string, bool) {
	k = strings.TrimPrefix(k, "/")
	if k == "" || strings.HasSuffix(k, "/") {
		return "", false
	}
	for _, part := range strings.Split(k, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\x00\\") {
			return "", false
		}
	}
	return k, true
}

func DisplayPath(prefix string) string {
	return strings.TrimSuffix(prefix, "/")
}

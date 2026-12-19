package handler

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"flink/internal/auth"
	"flink/internal/config"
	"flink/internal/db"
	"flink/internal/storage"
)

type uploadCall struct {
	key         string
	body        string
	contentType string
}

type fakeStore struct {
	objects      map[string]string
	listed       []string
	listedTokens []string
	created      []string
	uploads      []uploadCall
	presign      string
	presigned    []string
	viewed       []string
}

func newFakeStore(objects map[string]string) *fakeStore {
	if objects == nil {
		objects = map[string]string{}
	}
	return &fakeStore{objects: objects, presign: "https://r2.example.test/signed"}
}

func (f *fakeStore) List(_ context.Context, prefix, continuation string) (storage.ListResult, error) {
	f.listed = append(f.listed, prefix)
	f.listedTokens = append(f.listedTokens, continuation)

	var res storage.ListResult
	folders := map[string]bool{}
	for key, body := range f.objects {
		if !strings.HasPrefix(key, prefix) || key == prefix {
			continue
		}
		rest := strings.TrimPrefix(key, prefix)
		if i := strings.Index(rest, "/"); i >= 0 {
			folders[prefix+rest[:i+1]] = true
		} else {
			res.Objects = append(res.Objects, storage.Object{
				Key:          key,
				Size:         int64(len(body)),
				LastModified: time.Now(),
			})
		}
	}
	for folder := range folders {
		res.Folders = append(res.Folders, folder)
	}
	sort.Strings(res.Folders)
	sort.Slice(res.Objects, func(i, j int) bool { return res.Objects[i].Key < res.Objects[j].Key })
	return res, nil
}

func (f *fakeStore) ListAll(_ context.Context, prefix string) ([]storage.Object, error) {
	var objects []storage.Object
	for key, body := range f.objects {
		if strings.HasPrefix(key, prefix) {
			objects = append(objects, storage.Object{Key: key, Size: int64(len(body))})
		}
	}
	sort.Slice(objects, func(i, j int) bool { return objects[i].Key < objects[j].Key })
	return objects, nil
}

func (f *fakeStore) CreateFolder(_ context.Context, prefix string) error {
	f.created = append(f.created, prefix)
	f.objects[prefix] = ""
	return nil
}

func (f *fakeStore) Upload(_ context.Context, key string, body io.Reader, contentType string) error {
	data, _ := io.ReadAll(body)
	f.uploads = append(f.uploads, uploadCall{key: key, body: string(data), contentType: contentType})
	f.objects[key] = string(data)
	return nil
}

func (f *fakeStore) Get(_ context.Context, key string) (io.ReadCloser, error) {
	body, ok := f.objects[key]
	if !ok {
		return nil, fmt.Errorf("object not found: %s", key)
	}
	return io.NopCloser(strings.NewReader(body)), nil
}

func (f *fakeStore) PresignGet(_ context.Context, key, filename string, expiry time.Duration) (string, error) {
	f.presigned = append(f.presigned, key)
	return f.presign, nil
}

func (f *fakeStore) PresignView(_ context.Context, key string, expiry time.Duration) (string, error) {
	f.viewed = append(f.viewed, key)
	return "https://r2.example.test/view/" + key, nil
}

func (f *fakeStore) Copy(_ context.Context, src, dst string) error {
	body, ok := f.objects[src]
	if !ok {
		return fmt.Errorf("source not found: %s", src)
	}
	f.objects[dst] = body
	return nil
}

func (f *fakeStore) Delete(_ context.Context, keys ...string) error {
	for _, key := range keys {
		delete(f.objects, key)
	}
	return nil
}

func newTestServer(t *testing.T) (*httptest.Server, *sql.DB) {
	t.Helper()
	return newTestServerWithStore(t, nil)
}

func newTestServerWithStore(t *testing.T, store storage.Store) (*httptest.Server, *sql.DB) {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	srv := httptest.NewServer(New(database, fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<!doctype html><title>test</title>")},
	}, config.Config{}, store).Routes())
	t.Cleanup(srv.Close)
	return srv, database
}

func noRedirectClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func cookieNamed(cookies []*http.Cookie, name string) *http.Cookie {
	for _, c := range cookies {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func loginSession(t *testing.T, database *sql.DB, username string) (string, auth.Session) {
	t.Helper()
	return loginSessionAs(t, database, username, false)
}

func loginSessionAs(t *testing.T, database *sql.DB, username string, isAdmin bool) (string, auth.Session) {
	t.Helper()
	ctx := context.Background()

	user, err := auth.NewUsers(database).Create(ctx, username, "secret123", isAdmin)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	raw, sess, err := auth.NewSessions(database).Create(ctx, user)
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	return raw, sess
}

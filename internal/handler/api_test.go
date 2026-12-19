package handler

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

func jsonRequest(t *testing.T, method, target, body, raw, csrf string) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, target, strings.NewReader(body))
	if err != nil {
		t.Fatalf("create request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(csrfHeader, csrf)
	if raw != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	}
	return req
}

func doJSON(t *testing.T, client *http.Client, req *http.Request, out any) *http.Response {
	t.Helper()
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", req.Method, req.URL.Path, err)
	}
	defer resp.Body.Close()
	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatalf("decode response: %v", err)
		}
	}
	return resp
}

func TestSetupFlow(t *testing.T) {
	srv, _ := newTestServer(t)
	client := noRedirectClient()

	resp, err := client.Get(srv.URL + "/api/me")
	if err != nil {
		t.Fatalf("GET /api/me: %v", err)
	}
	var me apiSessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil {
		t.Fatalf("decode /api/me: %v", err)
	}
	resp.Body.Close()

	if !me.SetupRequired {
		t.Fatal("setup should be required on an empty database")
	}
	cookie := cookieNamed(resp.Cookies(), csrfCookie)
	if cookie == nil {
		t.Fatal("anonymous CSRF cookie missing")
	}

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/setup",
		`{"username":"root","password":"secret123"}`, "", me.CSRFToken)
	req.AddCookie(cookie)

	var session apiSessionResponse
	resp = doJSON(t, client, req, &session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("setup status %d, want 200", resp.StatusCode)
	}
	if session.User == nil || !session.User.IsAdmin {
		t.Fatalf("first user must be admin: %+v", session.User)
	}
	if session.SetupRequired {
		t.Error("setupRequired must be false after setup")
	}
	if cookieNamed(resp.Cookies(), sessionCookie) == nil {
		t.Error("session cookie not set after setup")
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/setup",
		`{"username":"other","password":"secret123"}`, "", me.CSRFToken)
	req.AddCookie(cookie)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("second setup status %d, want 409", resp.StatusCode)
	}
}

func TestAPILogin(t *testing.T) {
	srv, database := newTestServer(t)
	loginSessionAs(t, database, "alice", false)

	client := noRedirectClient()

	resp, err := client.Get(srv.URL + "/api/me")
	if err != nil {
		t.Fatalf("GET /api/me: %v", err)
	}
	var me apiSessionResponse
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil {
		t.Fatalf("decode /api/me: %v", err)
	}
	resp.Body.Close()

	if me.User != nil {
		t.Error("anonymous /api/me must not return a user")
	}
	cookie := cookieNamed(resp.Cookies(), csrfCookie)
	if cookie == nil || me.CSRFToken == "" {
		t.Fatal("anonymous CSRF token/cookie missing")
	}

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/login",
		`{"username":"alice","password":"secret123"}`, "", me.CSRFToken)
	req.AddCookie(cookie)

	var session apiSessionResponse
	resp = doJSON(t, client, req, &session)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("login status %d, want 200", resp.StatusCode)
	}
	if session.User == nil || session.User.Username != "alice" {
		t.Fatalf("login user = %+v", session.User)
	}
	if cookieNamed(resp.Cookies(), sessionCookie) == nil {
		t.Error("session cookie not set after login")
	}
}

func TestAPIRequiresAuth(t *testing.T) {
	srv, _ := newTestServer(t)

	resp, err := noRedirectClient().Get(srv.URL + "/api/files")
	if err != nil {
		t.Fatalf("GET /api/files: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d, want 401", resp.StatusCode)
	}
}

func TestAPIFilesAndRename(t *testing.T) {
	store := newFakeStore(map[string]string{"docs/a.txt": "hello"})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "bob")
	client := noRedirectClient()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/files?path=docs/", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})

	var listing apiFilesResponse
	resp := doJSON(t, client, req, &listing)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status %d, want 200", resp.StatusCode)
	}
	if len(listing.Files) != 1 || listing.Files[0].Key != "docs/a.txt" || listing.Files[0].Kind != "text" {
		t.Fatalf("listing files = %+v", listing.Files)
	}
	if len(listing.Breadcrumb) != 2 || listing.Breadcrumb[1].Path != "docs" {
		t.Errorf("breadcrumb = %+v", listing.Breadcrumb)
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/files/rename",
		`{"path":"docs/","key":"docs/a.txt","name":"b.txt"}`, raw, sess.CSRF)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rename status %d, want 200", resp.StatusCode)
	}
	if store.objects["docs/b.txt"] != "hello" {
		t.Errorf("renamed object missing: %v", store.objects)
	}
	if _, ok := store.objects["docs/a.txt"]; ok {
		t.Error("old object still exists")
	}
}

func TestAPIRenameRequiresCSRF(t *testing.T) {
	store := newFakeStore(map[string]string{"a.txt": "A"})
	srv, database := newTestServerWithStore(t, store)
	raw, _ := loginSession(t, database, "carol")

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/files/rename",
		`{"key":"a.txt","name":"b.txt"}`, raw, "wrong-token")
	resp := doJSON(t, noRedirectClient(), req, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", resp.StatusCode)
	}
	if _, ok := store.objects["b.txt"]; ok {
		t.Error("rename must not happen without valid CSRF")
	}
}

func TestAPIUpload(t *testing.T) {
	store := newFakeStore(nil)
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "dave")

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("path", "docs/")
	fw, err := mw.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = fw.Write([]byte("file contents"))
	_ = mw.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/files/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set(csrfHeader, sess.CSRF)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})

	var out struct {
		Uploaded []string `json:"uploaded"`
	}
	resp := doJSON(t, noRedirectClient(), req, &out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("upload status %d, want 200", resp.StatusCode)
	}
	if len(out.Uploaded) != 1 || out.Uploaded[0] != "notes.txt" {
		t.Errorf("uploaded = %v", out.Uploaded)
	}
	if store.objects["docs/notes.txt"] != "file contents" {
		t.Errorf("stored object = %q", store.objects["docs/notes.txt"])
	}
}

func TestAPITrashCycle(t *testing.T) {
	store := newFakeStore(map[string]string{"notes.txt": "hello"})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "erin")
	client := noRedirectClient()

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/files/delete",
		`{"keys":["notes.txt"]}`, raw, sess.CSRF)
	resp := doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status %d, want 200", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/trash", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})

	var trash struct {
		Items []apiTrashItem `json:"items"`
	}
	resp = doJSON(t, client, req, &trash)
	if resp.StatusCode != http.StatusOK || len(trash.Items) != 1 {
		t.Fatalf("trash items = %+v (status %d)", trash.Items, resp.StatusCode)
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/trash/restore",
		`{"id":"`+trash.Items[0].ID+`"}`, raw, sess.CSRF)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("restore status %d, want 200", resp.StatusCode)
	}
	if store.objects["notes.txt"] != "hello" {
		t.Errorf("object not restored: %v", store.objects)
	}
}

func TestAPIShareCycle(t *testing.T) {
	store := newFakeStore(map[string]string{"notes.txt": "hello"})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "frank")
	client := noRedirectClient()

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/shares",
		`{"key":"notes.txt","expires":"1h"}`, raw, sess.CSRF)

	var created struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expiresAt"`
	}
	resp := doJSON(t, client, req, &created)
	if resp.StatusCode != http.StatusOK || !shareTokenRe.MatchString(created.Token) {
		t.Fatalf("create share: status %d token %q", resp.StatusCode, created.Token)
	}

	publicResp, err := noRedirectClient().Get(srv.URL + "/s/" + created.Token)
	if err != nil {
		t.Fatalf("GET share: %v", err)
	}
	defer publicResp.Body.Close()
	if publicResp.StatusCode != http.StatusFound {
		t.Fatalf("public share status %d, want 302", publicResp.StatusCode)
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/shares/revoke",
		`{"token":"`+created.Token+`"}`, raw, sess.CSRF)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke status %d, want 200", resp.StatusCode)
	}
}

func TestAPIAdminAccess(t *testing.T) {
	srv, database := newTestServer(t)
	rawAdmin, _ := loginSessionAs(t, database, "admin1", true)
	rawUser, _ := loginSession(t, database, "regular")
	client := noRedirectClient()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/admin/users", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: rawUser})
	resp := doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin status %d, want 403", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/admin/users", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: rawAdmin})

	var out struct {
		Users []apiAdminUser `json:"users"`
	}
	resp = doJSON(t, client, req, &out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin status %d, want 200", resp.StatusCode)
	}
	if len(out.Users) != 2 {
		t.Errorf("users = %d, want 2", len(out.Users))
	}
}

func TestAPICacheControl(t *testing.T) {
	srv, _ := newTestServer(t)

	resp, err := noRedirectClient().Get(srv.URL + "/api/me")
	if err != nil {
		t.Fatalf("GET /api/me: %v", err)
	}
	defer resp.Body.Close()

	if got := resp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestTrashNamespaceGuards(t *testing.T) {
	store := newFakeStore(map[string]string{"docs/a.txt": "x"})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "henry")
	client := noRedirectClient()

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/files/rename",
		`{"key":"docs/","name":"_trash"}`, raw, sess.CSRF)
	resp := doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("rename to _trash: status %d, want 400", resp.StatusCode)
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/files/folder",
		`{"path":"","name":"_trash"}`, raw, sess.CSRF)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("create _trash folder: status %d, want 400", resp.StatusCode)
	}

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/files/download?key=_trash/x/y.txt", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: raw})
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("GET download: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("download from _trash: status %d, want 400", resp.StatusCode)
	}
}

func TestDeleteRevokesShares(t *testing.T) {
	store := newFakeStore(map[string]string{"notes.txt": "hello"})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "jack")
	client := noRedirectClient()

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/shares",
		`{"key":"notes.txt","expires":"1h"}`, raw, sess.CSRF)
	resp := doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create share: status %d", resp.StatusCode)
	}

	req = jsonRequest(t, http.MethodPost, srv.URL+"/api/files/delete",
		`{"keys":["notes.txt"]}`, raw, sess.CSRF)
	resp = doJSON(t, client, req, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete: status %d", resp.StatusCode)
	}

	var count int
	if err := database.QueryRow(`SELECT COUNT(*) FROM shares`).Scan(&count); err != nil {
		t.Fatalf("count shares: %v", err)
	}
	if count != 0 {
		t.Errorf("shares remaining %d, want 0", count)
	}
}

func TestAPIZip(t *testing.T) {
	store := newFakeStore(map[string]string{
		"docs/a.txt":       "hello",
		"docs/../evil.txt": "evil",
	})
	srv, database := newTestServerWithStore(t, store)
	raw, sess := loginSession(t, database, "grace")

	req := jsonRequest(t, http.MethodPost, srv.URL+"/api/files/zip",
		`{"keys":["docs/"]}`, raw, sess.CSRF)

	resp, err := noRedirectClient().Do(req)
	if err != nil {
		t.Fatalf("POST zip: %v", err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "application/zip" {
		t.Fatalf("Content-Type = %q", ct)
	}
	body, _ := io.ReadAll(resp.Body)
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	if len(zr.File) != 1 || zr.File[0].Name != "docs/a.txt" {
		names := make([]string, 0, len(zr.File))
		for _, f := range zr.File {
			names = append(names, f.Name)
		}
		t.Errorf("zip entries = %v, want [docs/a.txt]", names)
	}
}

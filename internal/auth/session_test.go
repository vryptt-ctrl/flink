package auth

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"flink/internal/db"
)

func newSessionFixture(t *testing.T) (*Sessions, User) {
	t.Helper()

	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { database.Close() })

	user, err := NewUsers(database).Create(context.Background(), "bob", "secret123", false)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return NewSessions(database), user
}

func TestSessionLifecycle(t *testing.T) {
	sessions, user := newSessionFixture(t)
	ctx := context.Background()

	raw, created, err := sessions.Create(ctx, user)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if raw == "" || created.CSRF == "" {
		t.Fatal("session and CSRF tokens must be set")
	}

	got, err := sessions.Get(ctx, raw)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got == nil {
		t.Fatal("session should be found")
	}
	if got.User.Username != "bob" {
		t.Errorf("username = %q, want bob", got.User.Username)
	}
	if got.CSRF != created.CSRF {
		t.Error("CSRF token mismatch")
	}

	if err := sessions.Delete(ctx, raw); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	got, err = sessions.Get(ctx, raw)
	if err != nil {
		t.Fatalf("Get setelah delete: %v", err)
	}
	if got != nil {
		t.Error("session should be deleted")
	}
}

func TestSessionExpired(t *testing.T) {
	sessions, user := newSessionFixture(t)
	ctx := context.Background()

	raw, _, err := sessions.Create(ctx, user)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	past := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339Nano)
	if _, err := sessions.db.ExecContext(ctx,
		`UPDATE sessions SET expires_at = ? WHERE token = ?`, past, hashToken(raw)); err != nil {
		t.Fatalf("update expires_at: %v", err)
	}

	got, err := sessions.Get(ctx, raw)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != nil {
		t.Error("expired session should be rejected")
	}

	var n int
	if err := sessions.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if n != 0 {
		t.Errorf("expired session should be cleaned up, %d remaining", n)
	}
}

func TestSessionEmptyCSRFRejected(t *testing.T) {
	sessions, user := newSessionFixture(t)
	ctx := context.Background()

	raw, _, err := sessions.Create(ctx, user)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, err := sessions.db.ExecContext(ctx,
		`UPDATE sessions SET csrf_token = '' WHERE token = ?`, hashToken(raw)); err != nil {
		t.Fatalf("clear csrf: %v", err)
	}

	got, err := sessions.Get(ctx, raw)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != nil {
		t.Error("session without CSRF token should be rejected")
	}
}

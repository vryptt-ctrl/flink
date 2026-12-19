package auth

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"flink/internal/db"
)

func TestCreateFirstAdmin(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	defer database.Close()

	users := NewUsers(database)
	ctx := context.Background()

	user, err := users.CreateFirstAdmin(ctx, "root", "secret123")
	if err != nil {
		t.Fatalf("CreateFirstAdmin: %v", err)
	}
	if !user.IsAdmin || user.Username != "root" {
		t.Errorf("user = %+v, want admin root", user)
	}

	if _, err := users.CreateFirstAdmin(ctx, "other", "secret123"); !errors.Is(err, ErrSetupDone) {
		t.Errorf("second setup err = %v, want ErrSetupDone", err)
	}

	count, err := users.Count(ctx)
	if err != nil || count != 1 {
		t.Errorf("count = %d (err %v), want 1", count, err)
	}
}

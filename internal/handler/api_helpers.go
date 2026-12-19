package handler

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"flink/internal/auth"
	"flink/internal/storage"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9._-]{3,32}$`)

func reservedPath(prefix string) bool {
	return prefix == "_trash/" || strings.HasPrefix(prefix, "_trash/")
}

func validateObjectKey(key string) (string, bool) {
	if strings.HasSuffix(key, "/") {
		return storage.NormalizePath(key)
	}
	return storage.NormalizeKey(key)
}

func validFolderName(name string) bool {
	if name == "" || name == "." || name == ".." || len(name) > 255 {
		return false
	}
	if strings.ContainsAny(name, "/\\") {
		return false
	}
	for _, c := range name {
		if c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

func keyParent(key string) string {
	trimmed := strings.TrimSuffix(key, "/")
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		return trimmed[:i+1]
	}
	return ""
}

func keyBase(key string) string {
	trimmed := strings.TrimSuffix(key, "/")
	if i := strings.LastIndex(trimmed, "/"); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}

func nullableID(id int64) any {
	if id <= 0 {
		return nil
	}
	return id
}

func (h *Handler) currentUser(r *http.Request) *auth.User {
	sess := auth.SessionFrom(r.Context())
	if sess == nil {
		return nil
	}
	return &sess.User
}

func (h *Handler) mustUser(w http.ResponseWriter, r *http.Request) (*auth.User, bool) {
	user := h.currentUser(r)
	if user == nil {
		apiError(w, http.StatusUnauthorized, "authentication required")
		return nil, false
	}
	return user, true
}

func pathID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (h *Handler) copyObject(ctx context.Context, src, dst string, move bool) error {
	if strings.HasSuffix(src, "/") {
		objects, err := h.store.ListAll(ctx, src)
		if err != nil {
			return err
		}
		for _, obj := range objects {
			suffix := strings.TrimPrefix(obj.Key, src)
			if err := h.store.Copy(ctx, obj.Key, dst+suffix); err != nil {
				return err
			}
		}
		if move {
			keys := make([]string, 0, len(objects))
			for _, obj := range objects {
				keys = append(keys, obj.Key)
			}
			if len(keys) > 0 {
				return h.store.Delete(ctx, keys...)
			}
		}
		return nil
	}

	if err := h.store.Copy(ctx, src, dst); err != nil {
		return err
	}
	if move {
		return h.store.Delete(ctx, src)
	}
	return nil
}

func (h *Handler) targetExists(ctx context.Context, key string) (bool, error) {
	objects, err := h.store.ListAll(ctx, key)
	if err != nil {
		return false, err
	}
	if strings.HasSuffix(key, "/") {
		return len(objects) > 0, nil
	}
	for _, obj := range objects {
		if obj.Key == key {
			return true, nil
		}
	}
	return false, nil
}

func (h *Handler) copyToTrash(ctx context.Context, src, dst string) (int64, error) {
	var total int64

	if strings.HasSuffix(src, "/") {
		objects, err := h.store.ListAll(ctx, src)
		if err != nil {
			return 0, err
		}
		for _, obj := range objects {
			suffix := strings.TrimPrefix(obj.Key, src)
			if err := h.store.Copy(ctx, obj.Key, dst+suffix); err != nil {
				return 0, err
			}
			total += obj.Size
		}
		return total, nil
	}

	objects, err := h.store.ListAll(ctx, src)
	if err != nil {
		return 0, err
	}
	for _, obj := range objects {
		if obj.Key == src {
			total = obj.Size
			break
		}
	}
	if err := h.store.Copy(ctx, src, dst); err != nil {
		return 0, err
	}
	return total, nil
}

func (h *Handler) deleteObjects(ctx context.Context, key string) error {
	if !strings.HasSuffix(key, "/") {
		return h.store.Delete(ctx, key)
	}

	objects, err := h.store.ListAll(ctx, key)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(objects))
	for _, obj := range objects {
		keys = append(keys, obj.Key)
	}
	if len(keys) == 0 {
		return nil
	}
	return h.store.Delete(ctx, keys...)
}

func (h *Handler) revokeShares(ctx context.Context, key string) {
	var err error
	if strings.HasSuffix(key, "/") {
		_, err = h.db.ExecContext(ctx,
			`DELETE FROM shares WHERE object_key = ? OR substr(object_key, 1, ?) = ?`,
			key, len(key), key)
	} else {
		_, err = h.db.ExecContext(ctx, `DELETE FROM shares WHERE object_key = ?`, key)
	}
	if err != nil {
		log.Printf("revoke shares: %v", err)
	}
}

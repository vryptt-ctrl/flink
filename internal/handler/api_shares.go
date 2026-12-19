package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"path"
	"regexp"
	"time"

	"flink/internal/storage"
)

var shareExpiries = map[string]time.Duration{
	"1h":   time.Hour,
	"24h":  24 * time.Hour,
	"168h": 7 * 24 * time.Hour,
	"720h": 30 * 24 * time.Hour,
}

var shareTokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

type apiShareItem struct {
	Token     string `json:"token"`
	Key       string `json:"key"`
	ExpiresAt string `json:"expiresAt"`
	CreatedBy string `json:"createdBy"`
}

func (h *Handler) apiSharesList(w http.ResponseWriter, r *http.Request) {
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM shares WHERE expires_at < ?`,
		time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
		log.Printf("clean shares: %v", err)
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT s.token, s.object_key, s.expires_at, COALESCE(u.username, '?')
		FROM shares s
		LEFT JOIN users u ON u.id = s.created_by
		ORDER BY s.created_at DESC, s.rowid DESC`)
	if err != nil {
		log.Printf("list shares: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	items := []apiShareItem{}
	for rows.Next() {
		var it apiShareItem
		if err := rows.Scan(&it.Token, &it.Key, &it.ExpiresAt, &it.CreatedBy); err != nil {
			log.Printf("scan share: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) apiSharesCreate(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	var req struct {
		Key     string `json:"key"`
		Expires string `json:"expires"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	key, ok := storage.NormalizeKey(req.Key)
	if !ok || reservedPath(key) {
		apiError(w, http.StatusBadRequest, "only files can be shared")
		return
	}

	expiry, ok := shareExpiries[req.Expires]
	if !ok {
		expiry = 24 * time.Hour
	}

	token, err := randomToken(24)
	if err != nil {
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	expiresAt := time.Now().Add(expiry).UTC().Truncate(time.Second)

	var userID int64
	if user := h.currentUser(r); user != nil {
		userID = user.ID
	}

	if _, err := h.db.ExecContext(r.Context(),
		`INSERT INTO shares (token, object_key, expires_at, created_by) VALUES (?, ?, ?, ?)`,
		token, key, expiresAt.Format(time.RFC3339Nano), nullableID(userID)); err != nil {
		log.Printf("save share: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.audit(r, userID, "share.create", key)
	writeJSON(w, http.StatusOK, map[string]string{
		"token":     token,
		"expiresAt": expiresAt.Format(time.RFC3339),
	})
}

func (h *Handler) shareAccess(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if !shareTokenRe.MatchString(token) {
		http.NotFound(w, r)
		return
	}

	var key, expiresAt string
	err := h.db.QueryRowContext(r.Context(),
		`SELECT object_key, expires_at FROM shares WHERE token = ?`, token).Scan(&key, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("find share: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	expires, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil || time.Now().After(expires) {
		_, _ = h.db.ExecContext(r.Context(), `DELETE FROM shares WHERE token = ?`, token)
		http.Error(w, "Share link has expired.", http.StatusGone)
		return
	}

	if h.store == nil {
		http.Error(w, "storage is not configured", http.StatusServiceUnavailable)
		return
	}

	target, err := h.store.PresignGet(r.Context(), key, path.Base(key), downloadTTL)
	if err != nil {
		log.Printf("presign share %q: %v", key, err)
		http.Error(w, "failed to prepare download", http.StatusBadGateway)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

func (h *Handler) apiSharesRevoke(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	var req struct {
		Token string `json:"token"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if !shareTokenRe.MatchString(req.Token) {
		apiError(w, http.StatusBadRequest, "invalid token")
		return
	}

	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM shares WHERE token = ?`, req.Token); err != nil {
		log.Printf("delete share: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "share.revoke", req.Token)
	}
	writeJSON(w, http.StatusOK, map[string]string{"notice": "Share link revoked."})
}

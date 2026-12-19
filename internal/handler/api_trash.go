package handler

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
)

type apiTrashItem struct {
	ID          string `json:"id"`
	OriginalKey string `json:"originalKey"`
	Size        int64  `json:"size"`
	DeletedAt   string `json:"deletedAt"`
	DeletedBy   string `json:"deletedBy"`
}

func (h *Handler) apiTrashList(w http.ResponseWriter, r *http.Request) {
	rows, err := h.db.QueryContext(r.Context(), `
		SELECT t.id, t.original_key, t.size, t.deleted_at, COALESCE(u.username, '?')
		FROM trash t
		LEFT JOIN users u ON u.id = t.deleted_by
		ORDER BY t.deleted_at DESC, t.rowid DESC`)
	if err != nil {
		log.Printf("list trash: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	items := []apiTrashItem{}
	for rows.Next() {
		var it apiTrashItem
		if err := rows.Scan(&it.ID, &it.OriginalKey, &it.Size, &it.DeletedAt, &it.DeletedBy); err != nil {
			log.Printf("scan trash: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		items = append(items, it)
	}

	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) apiTrashRestore(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	var (
		original, trashKey string
		size               int64
		deletedBy          sql.NullInt64
	)
	err := h.db.QueryRowContext(r.Context(),
		`DELETE FROM trash WHERE id = ? RETURNING original_key, trash_key, size, deleted_by`,
		req.ID).Scan(&original, &trashKey, &size, &deletedBy)
	if errors.Is(err, sql.ErrNoRows) {
		apiError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		log.Printf("claim trash: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	restoreRecord := func() {
		if _, rbErr := h.db.ExecContext(context.Background(),
			`INSERT OR IGNORE INTO trash (id, original_key, trash_key, size, deleted_by) VALUES (?, ?, ?, ?, ?)`,
			req.ID, original, trashKey, size, deletedBy); rbErr != nil {
			log.Printf("restore trash record: %v", rbErr)
		}
	}

	exists, err := h.targetExists(r.Context(), original)
	if err != nil {
		restoreRecord()
		log.Printf("check restore target: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}
	if exists {
		restoreRecord()
		apiError(w, http.StatusConflict, "destination already exists")
		return
	}

	var restoreErr error
	if strings.HasSuffix(original, "/") {
		objects, err := h.store.ListAll(r.Context(), trashKey)
		if err != nil {
			restoreErr = err
		} else {
			for _, obj := range objects {
				suffix := strings.TrimPrefix(obj.Key, trashKey)
				if err := h.store.Copy(r.Context(), obj.Key, original+suffix); err != nil {
					restoreErr = err
					break
				}
			}
		}
	} else {
		restoreErr = h.store.Copy(r.Context(), trashKey, original)
	}
	if restoreErr != nil {
		restoreRecord()
		log.Printf("restore: %v", restoreErr)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}

	if err := h.deleteObjects(r.Context(), trashKey); err != nil {
		log.Printf("delete trash objects: %v", err)
	}

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "trash.restore", original)
	}
	writeJSON(w, http.StatusOK, map[string]string{"notice": "Item restored: " + original})
}

func (h *Handler) apiTrashPurge(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	var req struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	var (
		original, trashKey string
		size               int64
		deletedBy          sql.NullInt64
	)
	err := h.db.QueryRowContext(r.Context(),
		`DELETE FROM trash WHERE id = ? RETURNING original_key, trash_key, size, deleted_by`,
		req.ID).Scan(&original, &trashKey, &size, &deletedBy)
	if errors.Is(err, sql.ErrNoRows) {
		apiError(w, http.StatusNotFound, "item not found")
		return
	}
	if err != nil {
		log.Printf("claim trash: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if err := h.deleteObjects(r.Context(), trashKey); err != nil {
		if _, rbErr := h.db.ExecContext(context.Background(),
			`INSERT OR IGNORE INTO trash (id, original_key, trash_key, size, deleted_by) VALUES (?, ?, ?, ?, ?)`,
			req.ID, original, trashKey, size, deletedBy); rbErr != nil {
			log.Printf("restore trash record: %v", rbErr)
		}
		log.Printf("delete permanently: %v", err)
		apiError(w, http.StatusBadGateway, "storage operation failed")
		return
	}

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "trash.purge", trashKey)
	}
	writeJSON(w, http.StatusOK, map[string]string{"notice": "Item permanently deleted."})
}

func (h *Handler) apiTrashEmpty(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) || !h.apiStoreReady(w) {
		return
	}

	rows, err := h.db.QueryContext(r.Context(), `SELECT trash_key FROM trash`)
	if err != nil {
		log.Printf("list trash: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			rows.Close()
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		keys = append(keys, key)
	}
	rows.Close()

	for _, key := range keys {
		if err := h.deleteObjects(r.Context(), key); err != nil {
			log.Printf("empty trash: %v", err)
			apiError(w, http.StatusBadGateway, "storage operation failed")
			return
		}
	}
	if _, err := h.db.ExecContext(r.Context(), `DELETE FROM trash`); err != nil {
		log.Printf("empty trash: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if user := h.currentUser(r); user != nil {
		h.audit(r, user.ID, "trash.empty", fmt.Sprintf("%d items", len(keys)))
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": fmt.Sprintf("Trash emptied (%d items).", len(keys)),
	})
}

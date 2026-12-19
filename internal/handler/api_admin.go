package handler

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"

	"flink/internal/auth"
)

const auditPageSize = 50

type apiAdminUser struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	IsAdmin   bool   `json:"isAdmin"`
	IsActive  bool   `json:"isActive"`
	CreatedAt string `json:"createdAt"`
}

func toAPIAdminUser(u auth.User) apiAdminUser {
	return apiAdminUser{
		ID:        u.ID,
		Username:  u.Username,
		IsAdmin:   u.IsAdmin,
		IsActive:  u.IsActive,
		CreatedAt: u.CreatedAt,
	}
}

func (h *Handler) apiAdminUsers(w http.ResponseWriter, r *http.Request) {
	list, err := h.users.List(r.Context())
	if err != nil {
		log.Printf("list users: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	users := make([]apiAdminUser, 0, len(list))
	for _, u := range list {
		users = append(users, toAPIAdminUser(u))
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (h *Handler) apiAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
		IsAdmin  bool   `json:"isAdmin"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}

	if !usernameRe.MatchString(req.Username) {
		apiError(w, http.StatusBadRequest, "username must be 3-32 characters: letters, digits, dot, underscore, or dash")
		return
	}
	if len(req.Password) < minPasswordLen {
		apiError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}

	current, ok := h.mustUser(w, r)
	if !ok {
		return
	}
	user, err := h.users.Create(r.Context(), req.Username, req.Password, req.IsAdmin)
	if err != nil {
		if errors.Is(err, auth.ErrUsernameTaken) {
			apiError(w, http.StatusConflict, "username is already taken")
			return
		}
		log.Printf("create user: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.audit(r, current.ID, "user.create", req.Username)
	writeJSON(w, http.StatusOK, map[string]any{"user": toAPIAdminUser(user)})
}

func (h *Handler) apiAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	id, ok := pathID(r)
	if !ok {
		apiError(w, http.StatusNotFound, "user not found")
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if len(req.Password) < minPasswordLen {
		apiError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}

	if err := h.users.SetPassword(r.Context(), id, req.Password); err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			apiError(w, http.StatusNotFound, "user not found")
			return
		}
		log.Printf("reset password: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	if err := h.sessions.DeleteForUser(r.Context(), id); err != nil {
		log.Printf("delete user sessions: %v", err)
	}

	target, _ := h.users.ByID(r.Context(), id)
	h.audit(r, h.currentUser(r).ID, "user.password", target.Username)
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": "Password for " + target.Username + " reset and sessions ended.",
	})
}

func (h *Handler) apiAdminToggleUser(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	id, ok := pathID(r)
	if !ok {
		apiError(w, http.StatusNotFound, "user not found")
		return
	}

	target, err := h.users.ByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			apiError(w, http.StatusNotFound, "user not found")
			return
		}
		log.Printf("find user: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	current := h.currentUser(r)
	if target.ID == current.ID {
		apiError(w, http.StatusBadRequest, "you cannot deactivate your own account")
		return
	}

	nextActive := !target.IsActive
	if !nextActive && target.IsAdmin {
		admins, err := h.users.CountActiveAdmins(r.Context())
		if err != nil {
			log.Printf("count admins: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if admins <= 1 {
			apiError(w, http.StatusBadRequest, "at least one active admin is required")
			return
		}
	}

	if err := h.users.SetActive(r.Context(), id, nextActive); err != nil {
		log.Printf("update user status: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !nextActive {
		if err := h.sessions.DeleteForUser(r.Context(), id); err != nil {
			log.Printf("delete user sessions: %v", err)
		}
	}

	state := "deactivated"
	if nextActive {
		state = "activated"
	}
	h.audit(r, current.ID, "user.toggle", target.Username)
	writeJSON(w, http.StatusOK, map[string]string{
		"notice": "User " + target.Username + " " + state + ".",
	})
}

type apiAuditEntry struct {
	Time   string `json:"time"`
	User   string `json:"user"`
	Action string `json:"action"`
	Detail string `json:"detail"`
	IP     string `json:"ip"`
}

type apiAuditResponse struct {
	Entries []apiAuditEntry `json:"entries"`
	Page    int             `json:"page"`
	Pages   int             `json:"pages"`
}

func (h *Handler) apiAdminAudit(w http.ResponseWriter, r *http.Request) {
	page := 1
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 1 {
		page = p
	}

	var total int
	if err := h.db.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM audit_log`).Scan(&total); err != nil {
		log.Printf("count audit entries: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	pages := (total + auditPageSize - 1) / auditPageSize
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}

	rows, err := h.db.QueryContext(r.Context(), `
		SELECT a.created_at, COALESCE(u.username, '-'), a.action,
		       COALESCE(a.object_key, ''), COALESCE(a.ip, '')
		FROM audit_log a
		LEFT JOIN users u ON u.id = a.user_id
		ORDER BY a.id DESC
		LIMIT ? OFFSET ?`, auditPageSize, (page-1)*auditPageSize)
	if err != nil {
		log.Printf("list audit: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer rows.Close()

	entries := []apiAuditEntry{}
	for rows.Next() {
		var e apiAuditEntry
		if err := rows.Scan(&e.Time, &e.User, &e.Action, &e.Detail, &e.IP); err != nil {
			log.Printf("scan audit: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		entries = append(entries, e)
	}

	writeJSON(w, http.StatusOK, apiAuditResponse{Entries: entries, Page: page, Pages: pages})
}

package handler

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"flink/internal/auth"
)

const csrfHeader = "X-CSRF-Token"

type apiUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	IsAdmin  bool   `json:"isAdmin"`
}

type apiSessionResponse struct {
	User          *apiUser `json:"user"`
	CSRFToken     string   `json:"csrfToken"`
	SetupRequired bool     `json:"setupRequired"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("write json response: %v", err)
	}
}

func apiError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func secureEqual(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

func dummyVerify(password string) {
	dummyHashOnce.Do(func() {
		dummyHash, _ = auth.HashPassword("flink-dummy-password")
	})
	_, _ = auth.VerifyPassword(password, dummyHash)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		apiError(w, http.StatusBadRequest, "invalid JSON body")
		return false
	}
	return true
}

func (h *Handler) apiCSRFValid(r *http.Request) bool {
	token := r.Header.Get(csrfHeader)
	if session := auth.SessionFrom(r.Context()); session != nil {
		return secureEqual(session.CSRF, token)
	}
	cookie, err := r.Cookie(csrfCookie)
	return err == nil && secureEqual(cookie.Value, token)
}

func (h *Handler) requireCSRF(w http.ResponseWriter, r *http.Request) bool {
	if !h.apiCSRFValid(r) {
		apiError(w, http.StatusForbidden, "invalid CSRF token")
		return false
	}

	ip := clientIP(r)
	if ok, retry := h.requestLimiter.Allow(ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		apiError(w, http.StatusTooManyRequests, "too many requests, try again later")
		return false
	}
	h.requestLimiter.Fail(ip)

	return true
}

func (h *Handler) apiAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.SessionFrom(r.Context()) == nil {
			apiError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		next(w, r)
	}
}

func (h *Handler) apiAdmin(next http.HandlerFunc) http.HandlerFunc {
	return h.apiAuth(func(w http.ResponseWriter, r *http.Request) {
		if !auth.SessionFrom(r.Context()).User.IsAdmin {
			apiError(w, http.StatusForbidden, "admin access required")
			return
		}
		next(w, r)
	})
}

func (h *Handler) apiStoreReady(w http.ResponseWriter) bool {
	if h.store == nil {
		apiError(w, http.StatusServiceUnavailable, "storage is not configured")
		return false
	}
	return true
}

func sessionUser(session *auth.Session) *apiUser {
	if session == nil {
		return nil
	}
	return &apiUser{ID: session.User.ID, Username: session.User.Username, IsAdmin: session.User.IsAdmin}
}

func (h *Handler) apiMe(w http.ResponseWriter, r *http.Request) {
	if session := auth.SessionFrom(r.Context()); session != nil {
		writeJSON(w, http.StatusOK, apiSessionResponse{
			User:      sessionUser(session),
			CSRFToken: session.CSRF,
		})
		return
	}

	setupRequired := false
	if count, err := h.users.Count(r.Context()); err == nil {
		setupRequired = count == 0
	}

	token := ""
	if cookie, err := r.Cookie(csrfCookie); err == nil && cookie.Value != "" {
		token = cookie.Value
	} else {
		var err error
		token, err = randomToken(32)
		if err != nil {
			apiError(w, http.StatusInternalServerError, "internal error")
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name:     csrfCookie,
			Value:    token,
			Path:     "/",
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
			Secure:   h.cookieSecure,
			MaxAge:   3600,
		})
	}

	writeJSON(w, http.StatusOK, apiSessionResponse{CSRFToken: token, SetupRequired: setupRequired})
}

func (h *Handler) apiLogin(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	username := strings.TrimSpace(body.Username)
	ip := clientIP(r)
	key := ip + "|" + strings.ToLower(username)

	if ok, retry := h.ipLimiter.Allow(ip); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		apiError(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}
	if ok, retry := h.limiter.Allow(key); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
		apiError(w, http.StatusTooManyRequests, "too many attempts, try again later")
		return
	}

	user, hash, err := h.users.ByUsername(r.Context(), username)
	if err != nil {
		h.ipLimiter.Fail(ip)
		h.limiter.Fail(key)
		dummyVerify(body.Password)
		apiError(w, http.StatusUnauthorized, "incorrect username or password")
		return
	}

	ok, verifyErr := auth.VerifyPassword(body.Password, hash)
	if verifyErr != nil || !ok || !user.IsActive {
		h.ipLimiter.Fail(ip)
		h.limiter.Fail(key)
		apiError(w, http.StatusUnauthorized, "incorrect username or password")
		return
	}

	h.ipLimiter.Reset(ip)
	h.limiter.Reset(key)

	raw, session, err := h.sessions.Create(r.Context(), user)
	if err != nil {
		log.Printf("create session: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.setSessionCookie(w, raw)
	h.clearCookie(w, csrfCookie)
	h.audit(r, user.ID, "login", user.Username)

	writeJSON(w, http.StatusOK, apiSessionResponse{
		User:      &apiUser{ID: user.ID, Username: user.Username, IsAdmin: user.IsAdmin},
		CSRFToken: session.CSRF,
	})
}

func (h *Handler) apiSetup(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}

	username := strings.TrimSpace(body.Username)
	if !usernameRe.MatchString(username) {
		apiError(w, http.StatusBadRequest, "username must be 3-32 characters: letters, digits, dot, underscore, or dash")
		return
	}
	if len(body.Password) < minPasswordLen {
		apiError(w, http.StatusBadRequest, fmt.Sprintf("password must be at least %d characters", minPasswordLen))
		return
	}

	user, err := h.users.CreateFirstAdmin(r.Context(), username, body.Password)
	if err != nil {
		switch {
		case errors.Is(err, auth.ErrSetupDone):
			apiError(w, http.StatusConflict, "setup already completed")
		case errors.Is(err, auth.ErrUsernameTaken):
			apiError(w, http.StatusConflict, "username is already taken")
		default:
			log.Printf("initial admin setup: %v", err)
			apiError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	raw, session, err := h.sessions.Create(r.Context(), user)
	if err != nil {
		log.Printf("create session: %v", err)
		apiError(w, http.StatusInternalServerError, "internal error")
		return
	}

	h.setSessionCookie(w, raw)
	h.clearCookie(w, csrfCookie)
	h.audit(r, user.ID, "setup.admin", user.Username)

	writeJSON(w, http.StatusOK, apiSessionResponse{
		User:      &apiUser{ID: user.ID, Username: user.Username, IsAdmin: user.IsAdmin},
		CSRFToken: session.CSRF,
	})
}

func (h *Handler) apiLogout(w http.ResponseWriter, r *http.Request) {
	if !h.requireCSRF(w, r) {
		return
	}

	session := auth.SessionFrom(r.Context())
	if session == nil {
		apiError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	if cookie, err := r.Cookie(h.sessionName()); err == nil {
		if err := h.sessions.Delete(r.Context(), cookie.Value); err != nil {
			log.Printf("delete session: %v", err)
		}
	}
	h.clearCookie(w, h.sessionName())
	h.audit(r, session.User.ID, "logout", session.User.Username)

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

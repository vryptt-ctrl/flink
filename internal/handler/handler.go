package handler

import (
	"database/sql"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"flink/internal/auth"
	"flink/internal/config"
	"flink/internal/storage"
)

const (
	sessionCookie = "flink_session"
	csrfCookie    = "flink_csrf"

	minPasswordLen = 8
	loginLimit     = 5
	loginIPLimit   = 20
	loginWindow    = 15 * time.Minute
	apiRequestRate = 240
)

type Handler struct {
	db           *sql.DB
	webFS        fs.FS
	users        *auth.Users
	sessions     *auth.Sessions
	limiter      *auth.Limiter
	store        storage.Store
	csp          string
	cookieSecure bool

	requestLimiter *auth.Limiter
	ipLimiter      *auth.Limiter
	maxUploadBytes int64
}

func New(db *sql.DB, webFS fs.FS, cfg config.Config, store storage.Store) *Handler {
	return &Handler{
		db:             db,
		webFS:          webFS,
		users:          auth.NewUsers(db),
		sessions:       auth.NewSessions(db),
		limiter:        auth.NewLimiter(loginLimit, loginWindow),
		store:          store,
		csp:            buildCSP(cfg.S3Endpoint()),
		cookieSecure:   cfg.CookieSecure,
		requestLimiter: auth.NewLimiter(apiRequestRate, time.Minute),
		ipLimiter:      auth.NewLimiter(loginIPLimit, loginWindow),
		maxUploadBytes: cfg.MaxUploadBytes,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /s/{token}", h.shareAccess)

	mux.HandleFunc("GET /api/me", h.apiMe)
	mux.HandleFunc("POST /api/login", h.apiLogin)
	mux.HandleFunc("POST /api/setup", h.apiSetup)
	mux.HandleFunc("POST /api/logout", h.apiLogout)

	mux.HandleFunc("GET /api/files", h.apiAuth(h.apiFiles))
	mux.HandleFunc("POST /api/files/folder", h.apiAuth(h.apiCreateFolder))
	mux.HandleFunc("POST /api/files/rename", h.apiAuth(h.apiRename))
	mux.HandleFunc("POST /api/files/copy", h.apiAuth(h.apiCopy))
	mux.HandleFunc("POST /api/files/move", h.apiAuth(h.apiMove))
	mux.HandleFunc("POST /api/files/delete", h.apiAuth(h.apiDelete))
	mux.HandleFunc("POST /api/files/upload", h.apiAuth(h.apiUpload))
	mux.HandleFunc("POST /api/files/zip", h.apiAuth(h.apiZip))
	mux.HandleFunc("GET /api/files/preview", h.apiAuth(h.apiPreview))
	mux.HandleFunc("GET /api/files/download", h.requireAuth(h.filesDownload))

	mux.HandleFunc("GET /api/trash", h.apiAuth(h.apiTrashList))
	mux.HandleFunc("POST /api/trash/restore", h.apiAuth(h.apiTrashRestore))
	mux.HandleFunc("POST /api/trash/purge", h.apiAuth(h.apiTrashPurge))
	mux.HandleFunc("POST /api/trash/empty", h.apiAuth(h.apiTrashEmpty))

	mux.HandleFunc("GET /api/shares", h.apiAuth(h.apiSharesList))
	mux.HandleFunc("POST /api/shares", h.apiAuth(h.apiSharesCreate))
	mux.HandleFunc("POST /api/shares/revoke", h.apiAuth(h.apiSharesRevoke))

	mux.HandleFunc("GET /api/admin/users", h.apiAdmin(h.apiAdminUsers))
	mux.HandleFunc("POST /api/admin/users", h.apiAdmin(h.apiAdminCreateUser))
	mux.HandleFunc("POST /api/admin/users/{id}/password", h.apiAdmin(h.apiAdminResetPassword))
	mux.HandleFunc("POST /api/admin/users/{id}/toggle", h.apiAdmin(h.apiAdminToggleUser))
	mux.HandleFunc("GET /api/admin/audit", h.apiAdmin(h.apiAdminAudit))

	mux.HandleFunc("GET /", h.spa)

	return h.securityHeaders(h.accessLog(h.withSession(mux)))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (h *Handler) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		log.Printf("%s %s %s %d %s", clientIP(r), r.Method, r.URL.Path, status, time.Since(start).Round(time.Millisecond))
	})
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	if err := h.db.PingContext(r.Context()); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if _, err := w.Write([]byte(`{"status":"ok"}` + "\n")); err != nil {
		log.Printf("write health response: %v", err)
	}
}

func (h *Handler) spa(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/s/") {
		http.NotFound(w, r)
		return
	}

	index, err := fs.ReadFile(h.webFS, "index.html")
	if err != nil {
		http.Error(w, "frontend not built", http.StatusInternalServerError)
		return
	}

	clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if clean != "." && clean != "" {
		if f, err := h.webFS.Open(clean); err == nil {
			info, statErr := f.Stat()
			f.Close()
			if statErr == nil && !info.IsDir() {
				if strings.HasPrefix(r.URL.Path, "/assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					w.Header().Set("Cache-Control", "no-cache")
				}
				http.FileServerFS(h.webFS).ServeHTTP(w, r)
				return
			}
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if _, err := w.Write(index); err != nil {
		log.Printf("write spa index: %v", err)
	}
}

func buildCSP(storageOrigin string) string {
	media := "'self'"
	img := "'self' data:"
	if storageOrigin != "" {
		media += " " + storageOrigin
		img += " " + storageOrigin
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self'",
		"img-src " + img,
		"media-src " + media,
		"frame-src " + media,
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
	}, "; ")
}

func (h *Handler) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", h.csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		if r.TLS != nil || h.cookieSecure {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) withSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(h.sessionName())
		if err == nil && cookie.Value != "" {
			sess, err := h.sessions.Get(r.Context(), cookie.Value)
			if err != nil {
				log.Printf("load session: %v", err)
			}
			if sess != nil {
				r = r.WithContext(auth.WithSession(r.Context(), sess))
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if auth.SessionFrom(r.Context()) == nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		next(w, r)
	}
}

func (h *Handler) sessionName() string {
	if h.cookieSecure {
		return "__Host-" + sessionCookie
	}
	return sessionCookie
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.sessionName(),
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
		MaxAge:   int(auth.SessionTTL.Seconds()),
	})
}

func (h *Handler) clearCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (h *Handler) audit(r *http.Request, userID int64, action, detail string) {
	var uid any
	if userID > 0 {
		uid = userID
	}
	var key any
	if detail != "" {
		key = detail
	}

	_, err := h.db.ExecContext(r.Context(),
		`INSERT INTO audit_log (user_id, action, object_key, ip) VALUES (?, ?, ?, ?)`,
		uid, action, key, clientIP(r))
	if err != nil {
		log.Printf("write audit log: %v", err)
	}
}

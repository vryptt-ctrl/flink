package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
)

const SessionTTL = 7 * 24 * time.Hour

type Session struct {
	User      User
	CSRF      string
	ExpiresAt time.Time
}

type Sessions struct {
	db *sql.DB
}

func NewSessions(db *sql.DB) *Sessions {
	return &Sessions{db: db}
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func (s *Sessions) Create(ctx context.Context, user User) (string, Session, error) {
	raw, err := randomToken(32)
	if err != nil {
		return "", Session{}, err
	}
	csrf, err := randomToken(32)
	if err != nil {
		return "", Session{}, err
	}

	expires := time.Now().Add(SessionTTL).UTC().Truncate(time.Second)
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO sessions (token, user_id, expires_at, csrf_token) VALUES (?, ?, ?, ?)`,
		hashToken(raw), user.ID, expires.Format(time.RFC3339Nano), csrf)
	if err != nil {
		return "", Session{}, err
	}

	return raw, Session{User: user, CSRF: csrf, ExpiresAt: expires}, nil
}

func (s *Sessions) Get(ctx context.Context, raw string) (*Session, error) {
	var (
		sess      Session
		admin     int
		active    int
		csrf      string
		expiresAt string
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.username, u.is_admin, u.is_active, s.csrf_token, s.expires_at
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token = ?`, hashToken(raw)).
		Scan(&sess.User.ID, &sess.User.Username, &admin, &active, &csrf, &expiresAt)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	expires, err := time.Parse(time.RFC3339Nano, expiresAt)
	if err != nil {
		return nil, err
	}

	if csrf == "" || active == 0 || time.Now().After(expires) {
		_ = s.Delete(ctx, raw)
		return nil, nil
	}

	sess.User.IsAdmin = admin == 1
	sess.User.IsActive = true
	sess.CSRF = csrf
	sess.ExpiresAt = expires
	return &sess, nil
}

func (s *Sessions) Delete(ctx context.Context, raw string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token = ?`, hashToken(raw))
	return err
}

func (s *Sessions) DeleteForUser(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID)
	return err
}

func (s *Sessions) DeleteExpired(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`DELETE FROM sessions WHERE expires_at < ?`, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

type sessionKey struct{}

func WithSession(ctx context.Context, sess *Session) context.Context {
	return context.WithValue(ctx, sessionKey{}, sess)
}

func SessionFrom(ctx context.Context) *Session {
	sess, _ := ctx.Value(sessionKey{}).(*Session)
	return sess
}

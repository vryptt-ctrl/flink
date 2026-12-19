package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"flink/internal/auth"
	"flink/internal/config"
	"flink/internal/db"
	"flink/internal/handler"
	"flink/internal/storage"
	"flink/internal/webapp"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg := config.Load()

	database, err := db.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer database.Close()

	if count, err := auth.NewUsers(database).Count(context.Background()); err == nil && count == 0 {
		log.Printf("first run: open /setup to create the first admin account")
	}

	if err := auth.NewSessions(database).DeleteExpired(context.Background()); err != nil {
		log.Printf("clean up expired sessions: %v", err)
	}

	if cfg.AuditRetentionDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -cfg.AuditRetentionDays).UTC().Format(time.RFC3339Nano)
		if _, err := database.Exec(`DELETE FROM audit_log WHERE created_at < ?`, cutoff); err != nil {
			log.Printf("prune audit log: %v", err)
		}
	}

	if !cfg.CookieSecure {
		log.Printf("warning: COOKIE_SECURE is false; enable it when serving over HTTPS")
	}

	endpoint := cfg.S3Endpoint()

	var store storage.Store
	s3store, err := storage.NewS3(storage.S3Options{
		Endpoint:   endpoint,
		AccessKey:  cfg.R2AccessKeyID,
		SecretKey:  cfg.R2SecretAccessKey,
		Bucket:     cfg.R2Bucket,
		RootPrefix: cfg.RootPrefix,
	})
	if err != nil {
		if !errors.Is(err, storage.ErrNotConfigured) {
			return err
		}
		log.Printf("R2 is not configured; file browser disabled")
	} else {
		store = s3store
	}

	h := handler.New(database, webapp.FS(), cfg, store)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           h.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("FLink listening on http://localhost%s", cfg.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

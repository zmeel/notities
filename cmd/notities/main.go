// Command notities runs the notes app: one binary with a SQLite database.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/zmeel/notities/internal/store"
	"github.com/zmeel/notities/internal/web"
)

const shutdownTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("notities stopped", "error", err)
		os.Exit(1)
	}
}

// config is everything read from the environment.
type config struct {
	addr string
	data string
	web  web.Config
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, cfg.data)
	if err != nil {
		return err
	}
	defer st.Close()
	handler, err := web.New(cfg.web, st)
	if err != nil {
		return err
	}
	return serve(ctx, cfg.addr, handler)
}

// loadConfig reads the NOTITIES_* variables described in SPEC.md.
func loadConfig() (config, error) {
	password := os.Getenv("NOTITIES_PASSWORD")
	if password == "" {
		return config{}, errors.New("NOTITIES_PASSWORD is not set")
	}
	maxUpload, err := maxUploadBytes()
	if err != nil {
		return config{}, err
	}
	data := envOr("NOTITIES_DATA", "./data")
	webCfg := web.Config{
		Password:     password,
		SecureCookie: envOr("NOTITIES_SECURE_COOKIE", "true") != "false",
		UploadDir:    filepath.Join(data, "uploads"),
		MaxUpload:    maxUpload,
	}
	return config{addr: envOr("NOTITIES_ADDR", ":8080"), data: data, web: webCfg}, nil
}

func maxUploadBytes() (int64, error) {
	megabytes, err := strconv.ParseInt(envOr("NOTITIES_MAX_UPLOAD_MB", "200"), 10, 64)
	if err != nil || megabytes <= 0 {
		return 0, errors.New("NOTITIES_MAX_UPLOAD_MB must be a positive number")
	}
	return megabytes << 20, nil
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

// openStore opens the database in the data directory and clears expired
// sessions, which only matter at login.
func openStore(ctx context.Context, data string) (*store.Store, error) {
	if err := os.MkdirAll(data, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	st, err := store.Open(ctx, filepath.Join(data, "notities.db"))
	if err != nil {
		return nil, err
	}
	if err := st.DeleteExpiredSessions(ctx); err != nil {
		slog.Warn("delete expired sessions", "error", err)
	}
	return st, nil
}

// serve runs the HTTP server until ctx is cancelled, then lets running
// requests finish.
func serve(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	slog.Info("notities started", "addr", addr)
	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

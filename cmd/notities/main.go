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
	"runtime/debug"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata" // the container has no time zone files; TZ needs these

	"github.com/zmeel/notities/internal/backup"
	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/store"
	"github.com/zmeel/notities/internal/vulns"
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
	addr    string
	data    string
	backups int
	vulns   *vulnConfig // nil: no daily vulnerability check
	web     web.Config
}

// vulnConfig is what the daily check of known vulnerabilities needs.
type vulnConfig struct {
	sources     []vulns.Source
	githubToken string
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
	startBackups(ctx, st, cfg)
	startVulnChecks(ctx, st, cfg.vulns)
	handler, err := web.New(cfg.web, st)
	if err != nil {
		return err
	}
	return serve(ctx, cfg.addr, handler)
}

// loadConfig reads the NOTITIES_* variables described in SPEC.md.
func loadConfig() (config, error) {
	data := envOr("NOTITIES_DATA", "./data")
	webCfg, err := loadWebConfig(data)
	if err != nil {
		return config{}, err
	}
	backups, err := backupCount()
	if err != nil {
		return config{}, err
	}
	vulnCfg, err := loadVulnConfig()
	if err != nil {
		return config{}, err
	}
	addr := envOr("NOTITIES_ADDR", ":8080")
	return config{addr: addr, data: data, backups: backups, vulns: vulnCfg, web: webCfg}, nil
}

// loadVulnConfig reads whether to check for known vulnerabilities, and the
// files with the packages of other apps.
func loadVulnConfig() (*vulnConfig, error) {
	switch envOr("NOTITIES_VULN_CHECK", "off") {
	case "off":
		return nil, nil
	case "on":
	default:
		return nil, errors.New("NOTITIES_VULN_CHECK must be on or off")
	}
	sources, err := vulns.ParseSources(os.Getenv("NOTITIES_VULN_REPOS"))
	if err != nil {
		return nil, fmt.Errorf("NOTITIES_VULN_REPOS: %w", err)
	}
	return &vulnConfig{sources: sources, githubToken: os.Getenv("NOTITIES_GITHUB_TOKEN")}, nil
}

func loadWebConfig(data string) (web.Config, error) {
	password, token, err := secrets()
	if err != nil {
		return web.Config{}, err
	}
	maxUpload, err := maxUploadBytes()
	if err != nil {
		return web.Config{}, err
	}
	return web.Config{
		Password:     password,
		SecureCookie: envOr("NOTITIES_SECURE_COOKIE", "true") != "false",
		UploadDir:    filepath.Join(data, "uploads"),
		FilesDir:     filepath.Join(data, "files"),
		MemosDir:     filepath.Join(data, "memos"),
		BackupDir:    filepath.Join(data, "backups"),
		MaxUpload:    maxUpload,
		APIToken:     token,
	}, nil
}

// secrets reads the login password and the token other apps use for
// /api/. An empty token turns the API off; a short one is easy to guess.
func secrets() (password, token string, err error) {
	password, token = os.Getenv("NOTITIES_PASSWORD"), os.Getenv("NOTITIES_API_TOKEN")
	if password == "" {
		return "", "", errors.New("NOTITIES_PASSWORD is not set")
	}
	if token != "" && len(token) < web.MinAPITokenSize {
		return "", "", fmt.Errorf("NOTITIES_API_TOKEN must be at least %d characters", web.MinAPITokenSize)
	}
	return password, token, nil
}

// backupCount is how many daily copies to keep; 0 turns backups off.
func backupCount() (int, error) {
	count, err := strconv.Atoi(envOr("NOTITIES_BACKUPS", "7"))
	if err != nil || count < 0 {
		return 0, errors.New("NOTITIES_BACKUPS must be 0 or a positive number")
	}
	return count, nil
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

// startBackups keeps daily copies of the database in data/backups until ctx
// ends.
func startBackups(ctx context.Context, st *store.Store, cfg config) {
	if cfg.backups == 0 {
		return
	}
	daily := backup.Daily{
		Store: st,
		Files: files.New(filepath.Join(cfg.data, "files")),
		Dir:   cfg.web.BackupDir,
		Keep:  cfg.backups,
		Now:   time.Now,
	}
	go daily.Run(ctx)
}

// vulnRequestTimeout limits one request to GitHub or OSV.dev.
const vulnRequestTimeout = time.Minute

// startVulnChecks checks the packages of Notities and the other apps against
// OSV.dev once a day, until ctx ends.
func startVulnChecks(ctx context.Context, st *store.Store, cfg *vulnConfig) {
	if cfg == nil {
		return
	}
	info, _ := debug.ReadBuildInfo()
	client := &http.Client{Timeout: vulnRequestTimeout}
	checker := vulns.Checker{
		Store:   st,
		GitHub:  vulns.GitHub{HTTP: client, BaseURL: vulns.GitHubURL, Token: cfg.githubToken},
		OSV:     vulns.OSV{HTTP: client, BaseURL: vulns.OSVURL},
		Sources: cfg.sources,
		Self:    vulns.SelfPackages(info),
		Now:     time.Now,
	}
	go checker.Run(ctx)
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

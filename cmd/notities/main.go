// Command notities runs the notes app: one binary with a SQLite database.
package main

import (
	"cmp"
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
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // the container has no time zone files; TZ needs these
	"unicode"

	"github.com/zmeel/notities/internal/backup"
	"github.com/zmeel/notities/internal/carddav"
	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/fail2ban"
	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/store"
	"github.com/zmeel/notities/internal/vulns"
	"github.com/zmeel/notities/internal/web"
)

const (
	shutdownTimeout = 10 * time.Second
	probeWait       = 2 * time.Second // for a server that handles changes a little later
)

func main() {
	work := run
	if len(os.Args) > 1 && os.Args[1] == "contacten-proef" {
		work = probeContacts
	}
	if err := work(); err != nil {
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
	f2b     f2bConfig
	carddav *carddav.Client // nil: no link with Synology Contacts
	web     web.Config
}

// f2bConfig is what the daily summary of Fail2Ban needs.
type f2bConfig struct {
	path  string   // the database of Fail2Ban; empty: no summary
	watch []string // jails where a single ban pins the note
}

// vulnConfig is what the daily check of known vulnerabilities needs.
type vulnConfig struct {
	sources     []vulns.Source
	githubToken string
}

// probeContacts reports how the server with contacts handles changes. The
// optional argument is a name to look up.
func probeContacts() error {
	client, err := loadCardDAV()
	if err != nil {
		return err
	}
	if client == nil {
		return errors.New("NOTITIES_CONTACTS_URL is not set")
	}
	probe := carddav.Probe{Client: client, Out: os.Stdout, Wait: probeWait}
	return probe.Run(context.Background(), strings.Join(os.Args[2:], " "))
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	st, err := openStore(ctx, cfg.data, cfg.web.Password)
	if err != nil {
		return err
	}
	defer st.Close()
	cfg.web.Contacts = startJobs(ctx, st, cfg)
	handler, err := web.New(cfg.web, st)
	if err != nil {
		return err
	}
	go handler.WatchPhotos(ctx)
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
	vulnCfg, vulnErr := loadVulnConfig()
	dav, davErr := loadCardDAV()
	if err := errors.Join(vulnErr, davErr); err != nil {
		return config{}, err
	}
	f2b := f2bConfig{os.Getenv("NOTITIES_FAIL2BAN"), strings.FieldsFunc(os.Getenv("NOTITIES_FAIL2BAN_WATCH"), isListSeparator)}
	addr := envOr("NOTITIES_ADDR", ":8080")
	return config{addr: addr, data: data, backups: backups, vulns: vulnCfg, f2b: f2b, carddav: dav, web: webCfg}, nil
}

// loadCardDAV reads where the contacts are; without an address there is no
// link with Synology Contacts.
func loadCardDAV() (*carddav.Client, error) {
	address := os.Getenv("NOTITIES_CONTACTS_URL")
	if address == "" {
		return nil, nil
	}
	check := envOr("NOTITIES_CONTACTS_CERT_CHECK", "on")
	if check != "on" && check != "off" {
		return nil, errors.New("NOTITIES_CONTACTS_CERT_CHECK must be on or off")
	}
	client, err := carddav.New(address, os.Getenv("NOTITIES_CONTACTS_USER"), os.Getenv("NOTITIES_CONTACTS_PASSWORD"), check == "on")
	if err != nil {
		return nil, fmt.Errorf("NOTITIES_CONTACTS_URL, _USER and _PASSWORD: %w", err)
	}
	return client, nil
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
	cfg, err := secrets()
	if err != nil {
		return web.Config{}, err
	}
	cfg.MaxUpload, err = maxUploadBytes()
	if err != nil {
		return web.Config{}, err
	}
	cfg.SecureCookie = envOr("NOTITIES_SECURE_COOKIE", "true") != "false"
	cfg.UploadDir = filepath.Join(data, "uploads")
	cfg.FilesDir = filepath.Join(data, "files")
	cfg.MemosDir = filepath.Join(data, "memos")
	cfg.BackupDir = filepath.Join(data, "backups")
	cfg.PhotosDir = os.Getenv("NOTITIES_PHOTOS") // empty: no link with Synology Photos
	return cfg, nil
}

// secrets reads the login password and the API tokens.
func secrets() (web.Config, error) {
	password := os.Getenv("NOTITIES_PASSWORD")
	if password == "" {
		return web.Config{}, errors.New("NOTITIES_PASSWORD is not set")
	}
	links, logs, err := apiTokens()
	return web.Config{Password: password, LinksToken: links, LogTokens: logs}, err
}

// apiTokens reads the token of the iPhone shortcut (/api/links) and those
// of the other apps (/api/log, one per app). NOTITIES_API_TOKEN, the one
// shared token of earlier versions, still opens a route that has no token
// of its own, so an update does not break the shortcut or the apps.
func apiTokens() (links string, logs []string, err error) {
	shared := os.Getenv("NOTITIES_API_TOKEN")
	if shared != "" {
		slog.Warn("NOTITIES_API_TOKEN is shared by all apps; use NOTITIES_LINKS_TOKEN and NOTITIES_LOG_TOKENS instead")
	}
	links = cmp.Or(os.Getenv("NOTITIES_LINKS_TOKEN"), shared)
	logs = strings.FieldsFunc(cmp.Or(os.Getenv("NOTITIES_LOG_TOKENS"), shared), isListSeparator)
	if err := checkTokens("the token for /api/links", []string{links}); err != nil {
		return "", nil, err
	}
	return links, logs, checkTokens("a token for /api/log", logs)
}

// checkTokens refuses tokens that are easy to guess. It names the token by
// its use and number, never by its value.
func checkTokens(use string, tokens []string) error {
	for i, token := range tokens {
		if token == "" {
			continue
		}
		if err := web.CheckAPIToken(token); err != nil {
			return fmt.Errorf("%s (number %d) %w; make one with: openssl rand -hex 24", use, i+1, err)
		}
	}
	return nil
}

func isListSeparator(r rune) bool { return r == ',' || unicode.IsSpace(r) }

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
// sessions, which only matter at login. After a password change it ends
// all sessions.
func openStore(ctx context.Context, data, password string) (*store.Store, error) {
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
	if err := web.LogOutAfterPasswordChange(ctx, st, password); err != nil {
		_ = st.Close()
		return nil, err
	}
	return st, nil
}

// startJobs starts the work Notities does by itself, until ctx ends. It
// returns the job that copies contacts, which the user can also start.
func startJobs(ctx context.Context, st *store.Store, cfg config) *contacts.Syncer {
	startBackups(ctx, st, cfg)
	startVulnChecks(ctx, st, cfg.vulns)
	startFail2banSummaries(ctx, st, cfg.f2b)
	return startContacts(ctx, st, cfg.carddav)
}

// startContacts keeps the contacts up to date until ctx ends.
func startContacts(ctx context.Context, st *store.Store, client *carddav.Client) *contacts.Syncer {
	if client == nil {
		return nil
	}
	syncer := contacts.NewSyncer(st, client)
	go syncer.Run(ctx)
	return syncer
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

// fail2banHour is the hour of the day the summary of Fail2Ban is written.
const fail2banHour = 6

// startFail2banSummaries writes a summary of the bans of Fail2Ban in a note
// every morning, until ctx ends.
func startFail2banSummaries(ctx context.Context, st *store.Store, cfg f2bConfig) {
	if cfg.path == "" {
		return
	}
	daily := fail2ban.Daily{Store: st, Path: cfg.path, Watch: cfg.watch, Hour: fail2banHour, Now: time.Now}
	go daily.Run(ctx)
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

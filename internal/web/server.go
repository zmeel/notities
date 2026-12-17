// Package web serves the notes app as server-rendered HTML pages.
package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"sync"

	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/linkpreview"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

//go:embed templates static
var embedded embed.FS

// Config holds the settings of the web server.
type Config struct {
	Password     string // the one password that gives access
	SecureCookie bool   // send the session cookie over HTTPS only
	UploadDir    string // where uploaded Memos files wait for import
	FilesDir     string // where attachments are kept
	MemosDir     string // where the user copies files that Memos kept on disk
	BackupDir    string // where the daily copies of the database are kept
	MaxUpload    int64  // maximum size of an uploaded file in bytes
	APIToken     string // lets other apps use /api/; empty turns the API off
}

// Server handles all HTTP requests of the app.
type Server struct {
	cfg      Config
	store    *store.Store
	files    *files.Store
	markdown *markdown.Renderer
	pages    map[string]*template.Template
	limiter  *loginLimiter
	handler  http.Handler
	logLock  sync.Mutex // see appendLog
	linkLock sync.Mutex // see linkNoteNamed
	fetcher  linkpreview.Fetcher

	static       fs.FS  // the embedded static directory
	assetVersion string // fingerprint of the static files, see assetVersion
}

// New prepares a server. It fails when a template cannot be parsed.
func New(cfg Config, st *store.Store) (*Server, error) {
	s := &Server{
		cfg:      cfg,
		store:    st,
		files:    files.New(cfg.FilesDir),
		markdown: markdown.NewRenderer(),
		limiter:  newLoginLimiter(),
		fetcher:  linkpreview.Fetcher{Client: &http.Client{Timeout: linkFetchTimeout}},
	}
	if err := s.loadStatic(); err != nil {
		return nil, err
	}
	pages, err := loadPages(s.templateFuncs())
	if err != nil {
		return nil, fmt.Errorf("load templates: %w", err)
	}
	s.pages = pages
	s.handler = s.routes()
	return s, nil
}

// ServeHTTP makes Server an http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

// routes connects URLs to handlers. Everything except the login page,
// static files and the files that make the app installable requires a
// session. Cross-origin form posts are refused.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticHandler(s.static))
	mux.HandleFunc("GET /manifest.webmanifest", s.webManifest)
	mux.HandleFunc("GET /sw.js", s.serviceWorker)
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	s.apiRoutes(mux)
	mux.Handle("/", s.requireLogin(s.appRoutes()))
	return http.NewCrossOriginProtection().Handler(mux)
}

func (s *Server) appRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /unsorted", s.unsorted)
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("GET /tasks", s.tasks)
	mux.HandleFunc("GET /export", s.exportNotes)
	mux.HandleFunc("POST /logout", s.logout)
	mux.HandleFunc("POST /theme", s.switchTheme)
	s.topicRoutes(mux)
	s.noteRoutes(mux)
	s.attachmentRoutes(mux)
	s.historyRoutes(mux)
	s.settingsRoutes(mux)
	s.importRoutes(mux)
	s.linkRoutes(mux)
	return mux
}

// loadStatic finds the embedded static files and fingerprints them.
func (s *Server) loadStatic() error {
	static, err := fs.Sub(embedded, "static")
	if err != nil {
		return fmt.Errorf("open static files: %w", err)
	}
	s.static = static
	s.assetVersion, err = assetVersion(static)
	return err
}

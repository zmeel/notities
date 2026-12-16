// Package web serves the notes app as server-rendered HTML pages.
package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

//go:embed templates static
var files embed.FS

// Config holds the settings of the web server.
type Config struct {
	Password     string // the one password that gives access
	SecureCookie bool   // send the session cookie over HTTPS only
	UploadDir    string // where uploaded Memos files wait for import
	MaxUpload    int64  // maximum size of an uploaded file in bytes
}

// Server handles all HTTP requests of the app.
type Server struct {
	cfg      Config
	store    *store.Store
	markdown *markdown.Renderer
	pages    map[string]*template.Template
	limiter  *loginLimiter
	handler  http.Handler
}

// New prepares a server. It fails when a template cannot be parsed.
func New(cfg Config, st *store.Store) (*Server, error) {
	s := &Server{
		cfg:      cfg,
		store:    st,
		markdown: markdown.NewRenderer(),
		limiter:  newLoginLimiter(),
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

// routes connects URLs to handlers. Everything except the login page and
// static files requires a session. Cross-origin form posts are refused.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /static/", staticHandler())
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.login)
	mux.Handle("/", s.requireLogin(s.appRoutes()))
	return http.NewCrossOriginProtection().Handler(mux)
}

func (s *Server) appRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /unsorted", s.unsorted)
	mux.HandleFunc("GET /search", s.search)
	mux.HandleFunc("POST /logout", s.logout)
	s.topicRoutes(mux)
	s.noteRoutes(mux)
	s.importRoutes(mux)
	return mux
}

// staticHandler serves CSS and JavaScript. They are small and change only
// with a new release, so browsers may cache them for an hour.
func staticHandler() http.Handler {
	static, _ := fs.Sub(files, "static") // fails only for an invalid name, and "static" is valid
	fileServer := http.StripPrefix("/static/", http.FileServerFS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		fileServer.ServeHTTP(w, r)
	})
}

package web

import (
	"bytes"
	"context"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// page is what every template receives. Data holds the page's own content.
type page struct {
	Title        string
	LoggedIn     bool
	Tree         *store.Tree
	Unsorted     int     // number of unsorted notes, shown in the sidebar
	Archived     int     // number of archived notes, shown in the sidebar
	PhotosOn     bool    // a photo library is connected: offer to pick photos from it
	CurrentTopic int64   // highlighted in the sidebar; offered as search scope
	Query        string  // shown in the search field
	SearchTopic  int64   // search only within this topic (search page only)
	Path         string  // URL path, to highlight the current menu item
	Flash        *flash  // one-time message after an action
	Look         look    // the line spacing, text size and widths, as classes on <html>
	Theme        string  // "light" or "dark" when chosen on this device, else ""
	Up           *upLink // the arrow to the level above; nil on the home page
	Crumbs       *trail  // the path to the level above, shown instead of Up on wide screens
	Data         any
}

// HTMLClass returns the classes for <html>: the look and the theme.
func (p *page) HTMLClass() string {
	var classes []string
	if p.Look != nil {
		classes = append(classes, p.Look.classes())
	}
	if p.Theme != "" {
		classes = append(classes, "theme-"+p.Theme)
	}
	return strings.Join(classes, " ")
}

// loadPages parses each page in templates/pages together with the layout
// and the partials, so every page can use them.
func loadPages(funcs template.FuncMap) (map[string]*template.Template, error) {
	pageFiles, err := fs.Glob(embedded, "templates/pages/*.html")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]*template.Template, len(pageFiles))
	for _, file := range pageFiles {
		tmpl, err := template.New("layout.html").Funcs(funcs).ParseFS(embedded,
			"templates/layout.html", "templates/partials/*.html", file)
		if err != nil {
			return nil, err
		}
		pages[strings.TrimSuffix(path.Base(file), ".html")] = tmpl
	}
	return pages, nil
}

// render shows a full page with the sidebar.
func (s *Server) render(w http.ResponseWriter, r *http.Request, name, title string, data any) {
	p, err := s.basePage(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Title, p.Data = title, data
	p.placeIn(data)
	s.execute(w, r, name, "layout.html", p, http.StatusOK)
}

// basePage fills in what the layout needs on every page.
func (s *Server) basePage(w http.ResponseWriter, r *http.Request) (*page, error) {
	tree, err := s.store.Tree(r.Context())
	if err != nil {
		return nil, err
	}
	unsorted, archived, err := s.sidebarCounts(r.Context())
	if err != nil {
		return nil, err
	}
	settings, err := s.loadSettings(r.Context())
	if err != nil {
		return nil, err
	}
	return &page{LoggedIn: true, Tree: tree, Unsorted: unsorted, Archived: archived, Flash: s.popFlash(w, r),
		Path: r.URL.Path, Look: settings.Look, PhotosOn: s.photos != nil}, nil
}

// sidebarCounts returns the numbers behind "Ongesorteerd" and "Archief".
func (s *Server) sidebarCounts(ctx context.Context) (unsorted, archived int, err error) {
	unsorted, err = s.store.CountUnsorted(ctx)
	if err == nil {
		archived, err = s.store.CountArchived(ctx)
	}
	return unsorted, archived, err
}

// execute renders into a buffer first, so a template error never leaves
// half a page in the browser.
func (s *Server) execute(w http.ResponseWriter, r *http.Request, name, block string, data any, status int) {
	if p, ok := data.(*page); ok {
		p.Theme = themeFrom(r)
		if p.Look == nil {
			p.Look = s.savedLook(r.Context())
		}
	}
	var buf bytes.Buffer
	if err := s.pages[name].ExecuteTemplate(&buf, block, data); err != nil {
		slog.Error("render page", "page", name, "error", err)
		http.Error(w, "De pagina kon niet worden getoond.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// fail shows a "not found" page for missing records and logs other errors.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	status, message := http.StatusInternalServerError, "Er ging iets mis. Probeer het opnieuw."
	if errors.Is(err, store.ErrNotFound) {
		status, message = http.StatusNotFound, "Deze pagina bestaat niet (meer)."
	} else {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	s.showError(w, r, status, message)
}

// showError renders the error page with a message for the user.
func (s *Server) showError(w http.ResponseWriter, r *http.Request, status int, message string) {
	p := &page{LoggedIn: true, Title: "Fout", Tree: &store.Tree{}, Data: message, Up: homeUp(), Crumbs: &trail{}}
	if tree, treeErr := s.store.Tree(r.Context()); treeErr == nil {
		p.Tree = tree
	}
	s.execute(w, r, "error", "layout.html", p, status)
}

// redirect sends the browser to another page after a form post.
func redirect(w http.ResponseWriter, r *http.Request, url string) {
	http.Redirect(w, r, url, http.StatusSeeOther)
}

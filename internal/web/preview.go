package web

import (
	"html/template"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/markdown"
)

// notePreview renders the text of the editor the way the note page shows
// it: the title as a heading, then the text. The editor shows it when you
// stop typing for a moment.
func (s *Server) notePreview(w http.ResponseWriter, r *http.Request) {
	content := strings.ReplaceAll(r.FormValue("content"), "\r\n", "\n")
	title, body := markdown.TitleAndBody(r.FormValue("title"), content)
	html, err := s.renderLinked(r.Context(), body, formID(r, "topic"))
	if err != nil {
		http.Error(w, "voorbeeld mislukt", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if title != "" {
		_, _ = w.Write([]byte(`<h1 class="page-title">` + template.HTMLEscapeString(title) + "</h1>\n"))
	}
	_, _ = w.Write([]byte(html))
}

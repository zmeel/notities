package web

import (
	"html/template"
	"log/slog"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// cardBlock returns a note with the start of its text: rendered Markdown
// for an ordinary note, and for a link note how many links it has and the
// newest titles.
func (s *Server) cardBlock(note store.Note) noteBlock {
	if note.Kind == store.KindLinks {
		return noteBlock{Note: note, Excerpt: linkNoteSummary(note.Content)}
	}
	return noteBlock{Note: note, Preview: s.renderPreview(note)}
}

// renderPreview renders the start of a note for a card. When that fails,
// the card shows plain text, so one odd note does not break the page.
func (s *Server) renderPreview(note store.Note) template.HTML {
	html, err := s.markdown.RenderPreview(markdown.PreviewSource(note.Title, note.Content))
	if err != nil {
		slog.Error("render note preview", "note", note.ID, "error", err)
		return template.HTML("<p>" + template.HTMLEscapeString(markdown.Summary(note.Title, note.Content)) + "</p>") //nolint:gosec // escaped
	}
	return html
}

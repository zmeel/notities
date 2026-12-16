package web

import (
	"context"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"

	"github.com/zmeel/notities/internal/markdown"
)

// renderLinked renders Markdown with its [[wiki links]] pointing at notes.
// Links to notes that do not exist offer to create one in topicID.
func (s *Server) renderLinked(ctx context.Context, source string, topicID int64) (template.HTML, error) {
	ids, err := s.store.NoteIDsByTitle(ctx, markdown.LinkTargets(source))
	if err != nil {
		return "", err
	}
	return s.renderMarkdown(markdown.ResolveWikiLinks(source, ids, topicID)), nil
}

const suggestionLimit = 8

// noteTitles answers the editor with titles to link to, as JSON.
func (s *Server) noteTitles(w http.ResponseWriter, r *http.Request) {
	notes, err := s.store.NotesWithTitle(r.Context(), r.URL.Query().Get("q"), suggestionLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	titles := make([]string, 0, len(notes))
	for _, note := range notes {
		titles = append(titles, markdown.FullTitle(note.Title, note.Content))
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(titles); err != nil {
		slog.Warn("send note titles", "error", err)
	}
}

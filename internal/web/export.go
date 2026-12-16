package web

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/zmeel/notities/internal/export"
)

// exportNotes sends all notes as a zip of Markdown files.
func (s *Server) exportNotes(w http.ResponseWriter, r *http.Request) {
	tree, err := s.store.Tree(r.Context())
	notes, notesErr := s.store.AllNotes(r.Context())
	if err = errors.Join(err, notesErr); err != nil {
		s.fail(w, r, err)
		return
	}
	name := "notities-" + time.Now().Format("2006-01-02") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// The archive is streamed, so a failure halfway can only be logged.
	if err := export.Write(w, tree, notes); err != nil {
		slog.Error("export notes", "error", err)
	}
}

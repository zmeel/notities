package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/zmeel/notities/internal/export"
	"github.com/zmeel/notities/internal/photos"
)

// exportNotes sends all notes as a zip of Markdown files.
func (s *Server) exportNotes(w http.ResponseWriter, r *http.Request) {
	archive, err := s.exportArchive(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	name := "notities-" + time.Now().Format("2006-01-02") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// The archive is streamed, so a failure halfway can only be logged.
	if err := export.Write(w, archive); err != nil {
		slog.Error("export notes", "error", err)
	}
}

func (s *Server) exportArchive(ctx context.Context) (export.Archive, error) {
	tree, err := s.store.Tree(ctx)
	notes, notesErr := s.store.AllNotes(ctx)
	ownErr := errors.Join(s.writeOutContacts(ctx, notes), s.writeOutMonths(ctx, notes))
	attachments, attachmentsErr := s.store.AllAttachments(ctx)
	open := func(hash string) (io.ReadCloser, error) { return s.files.Open(hash) }
	archive := export.Archive{Tree: tree, Notes: notes, Attachments: attachments, Open: open}
	if s.photos != nil {
		archive.OpenPhoto = s.openOriginal
	}
	return archive, errors.Join(err, notesErr, ownErr, attachmentsErr)
}

// openOriginal opens a photo as it was taken, for the export.
func (s *Server) openOriginal(p string) (io.ReadCloser, time.Time, error) {
	file, _, err := s.photos.Photo(p, photos.Original)
	if errors.Is(err, photos.ErrNotFound) {
		return nil, time.Time{}, fs.ErrNotExist
	}
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, time.Time{}, fmt.Errorf("photo %s: %w", p, err)
	}
	return file, info.ModTime(), nil
}

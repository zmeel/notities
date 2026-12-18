package web

import (
	"context"
	"net/http"
	"path"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// filesPerPage is how many attachments the attachments page shows, and how
// many more each time.
const filesPerPage = 100

// attachmentRow is an attachment with the note it belongs to.
type attachmentRow struct {
	File store.Attachment
	Note store.Note
}

// filesData is what the attachments page shows.
type filesData struct {
	Files []attachmentRow
	Total int // files in all active notes
}

// More is how many files the "Meer bijlagen" link asks for, or 0 when all
// are shown.
func (d filesData) More() int {
	if len(d.Files) >= d.Total {
		return 0
	}
	return len(d.Files) + filesPerPage
}

// attachmentsPage lists the attachments of active notes that are not
// images, newest first. Images have their own page.
func (s *Server) attachmentsPage(w http.ResponseWriter, r *http.Request) {
	data, err := s.loadFiles(r.Context(), shownCount(r, filesPerPage))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "attachments", "Bijlagen", data)
}

func (s *Server) loadFiles(ctx context.Context, count int) (filesData, error) {
	total, err := s.store.CountFiles(ctx)
	if err != nil {
		return filesData{}, err
	}
	files, err := s.store.Files(ctx, count)
	if err != nil {
		return filesData{}, err
	}
	rows, err := s.withTheirNotes(ctx, files)
	return filesData{Files: rows, Total: total}, err
}

// withTheirNotes pairs each attachment with its note.
func (s *Server) withTheirNotes(ctx context.Context, files []store.Attachment) ([]attachmentRow, error) {
	ids := make([]int64, len(files))
	for i, file := range files {
		ids[i] = file.NoteID
	}
	notes, err := s.store.NotesByID(ctx, ids)
	rows := make([]attachmentRow, 0, len(files))
	for _, file := range files {
		if note, ok := notes[file.NoteID]; ok {
			rows = append(rows, attachmentRow{File: file, Note: note})
		}
	}
	return rows, err
}

// fileKind is a short name for the type of a file, from its extension:
// "PDF", "DOCX", or "Bestand" without one.
func fileKind(a store.Attachment) string {
	if extension := strings.TrimPrefix(path.Ext(a.Filename), "."); extension != "" && len(extension) <= 5 {
		return strings.ToUpper(extension)
	}
	return "Bestand"
}

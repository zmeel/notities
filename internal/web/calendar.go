package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

func (s *Server) calendarRoutes(mux *http.ServeMux) {
	s.eventRoutes(mux)
	mux.HandleFunc("POST /calendar/sync", s.syncCalendar)
	mux.HandleFunc("GET /calendar", s.thisMonth)
	mux.HandleFunc("GET /calendar/{month}", s.showMonth)
	mux.HandleFunc("GET /calendar/{month}/write", s.writeMonth)
	mux.HandleFunc("POST /calendar/{month}", s.createMonth)
}

func monthURL(m calendar.Month) string { return "/calendar/" + m.String() }

// loadMonth reads the month in the URL, and the id of its note or 0. When
// that fails it has already answered the request and returns false.
func (s *Server) loadMonth(w http.ResponseWriter, r *http.Request) (calendar.Month, int64, bool) {
	month, err := calendar.ParseMonth(r.PathValue("month"))
	if err != nil || s.cfg.Calendar == nil {
		s.fail(w, r, store.ErrNotFound)
		return month, 0, false
	}
	notes, err := s.store.MonthNotes(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return month, 0, false
	}
	return month, notes[month.String()], true
}

func (s *Server) thisMonth(w http.ResponseWriter, r *http.Request) {
	redirect(w, r, monthURL(calendar.MonthOf(time.Now())))
}

// showMonth shows a month. One with a note is shown on the page of the note.
func (s *Server) showMonth(w http.ResponseWriter, r *http.Request) {
	month, noteID, ok := s.loadMonth(w, r)
	if !ok {
		return
	}
	if noteID != 0 {
		redirect(w, r, noteURL(noteID))
		return
	}
	view, err := s.monthView(r.Context(), month)
	tree, treeErr := s.store.Tree(r.Context())
	if err = errors.Join(err, treeErr); err != nil {
		s.fail(w, r, err)
		return
	}
	topicID := s.cfg.Calendar.Status().TopicID
	view.path = topicCrumbs(tree, topicID)
	s.renderInTopic(w, r, "month", month.Title(), topicID, view)
}

// writeMonth opens the editor. A month without a note gets one when the text
// is saved, so looking around does not leave empty notes.
func (s *Server) writeMonth(w http.ResponseWriter, r *http.Request) {
	month, noteID, ok := s.loadMonth(w, r)
	if !ok {
		return
	}
	if noteID != 0 {
		redirect(w, r, noteURL(noteID)+"/edit")
		return
	}
	topicID, err := calendar.Topic(r.Context(), s.store)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	note := store.Note{TopicID: topicID, Title: month.Title(), Kind: store.KindMonth}
	s.showNoteForm(w, r, month.Title(), noteForm{Note: note, Month: month.String()})
}

func (s *Server) createMonth(w http.ResponseWriter, r *http.Request) {
	month, _, ok := s.loadMonth(w, r)
	if !ok {
		return
	}
	if err := s.parseNoteForm(w, r); err != nil {
		s.failUpload(w, r, err)
		return
	}
	defer removeUploadedFiles(r)
	id, err := s.saveMonth(r, month)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Notitie opgeslagen.")
	redirect(w, r, noteURL(id))
}

// saveMonth makes the note of a month with the text from the form. When it
// got a text in the meantime, the new one is added below it.
func (s *Server) saveMonth(r *http.Request, month calendar.Month) (int64, error) {
	in := noteInput(r)
	id, err := s.store.EnsureMonth(r.Context(), in.TopicID, month.String(), month.Title())
	if err != nil {
		return 0, err
	}
	note, err := s.store.Note(r.Context(), id)
	if err != nil {
		return 0, err
	}
	in.Content = strings.TrimSpace(note.Content + "\n\n" + in.Content)
	in.Tags, in.TopicID = markdown.Tags(in.Content), note.TopicID
	return id, s.saveNote(r, note, in)
}

// syncCalendar fetches the changes from the server now.
func (s *Server) syncCalendar(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Calendar == nil {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	// The page shows a problem itself, so there is no message for it here.
	if err := s.cfg.Calendar.Sync(r.Context()); err != nil {
		slog.Error("sync the calendar", "error", err)
	} else {
		s.setFlash(w, "De kalender is bijgewerkt.")
	}
	redirect(w, r, topicURL(s.cfg.Calendar.Status().TopicID))
}

// writeOutMonths puts the appointments at the top of the notes of months, so
// an export has them too.
func (s *Server) writeOutMonths(ctx context.Context, notes []store.Note) error {
	for i, note := range notes {
		if note.Kind != store.KindMonth {
			continue
		}
		view, err := s.monthViewOf(ctx, note.ID)
		if errors.Is(err, store.ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		notes[i].Content = strings.TrimSpace(view.markdown() + "\n" + note.Content)
	}
	return nil
}

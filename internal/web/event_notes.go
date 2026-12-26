package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

// eventNotes are all notes that belong to an appointment, the oldest first.
type eventNotes []store.EventNote

// of returns the note of an entry, or 0. Of a series, every time has a note
// of its own.
func (notes eventNotes) of(e calendar.Entry) int64 {
	for _, n := range notes {
		if n.UID == e.UID && (!e.Repeats || n.Day == e.PlannedDay()) {
			return n.NoteID
		}
	}
	return 0
}

// before returns the note of the last time before an entry, or nil: of the
// same series, or of an appointment with the same name.
func (notes eventNotes) before(e calendar.Entry) *store.EventNote {
	var last *store.EventNote
	for i, n := range notes {
		same := n.UID == e.UID || strings.EqualFold(n.Title, eventName(e))
		if same && n.Start.Before(e.Start) && n.NoteID != notes.of(e) && (last == nil || n.Start.After(last.Start)) {
			last = &notes[i]
		}
	}
	return last
}

// eventName is the name of an appointment on one line.
func eventName(e calendar.Entry) string {
	return cmp.Or(strings.Join(strings.Fields(e.Title), " "), "Afspraak zonder naam")
}

// addNote adds the link to the note of an appointment, or the one to write
// it.
func (row *monthRow) addNote(e calendar.Entry, notes eventNotes) {
	if id := notes.of(e); id != 0 {
		row.Note = noteURL(id)
	} else if e.UID != "" {
		row.WriteNote = "/notes/new?" + eventQuery(e)
	}
}

func eventQuery(e calendar.Entry) string {
	return url.Values{"uid": {e.UID}, "planned": {e.PlannedDay()}}.Encode()
}

// eventCard is the appointment as its note shows it.
type eventCard struct {
	Title, When, Place, Color string
	URL                       string      // its day in the calendar
	Gone                      bool        // it is no longer in the calendar: only Title and When
	Previous                  *store.Note // of the time before this one

	entry calendar.Entry
}

func (s *Server) newEventCard(ctx context.Context, e calendar.Entry, notes eventNotes) (*eventCard, error) {
	calendars, err := s.store.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	month := calendar.MonthOf(e.Start)
	row := newMonthRow(e, startOfDay(e.Start), calendarNames(calendars))
	card := &eventCard{Title: eventName(e), When: entryMoment(e), Place: row.Place, Color: row.Color,
		URL: monthURL(month) + "#" + dayID(e.Start), entry: e}
	if previous := notes.before(e); previous != nil {
		note, err := s.store.Note(ctx, previous.NoteID)
		if err != nil {
			return nil, err
		}
		card.Previous = &note
	}
	return card, nil
}

// entryMoment says when an entry is, such as "ma 28 december 2026,
// 10:00–10:30".
func entryMoment(e calendar.Entry) string {
	first, last := startOfDay(e.Start), lastDayOf(e)
	switch {
	case last.After(first):
		return eventDay(first) + " – " + eventDay(last)
	case e.AllDay:
		return eventDay(first)
	}
	return eventDay(first) + ", " + clockTimes(e)
}

// eventDay is a day such as "ma 28 december 2026".
func eventDay(day time.Time) string {
	return fmt.Sprintf("%s %s %d", dayName(day), longMonths[day.Month()-1], day.Year())
}

// eventCardOf returns the appointment of a note, or nil when it has none.
func (s *Server) eventCardOf(ctx context.Context, noteID int64) (*eventCard, error) {
	if s.cfg.Calendar == nil {
		return nil, nil
	}
	notes, err := s.store.EventNotes(ctx)
	i := slices.IndexFunc(notes, func(n store.EventNote) bool { return n.NoteID == noteID })
	if err != nil || i < 0 {
		return nil, err
	}
	n := notes[i]
	entry, err := calendar.Planned(ctx, s.store, n.UID, n.Day)
	if errors.Is(err, store.ErrNotFound) {
		return &eventCard{Title: n.Title, When: eventDay(n.Start), Gone: true}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.newEventCard(ctx, entry, notes)
}

// newEventNote opens the editor for the note of an appointment, or shows
// the note when there is one by now.
func (s *Server) newEventNote(w http.ResponseWriter, r *http.Request) {
	entry, err := s.entryIn(r)
	notes, notesErr := s.store.EventNotes(r.Context())
	if err = errors.Join(err, notesErr); err != nil {
		s.fail(w, r, err)
		return
	}
	if id := eventNotes(notes).of(entry); id != 0 {
		redirect(w, r, noteURL(id))
		return
	}
	card, err := s.newEventCard(r.Context(), entry, notes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.showNoteForm(w, r, "Nieuwe notitie", noteForm{Note: card.newNote(), Event: card})
}

// newNote is what the editor starts with: the name and day as the title, and
// the topic of the time before.
func (c *eventCard) newNote() store.Note {
	start := c.entry.Start
	note := store.Note{Title: fmt.Sprintf("%s, %d %s %d", c.Title, start.Day(), longMonths[start.Month()-1], start.Year())}
	if c.Previous != nil {
		note.TopicID = c.Previous.TopicID
	}
	return note
}

// entryIn finds the appointment that the URL is about.
func (s *Server) entryIn(r *http.Request) (calendar.Entry, error) {
	if s.cfg.Calendar == nil {
		return calendar.Entry{}, store.ErrNotFound
	}
	return calendar.Planned(r.Context(), s.store, r.FormValue("uid"), r.FormValue("planned"))
}

// linkToEvent ties a new note to the appointment in the URL, if there is one.
// When that was deleted in the meantime, the note is an ordinary one: what
// was written is not lost.
func (s *Server) linkToEvent(r *http.Request, noteID int64) error {
	if r.FormValue("uid") == "" {
		return nil
	}
	entry, err := s.entryIn(r)
	if errors.Is(err, store.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.store.SaveEventNote(r.Context(), store.EventNote{NoteID: noteID, UID: entry.UID, Day: entry.PlannedDay(),
		Title: eventName(entry), Start: entry.Start})
}

package store

import (
	"context"
	"fmt"
	"time"
)

// EventNote says which appointment a note belongs to.
type EventNote struct {
	NoteID int64
	UID    string    // of the appointment
	Day    string    // of a series: the day this time was planned on, such as "2026-12-28"
	Title  string    // the name of the appointment when the note was made
	Start  time.Time // when it started then
}

// SaveEventNote makes a note the one of an appointment.
func (s *Store) SaveEventNote(ctx context.Context, n EventNote) error {
	const insert = `INSERT INTO event_notes (note_id, uid, day, title, start_at) VALUES (?, ?, ?, ?, ?)`
	if _, err := s.db.ExecContext(ctx, insert, n.NoteID, n.UID, n.Day, n.Title, n.Start.Unix()); err != nil {
		return fmt.Errorf("link note %d to an appointment: %w", n.NoteID, err)
	}
	return nil
}

// EventNotes returns all notes that belong to an appointment, the oldest
// note first.
func (s *Store) EventNotes(ctx context.Context) ([]EventNote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT note_id, uid, day, title, start_at FROM event_notes ORDER BY note_id`)
	if err != nil {
		return nil, fmt.Errorf("list the notes of appointments: %w", err)
	}
	defer rows.Close()
	var notes []EventNote
	for rows.Next() {
		var n EventNote
		var start int64
		if err := rows.Scan(&n.NoteID, &n.UID, &n.Day, &n.Title, &start); err != nil {
			return nil, fmt.Errorf("scan the note of an appointment: %w", err)
		}
		n.Start = unix(start)
		notes = append(notes, n)
	}
	return notes, rows.Err()
}

// EventsMentioning returns the appointments with a text such as their UID,
// also where the server broke it off over two lines.
func (s *Store) EventsMentioning(ctx context.Context, text string) ([]CalendarEvent, error) {
	return s.events(ctx, eventQuery+`WHERE instr(replace(replace(e.ics, char(13), ''), char(10) || ' ', ''), ?) > 0 ORDER BY e.id`, text)
}

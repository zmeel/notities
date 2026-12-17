package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// dailyOrder shuffles rows by id in an order that changes once per day: the
// day number is added to the id before it is spread by a large multiplier.
// It expects the day as its only parameter.
const dailyOrder = ` ORDER BY ((id + ?) * 2654435761) % 4294967291, id`

// featuredMinLength is how long a note must be to be featured when no note
// is pinned, so that the home page does not feature a one-liner.
const featuredMinLength = 200

// FeaturedNote picks the note of the day for the home page: one of the
// pinned notes, or one of the longer notes when nothing is pinned. It
// returns ErrNotFound when there is no such note.
func (s *Store) FeaturedNote(ctx context.Context, day int64) (Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND (pinned = 1
		OR (length(content) >= ? AND NOT EXISTS
			(SELECT 1 FROM notes AS p WHERE p.pinned = 1 AND p.archived = 0)))` +
		dailyOrder + ` LIMIT 1`
	note, err := scanNote(s.db.QueryRowContext(ctx, query, featuredMinLength, day))
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return Note{}, fmt.Errorf("load featured note: %w", err)
	}
	return note, nil
}

// ForgottenNotes returns active notes that were last changed before the
// given moment, a different selection each day.
func (s *Store) ForgottenNotes(ctx context.Context, before time.Time, day int64, limit int) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND updated_at < ?` +
		dailyOrder + ` LIMIT ?`
	return queryNotes(ctx, s.db, query, before.Unix(), day, limit)
}

// ImageOfTheDay returns an image attached to an active note, a different
// one each day, or ErrNotFound when there are no images.
func (s *Store) ImageOfTheDay(ctx context.Context, day int64) (Attachment, error) {
	query := `SELECT ` + attachmentColumns + ` FROM attachments
		WHERE mime_type LIKE 'image/%'
		AND note_id IN (SELECT id FROM notes WHERE archived = 0)` + dailyOrder + ` LIMIT 1`
	a, err := scanAttachment(s.db.QueryRowContext(ctx, query, day))
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("load image of the day: %w", err)
	}
	return a, nil
}

// FirstImage returns the oldest image attached to a note, or ErrNotFound.
func (s *Store) FirstImage(ctx context.Context, noteID int64) (Attachment, error) {
	query := `SELECT ` + attachmentColumns + ` FROM attachments
		WHERE note_id = ? AND mime_type LIKE 'image/%' ORDER BY created_at, id LIMIT 1`
	a, err := scanAttachment(s.db.QueryRowContext(ctx, query, noteID))
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("load first image of note %d: %w", noteID, err)
	}
	return a, nil
}

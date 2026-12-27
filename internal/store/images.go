package store

import (
	"context"
	"fmt"
)

// activeImages selects the attachments that are images of notes that are
// not archived.
const activeImages = ` FROM attachments WHERE mime_type LIKE 'image/%'
	AND note_id IN (SELECT id FROM notes WHERE archived = 0)`

// ImagesOfTheDay returns up to limit images of active notes, a different
// selection each day.
func (s *Store) ImagesOfTheDay(ctx context.Context, day int64, limit int) ([]Attachment, error) {
	query := `SELECT ` + attachmentColumns + activeImages + dailyOrder + ` LIMIT ?`
	return queryAttachments(ctx, s.db, query, day, limit)
}

// Images returns the newest images of active notes, at most limit.
func (s *Store) Images(ctx context.Context, limit int) ([]Attachment, error) {
	query := `SELECT ` + attachmentColumns + activeImages + ` ORDER BY created_at DESC, id DESC LIMIT ?`
	return queryAttachments(ctx, s.db, query, limit)
}

// CountImages returns how many images active notes have.
func (s *Store) CountImages(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+activeImages).Scan(&count); err != nil {
		return 0, fmt.Errorf("count images: %w", err)
	}
	return count, nil
}

// NotesByID returns the notes with these ids, keyed by id. Ids of notes
// that do not exist are left out.
func (s *Store) NotesByID(ctx context.Context, ids []int64) (map[int64]Note, error) {
	notes := make(map[int64]Note, len(ids))
	if len(ids) == 0 {
		return notes, nil
	}
	query := `SELECT ` + noteColumns + ` FROM notes WHERE id IN (` + placeholders(len(ids)) + `)`
	list, err := queryNotes(ctx, s.db, query, int64sToAny(ids)...)
	for _, note := range list {
		notes[note.ID] = note
	}
	return notes, err
}

// NotesWithPhotos returns the active notes that link to a photo in the
// library, newest change first. The address is written out and not a
// parameter, because only then SQLite uses the index notes_with_photos.
func (s *Store) NotesWithPhotos(ctx context.Context) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND instr(content, '](/photos/') > 0
		ORDER BY updated_at DESC, id DESC`
	return queryNotes(ctx, s.db, query)
}

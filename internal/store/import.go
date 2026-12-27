package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Importer adds notes from another app inside one transaction, so an import
// either succeeds completely or changes nothing.
type Importer struct {
	tx *sql.Tx
}

// Import runs fn with an Importer and commits only when fn succeeds.
func (s *Store) Import(ctx context.Context, fn func(im *Importer) error) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		return fn(&Importer{tx: tx})
	})
}

// EnsureTopicPath returns the topic at a path of names, creating missing topics.
func (im *Importer) EnsureTopicPath(ctx context.Context, names []string) (int64, error) {
	return ensureTopicPath(ctx, im.tx, names)
}

// CheckTopic returns ErrNotFound when topicID is not 0 and does not exist.
func (im *Importer) CheckTopic(ctx context.Context, topicID int64) error {
	return checkTopicExists(ctx, im.tx, topicID)
}

// AddNote stores an imported note. It returns false, without changing
// anything, when a note with the same Source and SourceID already exists.
func (im *Importer) AddNote(ctx context.Context, note Note) (bool, error) {
	var count int
	const query = `SELECT COUNT(*) FROM notes WHERE source = ? AND source_id = ? AND source <> ''`
	if err := im.tx.QueryRowContext(ctx, query, note.Source, note.SourceID).Scan(&count); err != nil {
		return false, fmt.Errorf("look up imported note: %w", err)
	}
	if count > 0 {
		return false, nil
	}
	if _, err := insertNote(ctx, im.tx, note); err != nil {
		return false, err
	}
	return true, nil
}

// AddAttachment stores an imported attachment with the imported note whose
// SourceID is noteSourceID. It returns false, without changing anything,
// when the attachment was imported before or the note is not there.
func (im *Importer) AddAttachment(ctx context.Context, a Attachment, noteSourceID string) (bool, error) {
	if known, err := im.HasAttachment(ctx, a.Source, a.SourceID); err != nil || known {
		return false, err
	}
	const note = `SELECT id FROM notes WHERE source = ? AND source_id = ? AND source <> ''`
	err := im.tx.QueryRowContext(ctx, note, a.Source, noteSourceID).Scan(&a.NoteID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("find note for attachment: %w", err)
	}
	_, err = insertAttachment(ctx, im.tx, a)
	return err == nil, err
}

// HasAttachment reports whether an attachment was imported before.
func (im *Importer) HasAttachment(ctx context.Context, source, sourceID string) (bool, error) {
	var count int
	const known = `SELECT COUNT(*) FROM attachments WHERE source = ? AND source_id = ? AND source <> ''`
	if err := im.tx.QueryRowContext(ctx, known, source, sourceID).Scan(&count); err != nil {
		return false, fmt.Errorf("look up imported attachment: %w", err)
	}
	return count > 0, nil
}

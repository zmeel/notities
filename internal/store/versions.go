package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/zmeel/notities/internal/markdown"
)

// versionGap is how long a note must rest before its text is kept as a
// version when it changes. Saving often during one writing session then
// gives one version, not dozens.
const versionGap = 10 * time.Minute

// Version is an earlier text of a note.
type Version struct {
	ID      int64
	NoteID  int64
	Title   string
	Content string
	SavedAt time.Time // when this text was written
}

// keepVersion stores the current text of a note as a version before it is
// replaced by in, unless nothing changes or it was written within
// versionGap (and always is false).
func keepVersion(ctx context.Context, q querier, id int64, in NoteInput, always bool) error {
	current, err := currentText(ctx, q, id)
	if err != nil {
		return err
	}
	unchanged := current.Title == in.Title && current.Content == in.Content
	recent := time.Since(current.SavedAt) < versionGap
	if unchanged || (recent && !always) {
		return nil
	}
	const insert = `INSERT INTO note_versions (note_id, title, content, saved_at) VALUES (?, ?, ?, ?)`
	_, err = q.ExecContext(ctx, insert, id, current.Title, current.Content, current.SavedAt.Unix())
	if err != nil {
		return fmt.Errorf("keep version of note %d: %w", id, err)
	}
	return nil
}

func currentText(ctx context.Context, q querier, id int64) (Version, error) {
	const query = `SELECT 0, id, title, content, updated_at FROM notes WHERE id = ?`
	v, err := scanVersion(q.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, fmt.Errorf("load note %d: %w", id, err)
	}
	return v, nil
}

// Versions returns the earlier texts of a note, newest first.
func (s *Store) Versions(ctx context.Context, noteID int64) ([]Version, error) {
	const query = `SELECT id, note_id, title, content, saved_at FROM note_versions
		WHERE note_id = ? ORDER BY saved_at DESC, id DESC`
	rows, err := s.db.QueryContext(ctx, query, noteID)
	if err != nil {
		return nil, fmt.Errorf("list versions of note %d: %w", noteID, err)
	}
	defer rows.Close()
	var versions []Version
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("scan version: %w", err)
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

func scanVersion(row rowScanner) (Version, error) {
	var v Version
	var saved int64
	err := row.Scan(&v.ID, &v.NoteID, &v.Title, &v.Content, &saved)
	v.SavedAt = unix(saved)
	return v, err
}

// Version returns one earlier text of a note, or ErrNotFound.
func (s *Store) Version(ctx context.Context, noteID, id int64) (Version, error) {
	const query = `SELECT id, note_id, title, content, saved_at FROM note_versions
		WHERE id = ? AND note_id = ?`
	v, err := scanVersion(s.db.QueryRowContext(ctx, query, id, noteID))
	if errors.Is(err, sql.ErrNoRows) {
		return Version{}, ErrNotFound
	}
	if err != nil {
		return Version{}, fmt.Errorf("load version %d: %w", id, err)
	}
	return v, nil
}

// RestoreVersion makes an earlier text the current one. The text it
// replaces is always kept as a version, so restoring can be undone.
func (s *Store) RestoreVersion(ctx context.Context, noteID, versionID int64) error {
	v, err := s.Version(ctx, noteID, versionID)
	if err != nil {
		return err
	}
	in := NoteInput{Title: v.Title, Content: v.Content, Tags: markdown.Tags(v.Content)}
	return s.updateNote(ctx, noteID, in, true)
}

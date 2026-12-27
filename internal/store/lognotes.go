package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/zmeel/notities/internal/markdown"
)

// logSource marks the notes that /api/log made. Other apps may only add
// lines to those, never to the user's own notes.
const logSource = "api"

// LogNoteByTitle returns the id of the log note with this title, ignoring
// case, or ErrNotFound.
func (s *Store) LogNoteByTitle(ctx context.Context, title string) (int64, error) {
	var id int64
	const query = `SELECT id FROM notes WHERE source = ? AND source_id = ? AND source <> ''`
	err := s.db.QueryRowContext(ctx, query, logSource, markdown.TitleKey(title)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("look up log note %q: %w", title, err)
	}
	return id, nil
}

// CreateLogNote makes an empty log note with this title.
func (s *Store) CreateLogNote(ctx context.Context, title string) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		note := Note{Title: title, Source: logSource, SourceID: markdown.TitleKey(title)}
		id, err = insertNote(ctx, tx, note)
		return err
	})
	return id, err
}

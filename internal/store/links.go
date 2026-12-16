package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/markdown"
)

// saveLinks stores what wiki links need of a note: the key of its own
// title, and the titles it links to.
func saveLinks(ctx context.Context, q querier, id int64, title, content string) error {
	key := markdown.TitleKey(markdown.FullTitle(title, content))
	if _, err := q.ExecContext(ctx, `UPDATE notes SET title_key = ? WHERE id = ?`, key, id); err != nil {
		return fmt.Errorf("save title key of note %d: %w", id, err)
	}
	return replaceLinks(ctx, q, id, markdown.LinkTargets(content))
}

func replaceLinks(ctx context.Context, q querier, id int64, targets []string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM note_links WHERE note_id = ?`, id); err != nil {
		return fmt.Errorf("clear links of note %d: %w", id, err)
	}
	const insert = `INSERT OR IGNORE INTO note_links (note_id, target_key) VALUES (?, ?)`
	for _, target := range targets {
		if _, err := q.ExecContext(ctx, insert, id, target); err != nil {
			return fmt.Errorf("save link of note %d: %w", id, err)
		}
	}
	return nil
}

// backfillLinks fills in the link data of notes stored before wiki links
// existed. It only looks at notes that have no title key yet.
func (s *Store) backfillLinks(ctx context.Context) error {
	notes, err := queryNotes(ctx, s.db, `SELECT `+noteColumns+` FROM notes
		WHERE title_key = '' AND (title <> '' OR content <> '')`)
	if err != nil || len(notes) == 0 {
		return err
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, note := range notes {
			if err := saveLinks(ctx, tx, note.ID, note.Title, note.Content); err != nil {
				return err
			}
		}
		return nil
	})
}

// NoteIDsByTitle finds the notes that wiki link titles refer to, by title
// key. A key ending in markdown.Ellipsis matches titles that start with the
// rest. When several notes share a title, the active, most recent one wins.
func (s *Store) NoteIDsByTitle(ctx context.Context, keys []string) (map[string]int64, error) {
	ids := make(map[string]int64, len(keys))
	for _, key := range keys {
		id, err := s.noteIDByTitle(ctx, key)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("look up note %q: %w", key, err)
		}
		ids[key] = id
	}
	return ids, nil
}

func (s *Store) noteIDByTitle(ctx context.Context, key string) (int64, error) {
	const order = ` ORDER BY archived, updated_at DESC LIMIT 1`
	var id int64
	prefix, shortened := strings.CutSuffix(key, markdown.Ellipsis)
	if !shortened || prefix == "" {
		err := s.db.QueryRowContext(ctx, `SELECT id FROM notes WHERE title_key = ?`+order, key).Scan(&id)
		return id, err
	}
	query := `SELECT id FROM notes WHERE substr(title_key, 1, ?) = ?` + order
	err := s.db.QueryRowContext(ctx, query, utf8.RuneCountInString(prefix), prefix).Scan(&id)
	return id, err
}

// Backlinks returns the active notes that link to a note, newest first.
// Links to a shortened title ("Lange titel…") count too.
func (s *Store) Backlinks(ctx context.Context, id int64) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND id <> ? AND id IN (
		SELECT l.note_id FROM note_links l, (SELECT title_key AS k FROM notes WHERE id = ?) me
		WHERE me.k <> '' AND (l.target_key = me.k OR (l.target_key LIKE '%' || ? AND
			substr(me.k, 1, length(l.target_key) - 1) = substr(l.target_key, 1, length(l.target_key) - 1))))
		ORDER BY updated_at DESC, id DESC`
	return queryNotes(ctx, s.db, query, id, id, markdown.Ellipsis)
}

// NotesWithTitle returns up to limit active notes whose title contains the
// text, titles that start with it first. It feeds the suggestions while
// typing a wiki link.
func (s *Store) NotesWithTitle(ctx context.Context, text string, limit int) ([]Note, error) {
	key := markdown.TitleKey(text)
	query := `SELECT ` + noteColumns + ` FROM notes
		WHERE archived = 0 AND title_key <> '' AND instr(title_key, ?) > 0
		ORDER BY instr(title_key, ?) = 1 DESC, updated_at DESC LIMIT ?`
	return queryNotes(ctx, s.db, query, key, key, limit)
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/zmeel/notities/internal/markdown"
)

// NoteIDByTitle returns the id of the note with this title, ignoring case,
// or ErrNotFound. When several notes share the title, the active, most
// recently changed one wins.
func (s *Store) NoteIDByTitle(ctx context.Context, title string) (int64, error) {
	id, err := s.noteIDByTitle(ctx, markdown.TitleKey(title))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("look up note %q: %w", title, err)
	}
	return id, nil
}

// PrependLine adds a line at the top of a note, so the newest line of a
// log is the first one you read. Unlike UpdateNote it keeps no version and
// leaves the time of the last change alone: it is meant for logs that other
// apps write, which should not fill the history or push the note to the top
// of "Recent gewijzigd" with every line.
func (s *Store) PrependLine(ctx context.Context, id int64, line string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var title, content string
		err := tx.QueryRowContext(ctx, `SELECT title, content FROM notes WHERE id = ?`, id).Scan(&title, &content)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("load note %d: %w", id, err)
		}
		content = withLineOnTop(content, line)
		if _, err := tx.ExecContext(ctx, `UPDATE notes SET content = ? WHERE id = ?`, content, id); err != nil {
			return fmt.Errorf("prepend to note %d: %w", id, err)
		}
		return saveLinks(ctx, tx, id, title, content)
	})
}

// withLineOnTop returns the text with one more line at the top.
func withLineOnTop(content, line string) string {
	content = strings.Trim(content, "\n")
	if content == "" {
		return line + "\n"
	}
	return line + "\n" + content + "\n"
}

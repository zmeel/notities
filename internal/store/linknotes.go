package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/markdown"
)

// KindLinks marks a link note: its lines are links, shown as cards.
const KindLinks = "links"

// LinkNotes returns the active link notes, by title.
func (s *Store) LinkNotes(ctx context.Context) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes
		WHERE archived = 0 AND kind = '` + KindLinks + `' ORDER BY title_key, id`
	return queryNotes(ctx, s.db, query)
}

// LinkNoteByTitle returns the id of the link note with this title, ignoring
// case, or ErrNotFound.
func (s *Store) LinkNoteByTitle(ctx context.Context, title string) (int64, error) {
	var id int64
	query := `SELECT id FROM notes WHERE kind = '` + KindLinks + `' AND title_key = ?
		ORDER BY archived, id LIMIT 1`
	err := s.db.QueryRowContext(ctx, query, markdown.TitleKey(title)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("look up link note %q: %w", title, err)
	}
	return id, nil
}

// CreateLinkNote adds an empty link note to a topic and returns its id.
func (s *Store) CreateLinkNote(ctx context.Context, topicID int64, title string) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := checkTopicExists(ctx, tx, topicID); err != nil {
			return err
		}
		var err error
		id, err = insertNote(ctx, tx, Note{TopicID: topicID, Title: title, Kind: KindLinks})
		return err
	})
	return id, err
}

// EditContents changes the text of one or more notes in one transaction:
// edit gets their texts in the order of ids and returns the new ones. Like
// PrependLine it keeps no version and leaves the time of the last change
// alone, because ticking or moving a link is not writing.
func (s *Store) EditContents(ctx context.Context, ids []int64, edit func([]string) ([]string, error)) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		titles, contents, err := loadContents(ctx, tx, ids)
		if err != nil {
			return err
		}
		if contents, err = edit(contents); err != nil {
			return err
		}
		for i, id := range ids {
			if err := saveContent(ctx, tx, id, titles[i], contents[i]); err != nil {
				return err
			}
		}
		return nil
	})
}

func loadContents(ctx context.Context, tx *sql.Tx, ids []int64) (titles, contents []string, err error) {
	titles, contents = make([]string, len(ids)), make([]string, len(ids))
	for i, id := range ids {
		row := tx.QueryRowContext(ctx, `SELECT title, content FROM notes WHERE id = ?`, id)
		err = row.Scan(&titles[i], &contents[i])
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil, ErrNotFound
		}
		if err != nil {
			return nil, nil, fmt.Errorf("load note %d: %w", id, err)
		}
	}
	return titles, contents, nil
}

func saveContent(ctx context.Context, tx *sql.Tx, id int64, title, content string) error {
	if _, err := tx.ExecContext(ctx, `UPDATE notes SET content = ? WHERE id = ?`, content, id); err != nil {
		return fmt.Errorf("change note %d: %w", id, err)
	}
	if err := saveLinks(ctx, tx, id, title, content); err != nil {
		return err
	}
	return saveLinkTags(ctx, tx, id, content)
}

// saveLinkTags gives a link note the tags of its links. Other notes keep
// the tags they have.
func saveLinkTags(ctx context.Context, tx *sql.Tx, id int64, content string) error {
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT kind FROM notes WHERE id = ?`, id).Scan(&kind); err != nil {
		return fmt.Errorf("look up kind of note %d: %w", id, err)
	}
	if kind != KindLinks {
		return nil
	}
	return replaceTags(ctx, tx, id, linknote.Tags(content))
}

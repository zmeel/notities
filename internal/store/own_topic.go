package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// written selects the notes the user wrote something in: no contacts, of
// which hundreds can arrive at once, and no empty months of the calendar.
const written = `kind <> '` + KindContact + `' AND NOT (kind = '` + KindMonth + `' AND trim(content) = '')`

// OwnTopic returns the topic in which Notities puts notes of a kind, such as
// contacts, and makes it when it is not there. Its id is in a setting, so the
// user can rename or move the topic. When it was deleted, its notes ended up
// without a topic; they come back to the new one.
func (s *Store) OwnTopic(ctx context.Context, name, setting, kind string) (int64, error) {
	settings, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	if id, err := strconv.ParseInt(settings[setting], 10, 64); err == nil {
		if _, err := s.Topic(ctx, id); !errors.Is(err, ErrNotFound) {
			return id, err
		}
	}
	id, err := s.EnsureTopicPath(ctx, []string{name})
	if err != nil {
		return 0, err
	}
	const update = `UPDATE notes SET topic_id = ? WHERE topic_id IS NULL AND kind = ?`
	if _, err := s.db.ExecContext(ctx, update, id, kind); err != nil {
		return 0, fmt.Errorf("move notes to topic %d: %w", id, err)
	}
	return id, s.SaveSettings(ctx, map[string]string{setting: strconv.FormatInt(id, 10)})
}

// keepTitle replaces the title in the input by the one the note has, for
// contacts and months: their title is not the user's to change here.
func keepTitle(ctx context.Context, q querier, id int64, in *NoteInput) error {
	const query = `SELECT title FROM notes WHERE id = ? AND kind IN ('` + KindContact + `', '` + KindMonth + `')`
	err := q.QueryRowContext(ctx, query, id).Scan(&in.Title)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("load the title of note %d: %w", id, err)
	}
	return nil
}

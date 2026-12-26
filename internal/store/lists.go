package store

import (
	"context"
	"fmt"
	"strings"
)

// NoteFilter selects which notes Notes returns.
type NoteFilter struct {
	TopicID  int64  // only notes directly in this topic
	Unsorted bool   // only notes without a topic
	Tag      string // only notes with this tag
	Pinned   bool   // only pinned notes
	Archived bool   // archived notes instead of active ones
	Limit    int    // 0 means no limit
}

// Notes lists notes matching the filter: pinned notes first, then the most
// recently changed.
func (s *Store) Notes(ctx context.Context, filter NoteFilter) ([]Note, error) {
	where, args := filter.conditions()
	query := `SELECT ` + noteColumns + ` FROM notes WHERE ` + where +
		` ORDER BY pinned DESC, updated_at DESC, id DESC`
	if filter.Limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, filter.Limit)
	}
	return queryNotes(ctx, s.db, query, args...)
}

// conditions turns the filter into a WHERE clause with its arguments.
func (f NoteFilter) conditions() (string, []any) {
	clauses := []string{"archived = ?"}
	args := []any{f.Archived}
	if f.TopicID != 0 {
		clauses = append(clauses, "topic_id = ?")
		args = append(args, f.TopicID)
	}
	if f.Unsorted {
		clauses = append(clauses, "topic_id IS NULL")
	}
	if f.Pinned {
		clauses = append(clauses, "pinned = 1")
	}
	if f.Tag != "" {
		clauses = append(clauses, "id IN (SELECT note_id FROM note_tags WHERE tag = ?)")
		args = append(args, f.Tag)
	}
	return strings.Join(clauses, " AND "), args
}

func queryNotes(ctx context.Context, q querier, query string, args ...any) ([]Note, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list notes: %w", err)
	}
	defer rows.Close()
	var notes []Note
	for rows.Next() {
		note, err := scanNote(rows)
		if err != nil {
			return nil, fmt.Errorf("scan note: %w", err)
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

// RecentNotes returns the most recently changed active notes. Contacts are
// left out: hundreds can arrive at once.
func (s *Store) RecentNotes(ctx context.Context, limit int) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND kind <> '` + KindContact + `'
		ORDER BY updated_at DESC, id DESC LIMIT ?`
	return queryNotes(ctx, s.db, query, limit)
}

// CountUnsorted returns how many active notes have no topic.
func (s *Store) CountUnsorted(ctx context.Context) (int, error) {
	var count int
	const query = `SELECT COUNT(*) FROM notes WHERE topic_id IS NULL AND archived = 0`
	if err := s.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count unsorted notes: %w", err)
	}
	return count, nil
}

// CountArchived returns how many notes are archived.
func (s *Store) CountArchived(ctx context.Context) (int, error) {
	var count int
	const query = `SELECT COUNT(*) FROM notes WHERE archived = 1`
	if err := s.db.QueryRowContext(ctx, query).Scan(&count); err != nil {
		return 0, fmt.Errorf("count archived notes: %w", err)
	}
	return count, nil
}

// TagCount is a tag with the number of notes that carry it.
type TagCount struct {
	Tag   string
	Count int
}

// UnsortedTags lists the tags of active unsorted notes, most used first.
func (s *Store) UnsortedTags(ctx context.Context) ([]TagCount, error) {
	const query = `SELECT tag, COUNT(*) FROM note_tags
		JOIN notes ON notes.id = note_tags.note_id
		WHERE notes.topic_id IS NULL AND notes.archived = 0
		GROUP BY tag ORDER BY COUNT(*) DESC, tag`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list unsorted tags: %w", err)
	}
	defer rows.Close()
	var tags []TagCount
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, fmt.Errorf("scan tag: %w", err)
		}
		tags = append(tags, tc)
	}
	return tags, rows.Err()
}

// NotesWithOpenTasks returns the active notes that may contain an unticked
// task ("[ ]"), most recently changed first. The caller reads the tasks.
// Link notes are left out: there a box means "not read yet".
func (s *Store) NotesWithOpenTasks(ctx context.Context) ([]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes
		WHERE archived = 0 AND kind <> '` + KindLinks + `' AND instr(content, '[ ]') > 0
		ORDER BY updated_at DESC, id DESC`
	return queryNotes(ctx, s.db, query)
}

// AllNotes returns every note, archived ones too, oldest first. It is meant
// for exporting.
func (s *Store) AllNotes(ctx context.Context) ([]Note, error) {
	return queryNotes(ctx, s.db, `SELECT `+noteColumns+` FROM notes ORDER BY created_at, id`)
}

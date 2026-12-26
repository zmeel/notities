package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Note is a piece of Markdown text. TopicID 0 means the note is unsorted.
type Note struct {
	ID        int64
	TopicID   int64
	Title     string
	Content   string
	Pinned    bool
	Archived  bool
	Source    string // where an imported note came from, such as "memos"
	SourceID  string // the id of the note in that source
	CreatedAt time.Time
	UpdatedAt time.Time
	Tags      []string
	Columns   int    // 1 to MaxColumns; text in more columns reads like a newspaper
	Look      string // overrides of the look settings, such as "leading=loose"; the web package reads it
	Kind      string // "" for an ordinary note, KindLinks, KindContact or KindMonth
}

// MaxColumns is the most columns a note can be shown in.
const MaxColumns = 3

// NoteInput holds the fields a user can edit.
type NoteInput struct {
	TopicID int64
	Title   string
	Content string
	Tags    []string
}

// noteColumns ends with the note's tags as one space-separated string;
// tags never contain spaces.
const noteColumns = `id, COALESCE(topic_id, 0), title, content, pinned, archived,
	source, source_id, created_at, updated_at, column_count, look, kind,
	COALESCE((SELECT group_concat(tag, ' ') FROM note_tags WHERE note_id = notes.id), '')`

func scanNote(row rowScanner) (Note, error) {
	var n Note
	var created, updated int64
	var tags string
	err := row.Scan(&n.ID, &n.TopicID, &n.Title, &n.Content, &n.Pinned, &n.Archived,
		&n.Source, &n.SourceID, &created, &updated, &n.Columns, &n.Look, &n.Kind, &tags)
	n.CreatedAt, n.UpdatedAt = unix(created), unix(updated)
	n.Tags = strings.Fields(tags)
	return n, err
}

// Note returns one note with its tags, or ErrNotFound.
func (s *Store) Note(ctx context.Context, id int64) (Note, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+noteColumns+` FROM notes WHERE id = ?`, id)
	note, err := scanNote(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Note{}, ErrNotFound
	}
	if err != nil {
		return Note{}, fmt.Errorf("load note %d: %w", id, err)
	}
	return note, nil
}

// CreateNote adds a note and returns its id.
func (s *Store) CreateNote(ctx context.Context, in NoteInput) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := checkTopicExists(ctx, tx, in.TopicID); err != nil {
			return err
		}
		var err error
		note := Note{TopicID: in.TopicID, Title: in.Title, Content: in.Content, Tags: in.Tags}
		id, err = insertNote(ctx, tx, note)
		return err
	})
	return id, err
}

// insertNote stores a complete note. Zero timestamps become the current time.
func insertNote(ctx context.Context, q querier, n Note) (int64, error) {
	created, updated := timestampOrNow(n.CreatedAt), timestampOrNow(n.UpdatedAt)
	const insert = `INSERT INTO notes
		(topic_id, title, content, pinned, archived, source, source_id, created_at, updated_at, kind)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	result, err := q.ExecContext(ctx, insert, nullID(n.TopicID), strings.TrimSpace(n.Title),
		n.Content, n.Pinned, n.Archived, n.Source, n.SourceID, created, updated, n.Kind)
	if err != nil {
		return 0, fmt.Errorf("insert note: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read new note id: %w", err)
	}
	if err := saveLinks(ctx, q, id, n.Title, n.Content); err != nil {
		return 0, err
	}
	return id, replaceTags(ctx, q, id, n.Tags)
}

func timestampOrNow(t time.Time) int64 {
	if t.IsZero() {
		return now()
	}
	return t.Unix()
}

// SecurityTag is the tag of the notes on security: the home page shows them
// together. The notes Notities writes itself (vulnerabilities, Fail2Ban)
// end with it, as a line "#beveiliging".
const SecurityTag = "beveiliging"

// SecurityTagLine ends the notes Notities writes on security. Tags come from
// the text, so the tag stays when such a note is edited by hand.
const SecurityTagLine = "\n#" + SecurityTag + "\n"

// replaceTags sets the tags of a note, dropping duplicates.
func replaceTags(ctx context.Context, q querier, noteID int64, tags []string) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM note_tags WHERE note_id = ?`, noteID); err != nil {
		return fmt.Errorf("clear tags of note %d: %w", noteID, err)
	}
	const insert = `INSERT OR IGNORE INTO note_tags (note_id, tag) VALUES (?, ?)`
	for _, tag := range tags {
		if _, err := q.ExecContext(ctx, insert, noteID, tag); err != nil {
			return fmt.Errorf("add tag to note %d: %w", noteID, err)
		}
	}
	return nil
}

// UpdateNote changes the title, content and tags of a note. The text it
// replaces is kept as a version when it had been resting for a while.
// Moving a note to another topic is done with MoveNotes.
func (s *Store) UpdateNote(ctx context.Context, id int64, in NoteInput) error {
	return s.updateNote(ctx, id, in, false)
}

func (s *Store) updateNote(ctx context.Context, id int64, in NoteInput, alwaysKeepVersion bool) error {
	in.Title = strings.TrimSpace(in.Title)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := keepTitle(ctx, tx, id, &in); err != nil {
			return err
		}
		if err := keepVersion(ctx, tx, id, in, alwaysKeepVersion); err != nil {
			return err
		}
		const update = `UPDATE notes SET title = ?, content = ?, updated_at = ? WHERE id = ?`
		if _, err := tx.ExecContext(ctx, update, in.Title, in.Content, now(), id); err != nil {
			return fmt.Errorf("update note %d: %w", id, err)
		}
		return saveDerived(ctx, tx, id, in)
	})
}

// saveDerived stores what follows from the text of a note: its links and
// its tags.
func saveDerived(ctx context.Context, tx *sql.Tx, id int64, in NoteInput) error {
	if err := saveLinks(ctx, tx, id, in.Title, in.Content); err != nil {
		return err
	}
	if err := replaceTags(ctx, tx, id, in.Tags); err != nil {
		return err
	}
	return saveLinkTags(ctx, tx, id, in.Content)
}

// SetPinned pins a note to the top of its topic, or unpins it.
func (s *Store) SetPinned(ctx context.Context, id int64, pinned bool) error {
	return s.setNoteFlag(ctx, `UPDATE notes SET pinned = ? WHERE id = ?`, id, pinned)
}

// SetArchived hides a note from lists, or brings it back.
func (s *Store) SetArchived(ctx context.Context, id int64, archived bool) error {
	return s.setNoteFlag(ctx, `UPDATE notes SET archived = ? WHERE id = ?`, id, archived)
}

func (s *Store) setNoteFlag(ctx context.Context, update string, id int64, value bool) error {
	result, err := s.db.ExecContext(ctx, update, value, id)
	if err != nil {
		return fmt.Errorf("update note %d: %w", id, err)
	}
	return expectOneRow(result)
}

// SetColumns sets the number of columns a note is shown in.
func (s *Store) SetColumns(ctx context.Context, id int64, columns int) error {
	if columns < 1 || columns > MaxColumns {
		return fmt.Errorf("set columns of note %d: %d is not between 1 and %d", id, columns, MaxColumns)
	}
	result, err := s.db.ExecContext(ctx, `UPDATE notes SET column_count = ? WHERE id = ?`, columns, id)
	if err != nil {
		return fmt.Errorf("set columns of note %d: %w", id, err)
	}
	return expectOneRow(result)
}

// SetLook stores how a note overrides the look settings.
func (s *Store) SetLook(ctx context.Context, id int64, look string) error {
	result, err := s.db.ExecContext(ctx, `UPDATE notes SET look = ? WHERE id = ?`, look, id)
	if err != nil {
		return fmt.Errorf("set look of note %d: %w", id, err)
	}
	return expectOneRow(result)
}

// DeleteNote removes a note for good.
func (s *Store) DeleteNote(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM notes WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete note %d: %w", id, err)
	}
	return expectOneRow(result)
}

// MoveNotes puts notes in a topic (0 for unsorted) and returns how many moved.
func (s *Store) MoveNotes(ctx context.Context, ids []int64, topicID int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	var moved int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		if err := checkTopicExists(ctx, tx, topicID); err != nil {
			return err
		}
		args := append([]any{nullID(topicID)}, int64sToAny(ids)...)
		update := `UPDATE notes SET topic_id = ? WHERE id IN (` + placeholders(len(ids)) + `)`
		result, err := tx.ExecContext(ctx, update, args...)
		if err != nil {
			return fmt.Errorf("move notes: %w", err)
		}
		moved, err = result.RowsAffected()
		return err
	})
	return int(moved), err
}

// RestoreNotes takes notes out of the archive. It returns how many were
// archived; ids of notes that were not, or no longer exist, are skipped.
func (s *Store) RestoreNotes(ctx context.Context, ids []int64) (int, error) {
	return s.setArchivedAll(ctx, ids, false)
}

// ArchiveNotes puts notes in the archive. It returns how many were not there
// yet; ids of notes that were, or no longer exist, are skipped.
func (s *Store) ArchiveNotes(ctx context.Context, ids []int64) (int, error) {
	return s.setArchivedAll(ctx, ids, true)
}

func (s *Store) setArchivedAll(ctx context.Context, ids []int64, archived bool) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := append([]any{archived, archived}, int64sToAny(ids)...)
	update := `UPDATE notes SET archived = ? WHERE archived <> ? AND id IN (` + placeholders(len(ids)) + `)`
	result, err := s.db.ExecContext(ctx, update, args...)
	if err != nil {
		return 0, fmt.Errorf("archive or restore notes: %w", err)
	}
	changed, err := result.RowsAffected()
	return int(changed), err
}

// checkTopicExists accepts 0 (unsorted) or the id of an existing topic.
func checkTopicExists(ctx context.Context, q querier, topicID int64) error {
	if topicID == 0 {
		return nil
	}
	_, err := topicByID(ctx, q, topicID)
	return err
}

func expectOneRow(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count changed rows: %w", err)
	}
	if count == 0 {
		return ErrNotFound
	}
	return nil
}

// placeholders returns "?, ?, ?" for n values.
func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}

func int64sToAny(values []int64) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}

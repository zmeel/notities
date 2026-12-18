package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Attachment is a file that belongs to a note. The file itself is kept by
// package files under its SHA-256.
type Attachment struct {
	ID        int64
	NoteID    int64
	Filename  string
	MimeType  string
	Size      int64
	SHA256    string
	Source    string // where an imported attachment came from, such as "memos"
	SourceID  string
	CreatedAt time.Time
}

const attachmentColumns = `id, note_id, filename, mime_type, size, sha256, source, source_id, created_at`

func scanAttachment(row rowScanner) (Attachment, error) {
	var a Attachment
	var created int64
	err := row.Scan(&a.ID, &a.NoteID, &a.Filename, &a.MimeType, &a.Size, &a.SHA256,
		&a.Source, &a.SourceID, &created)
	a.CreatedAt = unix(created)
	return a, err
}

// AddAttachment records a stored file as an attachment of a note.
func (s *Store) AddAttachment(ctx context.Context, a Attachment) (int64, error) {
	return insertAttachment(ctx, s.db, a)
}

func insertAttachment(ctx context.Context, q querier, a Attachment) (int64, error) {
	const insert = `INSERT INTO attachments
		(note_id, filename, mime_type, size, sha256, source, source_id, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`
	result, err := q.ExecContext(ctx, insert, a.NoteID, a.Filename, a.MimeType, a.Size,
		a.SHA256, a.Source, a.SourceID, timestampOrNow(a.CreatedAt))
	if err != nil {
		return 0, fmt.Errorf("add attachment to note %d: %w", a.NoteID, err)
	}
	return result.LastInsertId()
}

// Attachment returns one attachment, or ErrNotFound.
func (s *Store) Attachment(ctx context.Context, id int64) (Attachment, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+attachmentColumns+` FROM attachments WHERE id = ?`, id)
	a, err := scanAttachment(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, ErrNotFound
	}
	if err != nil {
		return Attachment{}, fmt.Errorf("load attachment %d: %w", id, err)
	}
	return a, nil
}

// Attachments returns the attachments of a note, oldest first.
func (s *Store) Attachments(ctx context.Context, noteID int64) ([]Attachment, error) {
	return queryAttachments(ctx, s.db, `SELECT `+attachmentColumns+
		` FROM attachments WHERE note_id = ? ORDER BY created_at, id`, noteID)
}

// AllAttachments returns every attachment, for the export.
func (s *Store) AllAttachments(ctx context.Context) ([]Attachment, error) {
	return queryAttachments(ctx, s.db, `SELECT `+attachmentColumns+` FROM attachments ORDER BY created_at, id`)
}

func queryAttachments(ctx context.Context, q querier, query string, args ...any) ([]Attachment, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list attachments: %w", err)
	}
	defer rows.Close()
	var list []Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan attachment: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// DeleteAttachment removes an attachment. Its file stays until the daily
// cleanup, because backups may still need it.
func (s *Store) DeleteAttachment(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM attachments WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete attachment %d: %w", id, err)
	}
	return expectOneRow(result)
}

// MoveAttachment gives an attachment to another note. The file stays the
// same, so its address does not change.
func (s *Store) MoveAttachment(ctx context.Context, id, noteID int64) error {
	result, err := s.db.ExecContext(ctx, `UPDATE attachments SET note_id = ? WHERE id = ?`, noteID, id)
	if err != nil {
		return fmt.Errorf("move attachment %d: %w", id, err)
	}
	return expectOneRow(result)
}

// AttachmentHashes returns the hashes of all files that attachments use.
func (s *Store) AttachmentHashes(ctx context.Context) (map[string]bool, error) {
	return attachmentHashes(ctx, s.db)
}

// AttachmentHashesIn reads the attachment hashes of another database file,
// such as a backup, without changing it. A database from before
// attachments existed has none.
func AttachmentHashesIn(ctx context.Context, path string) (map[string]bool, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer db.Close()
	if !hasTable(ctx, db, "attachments") {
		return map[string]bool{}, nil
	}
	return attachmentHashes(ctx, db)
}

// hasTable reports whether the database has the table. An error counts as no.
func hasTable(ctx context.Context, q querier, name string) bool {
	var tables int
	const check = `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`
	err := q.QueryRowContext(ctx, check, name).Scan(&tables)
	return err == nil && tables > 0
}

// attachmentHashes also counts the images of link previews: they live in
// the same folder. A database from before link notes has none.
func attachmentHashes(ctx context.Context, q querier) (map[string]bool, error) {
	query := `SELECT DISTINCT sha256 FROM attachments`
	if hasTable(ctx, q, "link_previews") {
		query += ` UNION SELECT image_sha256 FROM link_previews WHERE image_sha256 <> ''`
	}
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list attachment files: %w", err)
	}
	defer rows.Close()
	hashes := map[string]bool{}
	for rows.Next() {
		var hash string
		if err := rows.Scan(&hash); err != nil {
			return nil, fmt.Errorf("scan attachment file: %w", err)
		}
		hashes[hash] = true
	}
	return hashes, rows.Err()
}

package store

import (
	"context"
	"database/sql"
	"fmt"
)

// FilePage is the text of one page of a file.
type FilePage struct {
	Number int // 0 in a file without pages
	Text   string
}

// notImage leaves out pictures: they have no text, and names such as
// IMG_0123.
const notImage = `attachments.mime_type NOT LIKE 'image/%'`

// UnreadFiles returns the attachments whose text is not stored yet, once for
// every file.
func (s *Store) UnreadFiles(ctx context.Context) ([]Attachment, error) {
	return queryAttachments(ctx, s.db, `SELECT `+attachmentColumns+` FROM attachments
		WHERE `+notImage+` AND sha256 NOT IN (SELECT sha256 FROM file_texts)
			AND id IN (SELECT MIN(id) FROM attachments GROUP BY sha256) ORDER BY id`)
}

// SaveFileText stores the text of a file. Without pages it only remembers
// that the file was read.
func (s *Store) SaveFileText(ctx context.Context, sha256 string, pages []FilePage) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM file_texts WHERE sha256 = ?`, sha256); err != nil {
			return fmt.Errorf("replace the text of a file: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO file_texts (sha256, read_at) VALUES (?, ?)`, sha256, now()); err != nil {
			return fmt.Errorf("save the text of a file: %w", err)
		}
		for _, page := range pages {
			const insert = `INSERT INTO file_pages (sha256, number, text) VALUES (?, ?, ?)`
			if _, err := tx.ExecContext(ctx, insert, sha256, page.Number, page.Text); err != nil {
				return fmt.Errorf("save a page of a file: %w", err)
			}
		}
		return nil
	})
}

// DropOldFileTexts removes the text of files that no note has any more.
func (s *Store) DropOldFileTexts(ctx context.Context) error {
	const drop = `DELETE FROM file_texts WHERE sha256 NOT IN (SELECT sha256 FROM attachments)`
	if _, err := s.db.ExecContext(ctx, drop); err != nil {
		return fmt.Errorf("drop the text of old files: %w", err)
	}
	return nil
}

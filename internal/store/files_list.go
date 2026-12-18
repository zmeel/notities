package store

import (
	"context"
	"fmt"
)

// activeFiles selects the attachments that are not images, of notes that
// are not archived. Images have a page of their own.
const activeFiles = ` FROM attachments WHERE mime_type NOT LIKE 'image/%'
	AND note_id IN (SELECT id FROM notes WHERE archived = 0)`

// Files returns the newest attachments of active notes that are not
// images, at most limit.
func (s *Store) Files(ctx context.Context, limit int) ([]Attachment, error) {
	query := `SELECT ` + attachmentColumns + activeFiles + ` ORDER BY created_at DESC, id DESC LIMIT ?`
	return queryAttachments(ctx, s.db, query, limit)
}

// CountFiles returns how many attachments active notes have that are not
// images.
func (s *Store) CountFiles(ctx context.Context) (int, error) {
	var count int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*)`+activeFiles).Scan(&count); err != nil {
		return 0, fmt.Errorf("count files: %w", err)
	}
	return count, nil
}

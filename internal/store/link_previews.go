package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// LinkPreview is what the page behind a link looks like: its title, a short
// description, the name of the site and an image, stored as a file.
type LinkPreview struct {
	URL         string
	Title       string
	Description string
	Site        string
	ImageSHA256 string // "" when the page has no usable image
	ImageType   string // MIME type of the image
}

// SaveLinkPreview stores the preview of a link, replacing an older one.
func (s *Store) SaveLinkPreview(ctx context.Context, p LinkPreview) error {
	const upsert = `INSERT OR REPLACE INTO link_previews
		(url, title, description, site, image_sha256, image_type, fetched_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`
	_, err := s.db.ExecContext(ctx, upsert, p.URL, p.Title, p.Description, p.Site,
		p.ImageSHA256, p.ImageType, now())
	if err != nil {
		return fmt.Errorf("save preview of %s: %w", p.URL, err)
	}
	return nil
}

// LinkPreviews returns the stored previews of the links, by URL. Links
// without a preview are not in the map.
func (s *Store) LinkPreviews(ctx context.Context, urls []string) (map[string]LinkPreview, error) {
	previews := map[string]LinkPreview{}
	if len(urls) == 0 {
		return previews, nil
	}
	query := `SELECT url, title, description, site, image_sha256, image_type
		FROM link_previews WHERE url IN (` + placeholders(len(urls)) + `)`
	rows, err := s.db.QueryContext(ctx, query, stringsToAny(urls)...)
	if err != nil {
		return nil, fmt.Errorf("load link previews: %w", err)
	}
	defer rows.Close()
	return scanLinkPreviews(rows, previews)
}

func scanLinkPreviews(rows *sql.Rows, previews map[string]LinkPreview) (map[string]LinkPreview, error) {
	for rows.Next() {
		var p LinkPreview
		if err := rows.Scan(&p.URL, &p.Title, &p.Description, &p.Site, &p.ImageSHA256, &p.ImageType); err != nil {
			return nil, fmt.Errorf("scan link preview: %w", err)
		}
		previews[p.URL] = p
	}
	return previews, rows.Err()
}

// LinkImageType returns the MIME type of a preview image, or ErrNotFound
// when no preview uses that file.
func (s *Store) LinkImageType(ctx context.Context, hash string) (string, error) {
	var mimeType string
	query := `SELECT image_type FROM link_previews WHERE image_sha256 = ? LIMIT 1`
	err := s.db.QueryRowContext(ctx, query, hash).Scan(&mimeType)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("look up link image: %w", err)
	}
	return mimeType, nil
}

// ForgetLinkPreview removes the preview of a link that no note mentions
// any more, so that its image can be cleaned up.
func (s *Store) ForgetLinkPreview(ctx context.Context, url string) error {
	const remove = `DELETE FROM link_previews WHERE url = ?
		AND NOT EXISTS (SELECT 1 FROM notes WHERE instr(content, ?) > 0)`
	if _, err := s.db.ExecContext(ctx, remove, url, url); err != nil {
		return fmt.Errorf("forget preview of %s: %w", url, err)
	}
	return nil
}

func stringsToAny(values []string) []any {
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = v
	}
	return result
}

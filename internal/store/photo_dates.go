package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// PhotoDate is when a photo in the photo library was taken. Size and
// Modified are those of the file when the date was read.
type PhotoDate struct {
	Path     string
	Taken    time.Time
	Size     int64
	Modified time.Time
}

// PhotoFilter selects photos by the day they were taken.
type PhotoFilter struct {
	Folder string    // only photos in this folder and below; "" is all
	From   time.Time // the first day; zero means no start
	To     time.Time // the last day, included; zero means no end
	Limit  int
}

// photoTimeLayout keeps local time, so a day is the day on the camera.
const photoTimeLayout = time.DateTime

// PhotosTaken returns the photos that match the filter, the newest first
// and at most Limit, and how many match in all.
func (s *Store) PhotosTaken(ctx context.Context, filter PhotoFilter) ([]PhotoDate, int, error) {
	where, args := filter.conditions()
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM photo_dates WHERE `+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count photos: %w", err)
	}
	query := `SELECT path, taken, size, modified FROM photo_dates WHERE ` + where +
		` ORDER BY taken DESC, path LIMIT ?`
	found, err := s.photoDates(ctx, query, append(args, filter.Limit)...)
	return found, total, err
}

// conditions turns the filter into a WHERE clause with its arguments.
func (f PhotoFilter) conditions() (string, []any) {
	clauses, args := []string{"1"}, []any{}
	if f.Folder != "" {
		clauses = append(clauses, "substr(path, 1, length(?)) = ?")
		args = append(args, f.Folder+"/", f.Folder+"/")
	}
	if !f.From.IsZero() {
		clauses = append(clauses, "taken >= ?")
		args = append(args, f.From.Format(time.DateOnly))
	}
	if !f.To.IsZero() {
		clauses = append(clauses, "taken < ?")
		args = append(args, f.To.AddDate(0, 0, 1).Format(time.DateOnly))
	}
	return strings.Join(clauses, " AND "), args
}

// AllPhotoDates returns every photo on the list, by path.
func (s *Store) AllPhotoDates(ctx context.Context) (map[string]PhotoDate, error) {
	list, err := s.photoDates(ctx, `SELECT path, taken, size, modified FROM photo_dates`)
	if err != nil {
		return nil, err
	}
	byPath := make(map[string]PhotoDate, len(list))
	for _, photo := range list {
		byPath[photo.Path] = photo
	}
	return byPath, nil
}

func (s *Store) photoDates(ctx context.Context, query string, args ...any) ([]PhotoDate, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query photo dates: %w", err)
	}
	defer rows.Close()
	var list []PhotoDate
	for rows.Next() {
		photo, err := scanPhotoDate(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, photo)
	}
	return list, rows.Err()
}

func scanPhotoDate(rows *sql.Rows) (PhotoDate, error) {
	var photo PhotoDate
	var taken string
	var modified int64
	if err := rows.Scan(&photo.Path, &taken, &photo.Size, &modified); err != nil {
		return PhotoDate{}, fmt.Errorf("read photo date: %w", err)
	}
	var err error
	if photo.Taken, err = time.ParseInLocation(photoTimeLayout, taken, time.Local); err != nil {
		return PhotoDate{}, fmt.Errorf("date of photo %q: %w", photo.Path, err)
	}
	photo.Modified = time.Unix(modified, 0)
	return photo, nil
}

// SavePhotoDates puts photos on the list, or replaces what it said of them.
func (s *Store) SavePhotoDates(ctx context.Context, list []PhotoDate) error {
	const save = `INSERT OR REPLACE INTO photo_dates (path, taken, size, modified) VALUES (?, ?, ?, ?)`
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, p := range list {
			_, err := tx.ExecContext(ctx, save, p.Path, p.Taken.Format(photoTimeLayout), p.Size, p.Modified.Unix())
			if err != nil {
				return fmt.Errorf("save date of photo %q: %w", p.Path, err)
			}
		}
		return nil
	})
}

// DeletePhotoDates takes photos off the list. The photos stay as they are.
func (s *Store) DeletePhotoDates(ctx context.Context, paths []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, p := range paths {
			if _, err := tx.ExecContext(ctx, `DELETE FROM photo_dates WHERE path = ?`, p); err != nil {
				return fmt.Errorf("delete date of photo %q: %w", p, err)
			}
		}
		return nil
	})
}

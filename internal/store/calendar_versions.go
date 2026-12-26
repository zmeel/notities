package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// keptEventVersions is how many earlier versions of appointments there are,
// of all together.
const keptEventVersions = 100

// EventVersion is an appointment as it was before Notities changed it.
type EventVersion struct {
	ID       int64
	Calendar string // the address of its calendar on the server
	Href     string
	ICS      string
	Deleted  bool // it was deleted after this, and not just changed
	SavedAt  time.Time
}

// KeepEventVersion stores an appointment as it is before a change, and
// returns the id of the version. The oldest versions make room.
func (s *Store) KeepEventVersion(ctx context.Context, v EventVersion) (id int64, err error) {
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		const insert = `INSERT INTO calendar_versions (calendar, href, ics, deleted, saved_at) VALUES (?, ?, ?, ?, ?)`
		result, err := tx.ExecContext(ctx, insert, v.Calendar, v.Href, v.ICS, v.Deleted, now())
		if err != nil {
			return fmt.Errorf("keep a version of an appointment: %w", err)
		}
		if id, err = result.LastInsertId(); err != nil {
			return fmt.Errorf("keep a version of an appointment: %w", err)
		}
		const prune = `DELETE FROM calendar_versions WHERE id NOT IN (SELECT id FROM calendar_versions ORDER BY id DESC LIMIT ?)`
		if _, err := tx.ExecContext(ctx, prune, keptEventVersions); err != nil {
			return fmt.Errorf("drop old versions of appointments: %w", err)
		}
		return nil
	})
	return id, err
}

// DropEventVersion forgets a version, because the change did not go through.
func (s *Store) DropEventVersion(ctx context.Context, id int64) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM calendar_versions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("drop version %d of an appointment: %w", id, err)
	}
	return nil
}

const eventVersionQuery = `SELECT id, calendar, href, ics, deleted, saved_at FROM calendar_versions `

// EventVersions returns the earlier versions of all appointments, the newest
// first.
func (s *Store) EventVersions(ctx context.Context) ([]EventVersion, error) {
	rows, err := s.db.QueryContext(ctx, eventVersionQuery+`ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("list versions of appointments: %w", err)
	}
	defer rows.Close()
	var versions []EventVersion
	for rows.Next() {
		v, err := scanEventVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("scan a version of an appointment: %w", err)
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// EventVersion returns one earlier version, or ErrNotFound.
func (s *Store) EventVersion(ctx context.Context, id int64) (EventVersion, error) {
	v, err := scanEventVersion(s.db.QueryRowContext(ctx, eventVersionQuery+`WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return EventVersion{}, ErrNotFound
	}
	if err != nil {
		return EventVersion{}, fmt.Errorf("load version %d of an appointment: %w", id, err)
	}
	return v, nil
}

func scanEventVersion(row rowScanner) (EventVersion, error) {
	var v EventVersion
	var saved int64
	err := row.Scan(&v.ID, &v.Calendar, &v.Href, &v.ICS, &v.Deleted, &saved)
	v.SavedAt = unix(saved)
	return v, err
}

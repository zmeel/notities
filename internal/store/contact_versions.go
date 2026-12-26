package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// keptContactVersions is how many earlier versions a contact keeps: each can
// carry a photo.
const keptContactVersions = 20

// ContactVersion is a contact as it was on the server before a change.
type ContactVersion struct {
	ID      int64
	VCard   string
	SavedAt time.Time
}

// KeepContactVersion stores a contact as it is before a change, unless it is
// the same as the latest version. The oldest versions make room.
func (s *Store) KeepContactVersion(ctx context.Context, noteID int64, vcard string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		const insert = `INSERT INTO contact_versions (note_id, vcard, saved_at)
			SELECT ?1, ?2, ?3 WHERE ?2 IS NOT
				(SELECT vcard FROM contact_versions WHERE note_id = ?1 ORDER BY id DESC LIMIT 1)`
		if _, err := tx.ExecContext(ctx, insert, noteID, vcard, now()); err != nil {
			return fmt.Errorf("keep a version of contact %d: %w", noteID, err)
		}
		const prune = `DELETE FROM contact_versions WHERE note_id = ?1 AND id NOT IN
			(SELECT id FROM contact_versions WHERE note_id = ?1 ORDER BY id DESC LIMIT ?2)`
		if _, err := tx.ExecContext(ctx, prune, noteID, keptContactVersions); err != nil {
			return fmt.Errorf("drop old versions of contact %d: %w", noteID, err)
		}
		return nil
	})
}

// DropContactVersion forgets the version of a contact that is the same as how
// it still is, because the change did not go through.
func (s *Store) DropContactVersion(ctx context.Context, noteID int64, vcard string) error {
	const query = `DELETE FROM contact_versions WHERE note_id = ? AND vcard = ?`
	if _, err := s.db.ExecContext(ctx, query, noteID, vcard); err != nil {
		return fmt.Errorf("drop a version of contact %d: %w", noteID, err)
	}
	return nil
}

// ContactVersions returns the earlier versions of a contact, newest first.
func (s *Store) ContactVersions(ctx context.Context, noteID int64) ([]ContactVersion, error) {
	const query = `SELECT id, vcard, saved_at FROM contact_versions WHERE note_id = ? ORDER BY id DESC`
	rows, err := s.db.QueryContext(ctx, query, noteID)
	if err != nil {
		return nil, fmt.Errorf("list versions of contact %d: %w", noteID, err)
	}
	defer rows.Close()
	var versions []ContactVersion
	for rows.Next() {
		v, err := scanContactVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("scan contact version: %w", err)
		}
		versions = append(versions, v)
	}
	return versions, rows.Err()
}

// ContactVersion returns one earlier version of a contact, or ErrNotFound.
func (s *Store) ContactVersion(ctx context.Context, noteID, id int64) (ContactVersion, error) {
	const query = `SELECT id, vcard, saved_at FROM contact_versions WHERE note_id = ? AND id = ?`
	v, err := scanContactVersion(s.db.QueryRowContext(ctx, query, noteID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ContactVersion{}, ErrNotFound
	}
	if err != nil {
		return ContactVersion{}, fmt.Errorf("load version %d of a contact: %w", id, err)
	}
	return v, nil
}

func scanContactVersion(row rowScanner) (ContactVersion, error) {
	var v ContactVersion
	var saved int64
	err := row.Scan(&v.ID, &v.VCard, &saved)
	v.SavedAt = unix(saved)
	return v, err
}

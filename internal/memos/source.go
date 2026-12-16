// Package memos reads notes from the database of Memos v0.31.0
// (https://github.com/usememos/memos) and imports them into the store.
package memos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// ErrNotMemos means the file is not a database of a supported Memos version.
var ErrNotMemos = errors.New("not a Memos v0.31 database")

// requiredColumns lists what the importer reads. When one is missing the
// file comes from another Memos version and nothing is imported.
var requiredColumns = map[string][]string{
	"memo": {"id", "uid", "creator_id", "created_ts", "updated_ts",
		"row_status", "content", "pinned", "payload"},
	"memo_relation": {"memo_id", "related_memo_id", "type"},
	"user":          {"id", "username"},
	"attachment": {"uid", "memo_id", "filename", "type", "storage_type",
		"reference", "blob", "created_ts"},
}

// Source is a Memos database, opened read-only.
type Source struct {
	db *sql.DB

	// LocalDir is where the user copied the files that Memos kept on disk
	// instead of in its database. Empty means there are none.
	LocalDir string
}

// Open opens a Memos database file read-only and checks that it can be
// imported. The file is never changed.
func Open(ctx context.Context, path string) (*Source, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&immutable=1")
	if err != nil {
		return nil, fmt.Errorf("open memos database: %w", err)
	}
	source := &Source{db: db}
	if err := source.validate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return source, nil
}

// Close closes the database.
func (s *Source) Close() error {
	return s.db.Close()
}

func (s *Source) validate(ctx context.Context) error {
	for table, columns := range requiredColumns {
		have, err := s.columns(ctx, table)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrNotMemos, err)
		}
		for _, column := range columns {
			if !have[column] {
				return fmt.Errorf("%w: table %s has no column %s", ErrNotMemos, table, column)
			}
		}
	}
	return nil
}

// columns returns the column names of a table; none when the table is missing.
func (s *Source) columns(ctx context.Context, table string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		columns[name] = true
	}
	return columns, rows.Err()
}

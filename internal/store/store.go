// Package store keeps topics, notes and login sessions in a SQLite database.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// Errors returned by the store. Handlers turn them into user-facing messages.
var (
	ErrNotFound      = errors.New("not found")
	ErrEmptyName     = errors.New("name is empty")
	ErrDuplicateName = errors.New("name already used under the same parent")
	ErrCycle         = errors.New("topic cannot be moved below itself")
)

// Store gives access to the notes database.
type Store struct {
	db *sql.DB
}

// querier is the part of *sql.DB and *sql.Tx that the store needs,
// so the same helpers work inside and outside a transaction.
type querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// maxIdle is how many connections stay open. Opening one again takes longer
// than most queries.
const maxIdle = 8

// Open opens or creates the database at path and applies pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	return OpenWithBackup(ctx, path, nil)
}

// BackupFunc keeps a copy of a database that is about to change. The version
// is that of the last migration it has.
type BackupFunc func(ctx context.Context, s *Store, version int) error

// OpenWithBackup is Open that calls keep before migrations change a database
// that is already in use. When keep fails, nothing changes.
func OpenWithBackup(ctx context.Context, path string, keep BackupFunc) (*Store, error) {
	db, err := sql.Open("sqlite", dataSourceName(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxIdleConns(maxIdle)
	s := &Store{db: db}
	if err := s.prepare(ctx, keep); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// dataSourceName enables WAL mode for concurrent reads, foreign keys for
// integrity, and immediate transactions so writers never deadlock.
func dataSourceName(path string) string {
	return "file:" + path +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=busy_timeout(5000)" +
		"&_txlock=immediate"
}

// prepare brings the database up to date: the schema first, then data
// that newer versions derive from the notes.
func (s *Store) prepare(ctx context.Context, keep BackupFunc) error {
	if err := s.migrate(ctx, keep); err != nil {
		return err
	}
	return s.backfillLinks(ctx)
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// inTx runs fn inside a transaction and commits only when fn succeeds.
func (s *Store) inTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}

// nullID stores 0 as NULL, because 0 means "no topic" throughout the app.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// unix converts a stored Unix timestamp to a time.Time.
func unix(seconds int64) time.Time {
	return time.Unix(seconds, 0)
}

// now returns the current time as a Unix timestamp.
func now() int64 {
	return time.Now().Unix()
}

// Backup writes a complete, consistent copy of the database to path, which
// must not exist yet. The app keeps running while it is made.
func (s *Store) Backup(ctx context.Context, path string) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("back up database to %s: %w", path, err)
	}
	return nil
}

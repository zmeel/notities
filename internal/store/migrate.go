package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrate applies every migration that has not run yet, in order.
func (s *Store) migrate(ctx context.Context, keep BackupFunc) error {
	const create = `CREATE TABLE IF NOT EXISTS schema_version (version INTEGER PRIMARY KEY)`
	if _, err := s.db.ExecContext(ctx, create); err != nil {
		return fmt.Errorf("create schema_version: %w", err)
	}
	names, err := migrationNames()
	if err != nil {
		return err
	}
	if err := s.keepBefore(ctx, names[len(names)-1], keep); err != nil {
		return err
	}
	for _, name := range names {
		if err := s.applyMigration(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// keepBefore calls keep when the database has data and misses the last
// migration.
func (s *Store) keepBefore(ctx context.Context, last string, keep BackupFunc) error {
	newest, err := migrationVersion(last)
	if err != nil {
		return err
	}
	var current int
	const query = `SELECT COALESCE(MAX(version), 0) FROM schema_version`
	if err := s.db.QueryRowContext(ctx, query).Scan(&current); err != nil {
		return fmt.Errorf("read the version of the database: %w", err)
	}
	if keep == nil || current == 0 || current >= newest {
		return nil
	}
	if err := keep(ctx, s, current); err != nil {
		return fmt.Errorf("copy the database before the update: %w", err)
	}
	return nil
}

// migrationNames lists the embedded migration files, sorted by name.
func migrationNames() ([]string, error) {
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return nil, fmt.Errorf("read migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

// applyMigration runs one migration file inside a transaction,
// unless its version number is already recorded.
func (s *Store) applyMigration(ctx context.Context, name string) error {
	version, err := migrationVersion(name)
	if err != nil {
		return err
	}
	body, err := migrationFiles.ReadFile("migrations/" + name)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", name, err)
	}
	return s.inTx(ctx, func(tx *sql.Tx) error {
		var applied int
		const check = `SELECT COUNT(*) FROM schema_version WHERE version = ?`
		if err := tx.QueryRowContext(ctx, check, version).Scan(&applied); err != nil || applied > 0 {
			return err
		}
		return runMigration(ctx, tx, name, version, string(body))
	})
}

// runMigration executes the SQL of a migration and records its version.
func runMigration(ctx context.Context, tx *sql.Tx, name string, version int, body string) error {
	if _, err := tx.ExecContext(ctx, body); err != nil {
		return fmt.Errorf("apply migration %s: %w", name, err)
	}
	const record = `INSERT INTO schema_version (version) VALUES (?)`
	if _, err := tx.ExecContext(ctx, record, version); err != nil {
		return fmt.Errorf("record migration %s: %w", name, err)
	}
	return nil
}

// migrationVersion reads the number in front of a name like "0001_init.sql".
func migrationVersion(name string) (int, error) {
	prefix, _, found := strings.Cut(name, "_")
	if !found {
		return 0, fmt.Errorf("migration %s has no version prefix", name)
	}
	version, err := strconv.Atoi(prefix)
	if err != nil {
		return 0, fmt.Errorf("migration %s: %w", name, err)
	}
	return version, nil
}

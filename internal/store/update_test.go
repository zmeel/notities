package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// oldDatabase is a database that misses the last migration, as before an
// update. Undoing that one is enough for these tests.
func oldDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mustNote(t, s, 0, "Kraan vervangen")
	const undo = `DROP INDEX notes_recent; DROP INDEX notes_pinned; DROP INDEX notes_open_tasks;
		DROP INDEX notes_with_photos; DELETE FROM schema_version WHERE version > 20`
	if _, err := s.db.Exec(undo); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestOpenKeepsACopyBeforeAnUpdate(t *testing.T) {
	path, copied := oldDatabase(t), 0
	for range 2 { // the second time there is nothing to update
		s, err := OpenWithBackup(t.Context(), path, func(_ context.Context, _ *Store, version int) error {
			copied += version
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if found, err := s.Search(t.Context(), "kraan", 0); err != nil || len(found) != 1 {
			t.Errorf("after the update: %+v, %v", found, err)
		}
		_ = s.Close()
	}
	if copied != 20 {
		t.Errorf("versions copied add up to %d, want version 20 once", copied)
	}
}

func TestNoUpdateWithoutACopy(t *testing.T) {
	path, full := oldDatabase(t), errors.New("disk full")
	for range 2 { // still not updated the second time
		_, err := OpenWithBackup(t.Context(), path, func(context.Context, *Store, int) error { return full })
		if !errors.Is(err, full) {
			t.Errorf("open without a copy: %v", err)
		}
	}
	fresh := filepath.Join(t.TempDir(), "new.db")
	s, err := OpenWithBackup(t.Context(), fresh, func(context.Context, *Store, int) error { return full })
	if err != nil {
		t.Fatalf("a new database needs no copy: %v", err)
	}
	_ = s.Close()
}

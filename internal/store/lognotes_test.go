package store

import (
	"context"
	"os"
	"testing"
)

func TestLogNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	if _, err := s.CreateNote(ctx, NoteInput{Title: "Inlogpogingen Move"}); err != nil {
		t.Fatal(err)
	}
	_, err := s.LogNoteByTitle(ctx, "Inlogpogingen Move")
	expectError(t, err, ErrNotFound) // the user's own note is no log note
	id, err := s.CreateLogNote(ctx, "Inlogpogingen Stap")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.LogNoteByTitle(ctx, "inlogpogingen stap"); err != nil || got != id {
		t.Errorf("LogNoteByTitle = %d, %v; want %d", got, err, id)
	}
}

func TestMigrationMarksExistingLogNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	logNote, _ := s.CreateNote(ctx, NoteInput{Title: "Inlogpogingen Move"})
	_ = s.AppendLine(ctx, logNote, "- 2026-12-17 09:30:12 · Move · gelukt · jan")
	own, _ := s.CreateNote(ctx, NoteInput{Title: "Dagboek", Content: "- 2026-12-17 was een mooie dag"})
	migration, err := os.ReadFile("migrations/0009_api_log_notes.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.LogNoteByTitle(ctx, "Inlogpogingen Move"); err != nil || got != logNote {
		t.Errorf("the old log note is not marked: %d, %v", got, err)
	}
	if _, err := s.LogNoteByTitle(ctx, "Dagboek"); err == nil {
		t.Errorf("note %d is marked as a log note", own)
	}
}

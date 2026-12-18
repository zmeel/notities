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
	_ = s.PrependLine(ctx, logNote, "- 2026-12-17 09:30:12 · Move · gelukt · jan")
	own, _ := s.CreateNote(ctx, NoteInput{Title: "Dagboek", Content: "- 2026-12-17 was een mooie dag"})
	runMigrationFile(t, s, "0009_api_log_notes.sql")
	if got, err := s.LogNoteByTitle(ctx, "Inlogpogingen Move"); err != nil || got != logNote {
		t.Errorf("the old log note is not marked: %d, %v", got, err)
	}
	if _, err := s.LogNoteByTitle(ctx, "Dagboek"); err == nil {
		t.Errorf("note %d is marked as a log note", own)
	}
}

func TestMigrationPutsNewestLogLinesOnTop(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	logNote, _ := s.CreateLogNote(ctx, "Inlogpogingen Move")
	empty, _ := s.CreateLogNote(ctx, "Inlogpogingen Stap")
	own, _ := s.CreateNote(ctx, NoteInput{Title: "Dagboek", Content: "eerst\ndan"})
	setContent(t, s, logNote, "- oudste\n- middelste\n\n- nieuwste\n")
	runMigrationFile(t, s, "0010_log_notes_newest_first.sql")
	for id, want := range map[int64]string{logNote: "- nieuwste\n- middelste\n- oudste\n", empty: "", own: "eerst\ndan"} {
		if note, _ := s.Note(ctx, id); note.Content != want {
			t.Errorf("note %d: content = %q, want %q", id, note.Content, want)
		}
	}
}

func setContent(t *testing.T, s *Store, id int64, content string) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), "UPDATE notes SET content = ? WHERE id = ?", content, id); err != nil {
		t.Fatal(err)
	}
}

func runMigrationFile(t *testing.T, s *Store, name string) {
	t.Helper()
	migration, err := os.ReadFile("migrations/" + name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(t.Context(), string(migration)); err != nil {
		t.Fatal(err)
	}
}

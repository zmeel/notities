package store

import (
	"context"
	"testing"
)

func TestAppendLine(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id, _ := s.CreateNote(ctx, NoteInput{Title: "Inlogpogingen"})
	before, _ := s.Note(ctx, id)
	for _, line := range []string{"- eerste", "- tweede"} {
		if err := s.AppendLine(ctx, id, line); err != nil {
			t.Fatal(err)
		}
	}
	note, _ := s.Note(ctx, id)
	if note.Content != "- eerste\n- tweede\n" || !note.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("content = %q, updated %v → %v", note.Content, before.UpdatedAt, note.UpdatedAt)
	}
	if versions, _ := s.Versions(ctx, id); len(versions) != 0 {
		t.Errorf("appending kept %d versions", len(versions))
	}
	expectError(t, s.AppendLine(ctx, id+100, "x"), ErrNotFound)
}

func TestNoteIDByTitleIgnoresCase(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id, _ := s.CreateNote(ctx, NoteInput{Title: "Inlogpogingen Move"})
	if got, err := s.NoteIDByTitle(ctx, "inlogpogingen move"); err != nil || got != id {
		t.Errorf("NoteIDByTitle = %d, %v; want %d", got, err, id)
	}
	_, err := s.NoteIDByTitle(ctx, "Bestaat niet")
	expectError(t, err, ErrNotFound)
}

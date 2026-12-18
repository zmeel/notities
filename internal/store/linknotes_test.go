package store

import (
	"context"
	"errors"
	"testing"
)

func TestLinkNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	links := mustTopic(t, s, 0, "Links")
	inbox, err := s.CreateLinkNote(ctx, links, "Nieuwe links")
	if err != nil {
		t.Fatal(err)
	}
	mustNote(t, s, links, "# Gewone notitie\n- [ ] taak")
	if found, err := s.LinkNoteByTitle(ctx, "nieuwe LINKS"); err != nil || found != inbox {
		t.Fatalf("LinkNoteByTitle = %d, %v; want %d", found, err, inbox)
	}
	if _, err := s.LinkNoteByTitle(ctx, "Gewone notitie"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an ordinary note counts as a link note (err %v)", err)
	}
	notes, err := s.LinkNotes(ctx)
	if err != nil || len(notes) != 1 || notes[0].Kind != KindLinks {
		t.Fatalf("LinkNotes = %v, %v; want only the inbox", notes, err)
	}
}

func TestLinkNotesStayOutOfTasks(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	inbox, _ := s.CreateLinkNote(ctx, 0, "Nieuwe links")
	_ = s.PrependLine(ctx, inbox, "- [ ] 2026-12-17 · [Focaccia](https://example.com)")
	mustNote(t, s, 0, "- [ ] echte taak")
	notes, err := s.NotesWithOpenTasks(ctx)
	if err != nil || len(notes) != 1 || notes[0].Kind != "" {
		t.Fatalf("got %v (err %v), want only the ordinary note", notes, err)
	}
}

func TestEditContentsChangesNotesTogether(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	from, to := mustNote(t, s, 0, "a\nb"), mustNote(t, s, 0, "c")
	before, _ := s.Note(ctx, from)
	err := s.EditContents(ctx, []int64{from, to}, func(texts []string) ([]string, error) {
		return []string{"a", texts[1] + "\nb"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	after, _ := s.Note(ctx, from)
	moved, _ := s.Note(ctx, to)
	if after.Content != "a" || moved.Content != "c\nb" || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("got %q and %q, changed at %v", after.Content, moved.Content, after.UpdatedAt)
	}
	failed := s.EditContents(ctx, []int64{from}, func([]string) ([]string, error) { return nil, ErrNotFound })
	if !errors.Is(failed, ErrNotFound) {
		t.Errorf("the error of edit is lost: %v", failed)
	}
}

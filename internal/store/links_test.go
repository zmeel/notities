package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestNoteIDsByTitle(t *testing.T) {
	s := newTestStore(t)
	tuin := mustNote(t, s, 0, "# Tuin\nRozen")
	long := mustNote(t, s, 0, "Een hele lange eerste regel over de verbouwing van de badkamer")
	ids, err := s.NoteIDsByTitle(context.Background(), []string{"tuin", "een hele lange…", "bestaat niet"})
	if err != nil {
		t.Fatal(err)
	}
	if ids["tuin"] != tuin || ids["een hele lange…"] != long || len(ids) != 2 {
		t.Errorf("ids = %v, want tuin=%d and the long title=%d", ids, tuin, long)
	}
}

func TestBacklinks(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	tuin := mustNote(t, s, 0, "Tuin")
	plan := mustNote(t, s, 0, "Plan\nZie [[tuin]]")
	mustNote(t, s, 0, "Oud\nZie [[Tu…]]")
	mustNote(t, s, 0, "Los\nGeen link")
	links, err := s.Backlinks(ctx, tuin)
	if err != nil || len(links) != 2 {
		t.Fatalf("Backlinks = %d notes, %v; want 2", len(links), err)
	}
	if err := s.UpdateNote(ctx, plan, NoteInput{Content: "Plan\nZonder link"}); err != nil {
		t.Fatal(err)
	}
	if links, _ := s.Backlinks(ctx, tuin); len(links) != 1 {
		t.Errorf("after removing the link: %d backlinks, want 1", len(links))
	}
}

// TestBackfillLinks simulates a database from before wiki links: the link
// data is missing until the store is opened again.
func TestBackfillLinks(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	tuin := mustNote(t, first, 0, "Tuin")
	mustNote(t, first, 0, "Plan [[Tuin]]")
	_, err = first.db.ExecContext(ctx, `UPDATE notes SET title_key = ''; DELETE FROM note_links`)
	_ = first.Close()
	second, err2 := Open(ctx, path)
	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	defer second.Close()
	if links, _ := second.Backlinks(ctx, tuin); len(links) != 1 {
		t.Errorf("after reopening: %d backlinks, want 1", len(links))
	}
}

func TestNotesWithTitle(t *testing.T) {
	s := newTestStore(t)
	mustNote(t, s, 0, "Oude tuin")
	tuin := mustNote(t, s, 0, "Tuinplan")
	mustNote(t, s, 0, "Fiets")
	notes, err := s.NotesWithTitle(context.Background(), "TUIN", 5)
	if err != nil || len(notes) != 2 || notes[0].ID != tuin {
		t.Errorf("NotesWithTitle = %d notes (first %v), %v; want Tuinplan first of 2", len(notes), notes, err)
	}
}

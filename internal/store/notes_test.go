package store

import (
	"context"
	"slices"
	"testing"
)

func TestNoteLifecycle(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "# Paklijst", "vakantie")
	in := NoteInput{Title: " Paklijst ", Content: "- [ ] Paspoort", Tags: []string{"reis", "reis"}}
	if err := s.UpdateNote(ctx, id, in); err != nil {
		t.Fatal(err)
	}
	note, _ := s.Note(ctx, id)
	if note.Title != "Paklijst" || note.Content != in.Content || !slices.Equal(note.Tags, []string{"reis"}) {
		t.Fatalf("unexpected note: %+v", note)
	}
	if err := s.SetPinned(ctx, id, true); err != nil {
		t.Fatal(err)
	}
}

func TestDeleteNote(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "weg ermee", "tag")
	if err := s.DeleteNote(ctx, id); err != nil {
		t.Fatal(err)
	}
	_, err := s.Note(ctx, id)
	expectError(t, err, ErrNotFound)
	expectError(t, s.UpdateNote(ctx, id, NoteInput{}), ErrNotFound)
	expectError(t, s.DeleteNote(ctx, id), ErrNotFound)
}

func TestCreateNoteInMissingTopic(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	_, err := s.CreateNote(ctx, NoteInput{TopicID: 42, Content: "x"})
	expectError(t, err, ErrNotFound)
}

func TestMoveNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	tuin := mustTopic(t, s, 0, "Tuin")
	a, b := mustNote(t, s, 0, "a"), mustNote(t, s, 0, "b")
	moved, err := s.MoveNotes(ctx, []int64{a, b}, tuin)
	if err != nil || moved != 2 {
		t.Fatalf("moved %d notes, err %v", moved, err)
	}
	if count, _ := s.CountUnsorted(ctx); count != 0 {
		t.Fatalf("%d unsorted notes left", count)
	}
	_, err = s.MoveNotes(ctx, []int64{a}, 999)
	expectError(t, err, ErrNotFound)
	if moved, _ := s.MoveNotes(ctx, []int64{a}, 0); moved != 1 {
		t.Fatal("moving back to unsorted failed")
	}
}

type filterCase struct {
	filter NoteFilter
	want   int
}

func filterCases(tuin int64) []filterCase {
	return []filterCase{
		{NoteFilter{TopicID: tuin}, 1},
		{NoteFilter{Unsorted: true}, 1},
		{NoteFilter{Unsorted: true, Tag: "recepten"}, 1},
		{NoteFilter{Unsorted: true, Tag: "onbekend"}, 0},
		{NoteFilter{Archived: true}, 1},
		{NoteFilter{Limit: 1}, 1},
		{NoteFilter{Pinned: true}, 1},
		{NoteFilter{}, 2},
	}
}

func TestNotesFilter(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	tuin := mustTopic(t, s, 0, "Tuin")
	pinned := mustNote(t, s, tuin, "in topic")
	_ = s.SetPinned(ctx, pinned, true)
	mustNote(t, s, 0, "soep", "recepten")
	archived := mustNote(t, s, 0, "oud")
	_ = s.SetArchived(ctx, archived, true)
	for _, tt := range filterCases(tuin) {
		notes, err := s.Notes(ctx, tt.filter)
		if err != nil || len(notes) != tt.want {
			t.Errorf("filter %+v: got %d notes (err %v), want %d", tt.filter, len(notes), err, tt.want)
		}
	}
}

func TestPinnedNotesComeFirst(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	pinned := mustNote(t, s, 0, "belangrijk")
	mustNote(t, s, 0, "nieuwer")
	_ = s.SetPinned(ctx, pinned, true)
	notes, _ := s.Notes(ctx, NoteFilter{Unsorted: true})
	if notes[0].ID != pinned {
		t.Fatalf("first note is %d, want pinned note %d", notes[0].ID, pinned)
	}
}

func TestUnsortedTags(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	tuin := mustTopic(t, s, 0, "Tuin")
	mustNote(t, s, 0, "a", "recepten")
	mustNote(t, s, 0, "b", "recepten", "soep")
	mustNote(t, s, tuin, "c", "planten")
	tags, err := s.UnsortedTags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []TagCount{{"recepten", 2}, {"soep", 1}}
	if !slices.Equal(tags, want) {
		t.Fatalf("got %v, want %v", tags, want)
	}
}

func TestImporterSkipsExistingNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	note := Note{Content: "uit memos", Source: "memos", SourceID: "abc"}
	var added []bool
	for range 2 {
		err := s.Import(ctx, func(im *Importer) error {
			ok, err := im.AddNote(ctx, note)
			added = append(added, ok)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(added, []bool{true, false}) {
		t.Fatalf("added %v, want first true then false", added)
	}
}

func TestSetColumns(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "Krant", "")
	if note, _ := s.Note(ctx, id); note.Columns != 1 {
		t.Fatalf("a new note has %d columns, want 1", note.Columns)
	}
	if err := s.SetColumns(ctx, id, 3); err != nil {
		t.Fatal(err)
	}
	if note, _ := s.Note(ctx, id); note.Columns != 3 {
		t.Fatalf("columns = %d, want 3", note.Columns)
	}
	for _, wrong := range []int{0, MaxColumns + 1} {
		if err := s.SetColumns(ctx, id, wrong); err == nil {
			t.Errorf("SetColumns(%d) gave no error", wrong)
		}
	}
	expectError(t, s.SetColumns(ctx, id+100, 2), ErrNotFound)
}

func TestSetLook(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "Groot", "")
	if err := s.SetLook(ctx, id, "size=large"); err != nil {
		t.Fatal(err)
	}
	if note, _ := s.Note(ctx, id); note.Look != "size=large" {
		t.Fatalf("look = %q, want size=large", note.Look)
	}
	expectError(t, s.SetLook(ctx, id+100, ""), ErrNotFound)
}

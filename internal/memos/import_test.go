package memos

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/zmeel/notities/internal/store"
)

func newStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "notities.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestImportPutsTagsInTopics(t *testing.T) {
	ctx, src, st := context.Background(), openSource(t), newStore(t)
	huis, _ := st.CreateTopic(ctx, 0, "Huis", "")
	opts := Options{CreatorID: 1, Targets: map[string]Target{
		"recepten":     {NewPath: []string{"Eten", "Recepten"}},
		"huis/klussen": {TopicID: huis},
	}}
	result, err := Import(ctx, src, st, opts)
	if err != nil || result.Imported != 4 || result.Existing != 0 {
		t.Fatalf("first import: %+v, err %v", result, err)
	}
	tree, _ := st.Tree(ctx)
	recipes := tree.Flat()[1]
	if tree.PathName(recipes.ID) != "Eten › Recepten" || recipes.NoteCount != 2 {
		t.Fatalf("recipes topic: %q with %d notes", tree.PathName(recipes.ID), recipes.NoteCount)
	}
	if tree.Node(huis).NoteCount != 1 {
		t.Fatalf("Huis has %d notes, want 1", tree.Node(huis).NoteCount)
	}
}

func TestImportTwiceSkipsExistingNotes(t *testing.T) {
	ctx, src, st := context.Background(), openSource(t), newStore(t)
	if _, err := Import(ctx, src, st, Options{CreatorID: 1}); err != nil {
		t.Fatal(err)
	}
	result, err := Import(ctx, src, st, Options{CreatorID: 1})
	if err != nil || result.Imported != 0 || result.Existing != 4 {
		t.Fatalf("second import: %+v, err %v", result, err)
	}
}

func TestImportKeepsMemoDetails(t *testing.T) {
	ctx, src, st := context.Background(), openSource(t), newStore(t)
	if _, err := Import(ctx, src, st, Options{CreatorID: 1, SkipArchived: true}); err != nil {
		t.Fatal(err)
	}
	notes, _ := st.Notes(ctx, store.NoteFilter{Unsorted: true})
	if len(notes) != 3 {
		t.Fatalf("got %d unsorted notes, want 3 (archived memo skipped)", len(notes))
	}
	pinned := notes[0]
	if !pinned.Pinned || pinned.Source != "memos" || pinned.SourceID != "m2" || pinned.CreatedAt.Unix() != 1700000200 {
		t.Fatalf("pinned memo imported as %+v", pinned)
	}
}

func TestImportToMissingTopicChangesNothing(t *testing.T) {
	ctx, src, st := context.Background(), openSource(t), newStore(t)
	opts := Options{CreatorID: 1, Targets: map[string]Target{"recepten": {TopicID: 99}}}
	if _, err := Import(ctx, src, st, opts); err == nil {
		t.Fatal("import into a missing topic should fail")
	}
	if count, _ := st.CountUnsorted(ctx); count != 0 {
		t.Fatalf("%d notes stored by a failed import", count)
	}
}

package store

import (
	"context"
	"testing"
)

func TestVersionsKeepRestedText(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	id, _ := st.CreateNote(ctx, NoteInput{Content: "eerste"})
	_ = st.UpdateNote(ctx, id, NoteInput{Content: "tweede"})
	if versions, _ := st.Versions(ctx, id); len(versions) != 0 {
		t.Fatalf("a fresh text was kept: %+v", versions)
	}
	letRest(t, st, id)
	_ = st.UpdateNote(ctx, id, NoteInput{Content: "derde"})
	versions, err := st.Versions(ctx, id)
	if err != nil || len(versions) != 1 || versions[0].Content != "tweede" {
		t.Fatalf("versions = %+v, err %v; want the rested text", versions, err)
	}
}

func TestRestoreKeepsTheReplacedText(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	id, _ := st.CreateNote(ctx, NoteInput{Content: "oud"})
	letRest(t, st, id)
	_ = st.UpdateNote(ctx, id, NoteInput{Content: "nieuw"})
	versions, _ := st.Versions(ctx, id)
	if err := st.RestoreVersion(ctx, id, versions[0].ID); err != nil {
		t.Fatal(err)
	}
	note, _ := st.Note(ctx, id)
	versions, _ = st.Versions(ctx, id)
	if note.Content != "oud" || len(versions) != 2 || versions[0].Content != "nieuw" {
		t.Errorf("after restore: %q with versions %+v", note.Content, versions)
	}
}

func TestVersionOfOtherNoteIsNotFound(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	first, _ := st.CreateNote(ctx, NoteInput{Content: "a"})
	second, _ := st.CreateNote(ctx, NoteInput{Content: "b"})
	letRest(t, st, first)
	_ = st.UpdateNote(ctx, first, NoteInput{Content: "a2"})
	versions, _ := st.Versions(ctx, first)
	if _, err := st.Version(ctx, second, versions[0].ID); err != ErrNotFound {
		t.Errorf("version through another note: %v", err)
	}
}

// letRest makes a note look as if it was last changed an hour ago.
func letRest(t *testing.T, st *Store, id int64) {
	t.Helper()
	if _, err := st.db.Exec(`UPDATE notes SET updated_at = updated_at - 3600 WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
}

package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFeaturedNotePrefersPinnedNotes(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if _, err := st.FeaturedNote(ctx, 1); err != ErrNotFound {
		t.Fatalf("featured note of empty store: %v", err)
	}
	mustNote(t, st, 0, "Kort")
	long := mustNote(t, st, 0, strings.Repeat("Lange tekst. ", 20))
	if note, _ := st.FeaturedNote(ctx, 1); note.ID != long {
		t.Errorf("without pins featured %d, want the long note %d", note.ID, long)
	}
	short := mustNote(t, st, 0, "Vastgezet")
	_ = st.SetPinned(ctx, short, true)
	for day := range int64(5) {
		if note, _ := st.FeaturedNote(ctx, day); note.ID != short {
			t.Errorf("day %d featured %d, want the pinned note %d", day, note.ID, short)
		}
	}
}

func TestFeaturedNoteChangesPerDay(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	for range 5 {
		_ = st.SetPinned(ctx, mustNote(t, st, 0, "Vast"), true)
	}
	seen := map[int64]bool{}
	for day := range int64(10) {
		note, _ := st.FeaturedNote(ctx, day)
		seen[note.ID] = true
	}
	if len(seen) < 2 {
		t.Errorf("ten days featured only %v", seen)
	}
}

func TestForgottenNotesAreOldAndActive(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	old := mustNote(t, st, 0, "Oud")
	archived := mustNote(t, st, 0, "Oud en gearchiveerd")
	mustNote(t, st, 0, "Nieuw")
	_ = st.SetArchived(ctx, archived, true)
	_, _ = st.db.Exec(`UPDATE notes SET updated_at = updated_at - 86400 * 100 WHERE id IN (?, ?)`, old, archived)
	notes, err := st.ForgottenNotes(ctx, time.Now().AddDate(0, 0, -90), 3, 5)
	if err != nil || len(notes) != 1 || notes[0].ID != old {
		t.Errorf("forgotten = %+v, %v; want only note %d", notes, err, old)
	}
}

func TestImagesForHomePage(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	noteID := mustNote(t, st, 0, "Foto's")
	_, _ = st.AddAttachment(ctx, Attachment{NoteID: noteID, Filename: "a.pdf", MimeType: "application/pdf", SHA256: "a"})
	photo, _ := st.AddAttachment(ctx, Attachment{NoteID: noteID, Filename: "b.jpg", MimeType: "image/jpeg", SHA256: "b"})
	if a, err := st.ImageOfTheDay(ctx, 7); err != nil || a.ID != photo {
		t.Errorf("image of the day = %+v, %v; want %d", a, err, photo)
	}
	if a, err := st.FirstImage(ctx, noteID); err != nil || a.ID != photo {
		t.Errorf("first image = %+v, %v; want %d", a, err, photo)
	}
	_ = st.SetArchived(ctx, noteID, true)
	if _, err := st.ImageOfTheDay(ctx, 7); err != ErrNotFound {
		t.Errorf("image of an archived note: %v", err)
	}
}

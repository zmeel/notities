package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// addImages gives a note n images, made one second apart.
func addImages(t *testing.T, s *Store, noteID int64, n int) []int64 {
	t.Helper()
	var ids []int64
	for i := range n {
		file := Attachment{NoteID: noteID, Filename: "foto.jpg", MimeType: "image/jpeg", SHA256: "x",
			CreatedAt: time.Unix(int64(1_700_000_000+i), 0)}
		id, err := s.AddAttachment(context.Background(), file)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	return ids
}

func TestImages(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	active, archived := mustNote(t, s, 0, "Vakantie"), mustNote(t, s, 0, "Oud")
	ids := addImages(t, s, active, 3)
	addImages(t, s, archived, 2)
	_, _ = s.AddAttachment(ctx, Attachment{NoteID: active, Filename: "a.pdf", MimeType: "application/pdf", SHA256: "a"})
	_ = s.SetArchived(ctx, archived, true)
	if count, err := s.CountImages(ctx); err != nil || count != 3 {
		t.Errorf("CountImages = %d, %v; want 3", count, err)
	}
	newest, err := s.Images(ctx, 2)
	if err != nil || len(newest) != 2 || newest[0].ID != ids[2] || newest[1].ID != ids[1] {
		t.Errorf("Images = %+v, %v; want the two newest", newest, err)
	}
	if daily, err := s.ImagesOfTheDay(ctx, 7, 10); err != nil || len(daily) != 3 {
		t.Errorf("ImagesOfTheDay = %d images, %v; want 3", len(daily), err)
	}
}

func TestNotesByID(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "Een")
	notes, err := s.NotesByID(ctx, []int64{id, 999})
	if err != nil || len(notes) != 1 || notes[id].ID != id {
		t.Errorf("NotesByID = %+v, %v; want only note %d", notes, err, id)
	}
}

func TestNotesContaining(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	mustNote(t, s, 0, "Reis\n![IMG](/photos/Reis/IMG.jpg)")
	archived := mustNote(t, s, 0, "Oud\n![IMG](/photos/Oud/IMG.jpg)")
	mustNote(t, s, 0, "Zonder foto")
	_ = s.SetArchived(ctx, archived, true)
	notes, err := s.NotesContaining(ctx, "](/photos/")
	if err != nil || len(notes) != 1 || !strings.HasPrefix(notes[0].Content, "Reis") {
		t.Errorf("NotesContaining = %+v, %v; want only the active note with a photo", notes, err)
	}
}

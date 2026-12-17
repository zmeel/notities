package store

import (
	"context"
	"testing"
)

func TestNotesOfSubtopics(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis, tuin, keuken, first := subtopicNotes(t, s)
	byTopic, err := s.NotesOfSubtopics(ctx, huis, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(byTopic) != 2 || len(byTopic[tuin]) != 2 || len(byTopic[keuken]) != 1 {
		t.Fatalf("got %v, want 2 notes for Tuin and 1 for Keuken", byTopic)
	}
	if byTopic[tuin][0].ID != first {
		t.Error("the pinned note does not come first")
	}
}

// subtopicNotes makes Huis with the subtopics Tuin (three notes, the oldest
// pinned, and a subtopic of its own) and Keuken (one note).
func subtopicNotes(t *testing.T, s *Store) (huis, tuin, keuken, pinned int64) {
	huis = mustTopic(t, s, 0, "Huis")
	tuin, keuken = mustTopic(t, s, huis, "Tuin"), mustTopic(t, s, huis, "Keuken")
	badkamer := mustTopic(t, s, tuin, "Badkamer")
	mustNote(t, s, huis, "direct in huis")
	mustNote(t, s, badkamer, "one level deeper")
	pinned = mustNote(t, s, tuin, "oldest, but pinned")
	if err := s.SetPinned(t.Context(), pinned, true); err != nil {
		t.Fatal(err)
	}
	mustNote(t, s, tuin, "unpinned")
	mustNote(t, s, tuin, "unpinned too; one of these two is left out")
	mustNote(t, s, keuken, "kitchen")
	return huis, tuin, keuken, pinned
}

func TestFirstImagesInTopic(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	tuin := mustTopic(t, s, 0, "Tuin")
	withImages, without := mustNote(t, s, tuin, "photos"), mustNote(t, s, tuin, "text")
	elsewhere := mustNote(t, s, 0, "unsorted photo")
	for _, a := range []Attachment{
		{NoteID: withImages, Filename: "first.jpg", MimeType: "image/jpeg", SHA256: "a"},
		{NoteID: withImages, Filename: "second.jpg", MimeType: "image/jpeg", SHA256: "b"},
		{NoteID: without, Filename: "doc.pdf", MimeType: "application/pdf", SHA256: "c"},
		{NoteID: elsewhere, Filename: "other.jpg", MimeType: "image/jpeg", SHA256: "d"},
	} {
		if _, err := s.AddAttachment(ctx, a); err != nil {
			t.Fatal(err)
		}
	}
	images, err := s.FirstImagesInTopic(ctx, tuin)
	if err != nil || len(images) != 1 || images[withImages].Filename != "first.jpg" {
		t.Fatalf("got %v (err %v), want only first.jpg", images, err)
	}
}

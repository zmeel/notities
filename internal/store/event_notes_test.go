package store

import (
	"testing"
	"time"
)

func TestEventNotes(t *testing.T) {
	s := newTestStore(t)
	id, _ := s.CreateNote(t.Context(), NoteInput{Content: "Vragen"})
	want := EventNote{NoteID: id, UID: "a@x", Day: "2026-12-28", Title: "Tandarts", Start: time.Unix(1_800_000_000, 0)}
	if err := s.SaveEventNote(t.Context(), want); err != nil {
		t.Fatal(err)
	}
	notes, err := s.EventNotes(t.Context())
	if err != nil || len(notes) != 1 || notes[0].UID != want.UID || !notes[0].Start.Equal(want.Start) {
		t.Fatalf("got %+v, %v", notes, err)
	}
	if err := s.DeleteNote(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if notes, err = s.EventNotes(t.Context()); err != nil || len(notes) != 0 {
		t.Errorf("after deleting the note: %+v, %v", notes, err)
	}
}

func TestEventsMentioningABrokenLine(t *testing.T) {
	s := newTestStore(t)
	if err := s.SaveCalendars(t.Context(), []Calendar{{Href: "/home/"}}); err != nil {
		t.Fatal(err)
	}
	event := CalendarEvent{Href: "/home/1.ics", ICS: "UID:long-\r\n uid@x\r\nSUMMARY:Tandarts"}
	if err := s.SaveEvents(t.Context(), "/home/", []CalendarEvent{event}); err != nil {
		t.Fatal(err)
	}
	for uid, want := range map[string]int{"long-uid@x": 1, "%": 0} {
		if events, err := s.EventsMentioning(t.Context(), uid); err != nil || len(events) != want {
			t.Errorf("%s: %d appointments, %v; want %d", uid, len(events), err, want)
		}
	}
}

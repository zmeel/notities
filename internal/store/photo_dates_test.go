package store

import (
	"testing"
	"time"
)

// photoAt is a photo taken at a moment like "2026-12-20 10:11:12".
func photoAt(t *testing.T, path, taken string) PhotoDate {
	t.Helper()
	at, err := time.ParseInLocation(photoTimeLayout, taken, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return PhotoDate{Path: path, Taken: at, Size: 7, Modified: time.Unix(1000, 0)}
}

func photoStore(t *testing.T) *Store {
	t.Helper()
	s := newTestStore(t)
	list := []PhotoDate{photoAt(t, "reis/dag 1/a.jpg", "2026-12-19 23:59:59"), photoAt(t, "reis/b.jpg", "2026-12-20 00:00:00"),
		photoAt(t, "reis 2/c.jpg", "2026-12-20 23:59:59"), photoAt(t, "d.jpg", "2026-12-21 00:00:00")}
	if err := s.SavePhotoDates(t.Context(), list); err != nil {
		t.Fatal(err)
	}
	return s
}

// takenCase is a filter on the photos of photoStore and what it finds.
type takenCase struct {
	name   string
	filter PhotoFilter
	total  int
	want   string // the paths, in order
}

func takenCases() []takenCase {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.Local) }
	return []takenCase{
		{"all", PhotoFilter{Limit: 9}, 4, "d.jpg reis 2/c.jpg reis/b.jpg reis/dag 1/a.jpg "},
		{"one day", PhotoFilter{From: day(20), To: day(20), Limit: 9}, 2, "reis 2/c.jpg reis/b.jpg "},
		{"from", PhotoFilter{From: day(21), Limit: 9}, 1, "d.jpg "},
		{"until", PhotoFilter{To: day(19), Limit: 9}, 1, "reis/dag 1/a.jpg "},
		{"folder and below", PhotoFilter{Folder: "reis", Limit: 9}, 2, "reis/b.jpg reis/dag 1/a.jpg "},
		{"limit", PhotoFilter{Limit: 1}, 4, "d.jpg "},
	}
}

func TestPhotosTaken(t *testing.T) {
	s := photoStore(t)
	for _, tc := range takenCases() {
		list, total, err := s.PhotosTaken(t.Context(), tc.filter)
		got := ""
		for _, p := range list {
			got += p.Path + " "
		}
		if err != nil || total != tc.total || got != tc.want {
			t.Errorf("%s: %q, total %d (%v); want %q, total %d", tc.name, got, total, err, tc.want, tc.total)
		}
	}
}

func TestPhotoDatesChange(t *testing.T) {
	s := photoStore(t)
	want := photoAt(t, "d.jpg", "2020-01-01 12:00:00")
	if err := s.SavePhotoDates(t.Context(), []PhotoDate{want}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePhotoDates(t.Context(), []string{"reis/b.jpg", "bestaat-niet.jpg"}); err != nil {
		t.Fatal(err)
	}
	list, err := s.AllPhotoDates(t.Context())
	if err != nil || len(list) != 3 || list["d.jpg"] != want {
		t.Errorf("list = %v (%v), want 3 photos and d.jpg as %v", list, err, want)
	}
}

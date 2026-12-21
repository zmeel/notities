package photos

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// newTestIndex makes an index of a library in dir, with a real database.
func newTestIndex(t *testing.T, dir string) (*Index, *store.Store) {
	t.Helper()
	library, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { library.Close(); st.Close() })
	return NewIndex(library, st), st
}

// updated runs an update and returns the list by path.
func updated(t *testing.T, x *Index, st *store.Store) map[string]store.PhotoDate {
	t.Helper()
	if err := x.Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	list, err := st.AllPhotoDates(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestIndexFindsPhotosInAllFolders(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, testFiles)
	copyTestPhoto(t, dir, "exif.heic", "a/b/c/IMG_2.HEIC")
	x, st := newTestIndex(t, dir)
	list := updated(t, x, st)
	if got := list["a/b/c/IMG_2.HEIC"].Taken.Format(takenFormat); got != "2023-07-14 16:05:09" {
		t.Errorf("photo in a deep folder taken %s", got)
	}
	// Not the hidden photos, those in @eaDir and #recycle, or the text file.
	if len(list) != 4 {
		t.Errorf("list = %v, want 4 photos", list)
	}
	if status := x.Status(); status.Busy {
		t.Errorf("status after the update = %+v", status)
	}
}

func TestIndexFollowsChanges(t *testing.T) {
	dir := t.TempDir()
	copyTestPhoto(t, dir, "plain.jpg", "a.jpg")
	copyTestPhoto(t, dir, "plain.jpg", "weg.jpg")
	x, st := newTestIndex(t, dir)
	updated(t, x, st)
	copyTestPhoto(t, dir, "exif.jpg", "a.jpg")
	if err := os.Remove(filepath.Join(dir, "weg.jpg")); err != nil {
		t.Fatal(err)
	}
	list := updated(t, x, st)
	if len(list) != 1 || list["a.jpg"].Taken.Format(takenFormat) != "2023-07-14 16:05:09" {
		t.Errorf("list = %v, want only a.jpg with its new date", list)
	}
}

func TestIndexReadsOnlyWhatChanged(t *testing.T) {
	at := time.Unix(1000, 0)
	files := []File{{"zelfde.jpg", 5, at}, {"groter.jpg", 6, at}, {"nieuw.jpg", 5, at.Add(time.Hour)}}
	known := map[string]store.PhotoDate{"zelfde.jpg": {Size: 5, Modified: at}, "groter.jpg": {Size: 5, Modified: at},
		"weg.jpg": {}}
	changed := changedFiles(files, known)
	if len(changed) != 2 || changed[0].Path != "nieuw.jpg" || changed[1].Path != "groter.jpg" {
		t.Errorf("changed = %v, want nieuw.jpg and then groter.jpg", changed)
	}
	if gone := goneFiles(files, known); len(gone) != 1 || gone[0] != "weg.jpg" {
		t.Errorf("gone = %v, want weg.jpg", gone)
	}
}

func TestWakeWaitsAMinute(t *testing.T) {
	x, st := newTestIndex(t, t.TempDir())
	x.Wake()
	x.Wake()
	if len(x.wake) != 1 {
		t.Error("Wake before the first update should ask for one")
	}
	<-x.wake
	updated(t, x, st)
	if x.Wake(); len(x.wake) != 0 {
		t.Error("Wake right after an update should do nothing")
	}
}

func TestUntilHour(t *testing.T) {
	at := func(hour int) time.Time { return time.Date(2026, 12, 20, hour, 0, 0, 0, time.UTC) }
	if before, after := untilHour(at(1), 3), untilHour(at(3), 3); before != 2*time.Hour || after != 24*time.Hour {
		t.Errorf("until 3:00 = %v at 1:00 and %v at 3:00", before, after)
	}
}

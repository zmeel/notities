package fail2ban

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

func newDaily(t *testing.T, f *fakeDB, now *time.Time) (Daily, *store.Store) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "notities.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	d := Daily{Store: st, Path: f.path, Watch: []string{"vaulwarden-auth"}, Hour: 6, Now: func() time.Time { return *now }}
	return d, st
}

// writeToday runs WriteToday and stops the test when it fails.
func writeToday(t *testing.T, d Daily) {
	if err := d.WriteToday(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// storedNote reads the note the summary was written in.
func storedNote(t *testing.T, st *store.Store) store.Note {
	settings, err := st.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	note, err := st.Note(context.Background(), mustID(t, settings[settingNote]))
	if err != nil {
		t.Fatal(err)
	}
	return note
}

func TestDailyWritesTheNoteOnceADayFromItsHour(t *testing.T) {
	f := newFakeDB(t, "sasl")
	f.ban("sasl", "203.0.113.7", testNow.Add(-time.Hour), time.Hour, 2)
	now := testNow.Add(-time.Minute) // 05:59
	d, st := newDaily(t, f, &now)
	writeToday(t, d)
	if settings, _ := st.Settings(context.Background()); settings[settingNote] != "" {
		t.Fatal("the summary should wait until 06:00")
	}
	now = testNow
	writeToday(t, d)
	f.ban("sasl", "203.0.113.8", testNow, time.Hour, 1)
	writeToday(t, d)
	settings, _ := st.Settings(context.Background())
	if settings[settingDays] != "2026-12-20:1" || settings[settingDay] != "2026-12-20" {
		t.Errorf("settings = %v, want one summary of one ban today", settings)
	}
}

func TestDailyNoteIsTaggedNotPinned(t *testing.T) {
	f := newFakeDB(t, "sasl", "vaulwarden-auth")
	f.ban("vaulwarden-auth", "203.0.113.7", testNow.Add(-time.Hour), time.Hour, 1)
	now := testNow
	d, st := newDaily(t, f, &now)
	writeToday(t, d)
	settings, _ := st.Settings(context.Background())
	id := settings[settingNote]
	note := storedNote(t, st)
	if note.Pinned || note.Title != NoteTitle || id == "" || !slices.Contains(note.Tags, store.SecurityTag) {
		t.Errorf("note = %+v, want %q with the security tag, not pinned", note, NoteTitle)
	}
	named := strings.Contains(note.Content, "## Opvallend\n\n- 1 ban in vaulwarden-auth")
	if !named || !slices.Equal(markdown.Tags(note.Content), []string{store.SecurityTag}) {
		t.Errorf("want the watched ban under Opvallend and the tag in the text, so it stays when edited:\n%s", note.Content)
	}
}

func TestDailyNoteText(t *testing.T) {
	f := newFakeDB(t, "sasl", "dovecot")
	f.ban("sasl", "203.0.113.7", testNow.Add(-time.Hour), 2*time.Hour, 3) // banned until 07:00
	now := testNow
	d, st := newDaily(t, f, &now)
	settings := map[string]string{settingDays: "2026-12-19:4 kapot 2026-12-18:x"}
	if err := d.Write(context.Background(), now, settings); err != nil {
		t.Fatal(err)
	}
	note := storedNote(t, st)
	for _, want := range []string{"Bijgewerkt op 20-12-2026 om 06:00", "| sasl | 1 | 1 |", "| dovecot | 0 | 0 |",
		"| **Totaal** | **1** | **1** |", "| 203.0.113.7 | sasl | 1 | 3 | 05:00 |", "| 19-12 | 20-12 |", "| 4 | 1 |"} {
		if !strings.Contains(note.Content, want) {
			t.Errorf("note lacks %q:\n%s", want, note.Content)
		}
	}
	if strings.Contains(note.Content, "Opvallend") {
		t.Error("an ordinary day has nothing under Opvallend")
	}
}

func mustID(t *testing.T, s string) int64 {
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id == 0 {
		t.Fatalf("no note id in %q", s)
	}
	return id
}

func TestDailyMakesTheNoteAgainWhenDeleted(t *testing.T) {
	f := newFakeDB(t, "sasl")
	now := testNow
	d, st := newDaily(t, f, &now)
	ctx := context.Background()
	if err := d.Write(ctx, now, map[string]string{}); err != nil {
		t.Fatal(err)
	}
	settings, _ := st.Settings(ctx)
	if err := st.DeleteNote(ctx, mustID(t, settings[settingNote])); err != nil {
		t.Fatal(err)
	}
	if err := d.Write(ctx, now.Add(24*time.Hour), settings); err != nil {
		t.Fatal(err)
	}
	after, _ := st.Settings(ctx)
	if _, err := st.Note(ctx, mustID(t, after[settingNote])); err != nil {
		t.Errorf("a deleted note should be made again: %v", err)
	}
}

func TestDailyFailsWithoutTheDatabase(t *testing.T) {
	now := testNow
	d, st := newDaily(t, &fakeDB{path: filepath.Join(t.TempDir(), "geen.sqlite3")}, &now)
	if err := d.WriteToday(context.Background()); err == nil {
		t.Error("a missing database should be an error")
	}
	if settings, _ := st.Settings(context.Background()); settings[settingDay] != "" {
		t.Error("a failed summary should be tried again")
	}
}

func TestFormatDaysKeepsAMonth(t *testing.T) {
	var history []DayCount
	for i := range 40 {
		history = append(history, DayCount{Day: testNow.AddDate(0, 0, -40+i).Format(time.DateOnly), Bans: i})
	}
	got := parseDays(formatDays(DayCount{Day: "2026-12-20", Bans: 7}, history))
	if len(got) != keptDays || got[len(got)-1] != (DayCount{"2026-12-20", 7}) || got[0].Day != "2026-11-21" {
		t.Errorf("kept %d days, from %v to %v", len(got), got[0], got[len(got)-1])
	}
}

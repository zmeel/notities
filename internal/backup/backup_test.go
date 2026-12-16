package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

func TestDailyKeepsNewestCopies(t *testing.T) {
	ctx := context.Background()
	st, dir := openStore(t)
	day := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	daily := Daily{Store: st, Dir: filepath.Join(dir, "backups"), Keep: 2, Now: func() time.Time { return day }}
	for i := 0; i < 3; i++ {
		if err := daily.EnsureToday(ctx); err != nil {
			t.Fatal(err)
		}
		day = day.AddDate(0, 0, 1)
	}
	entries, _ := os.ReadDir(daily.Dir)
	if len(entries) != 2 || entries[0].Name() != "notities-2026-12-02.db" {
		t.Errorf("backups = %v, want the copies of 2 and 3 December", entries)
	}
}

func TestBackupIsAWorkingDatabase(t *testing.T) {
	ctx := context.Background()
	st, dir := openStore(t)
	if _, err := st.CreateNote(ctx, store.NoteInput{Content: "bewaren"}); err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(dir, "kopie.db")
	if err := st.Backup(ctx, copyPath); err != nil {
		t.Fatal(err)
	}
	copied, err := store.Open(ctx, copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	if notes, _ := copied.AllNotes(ctx); len(notes) != 1 {
		t.Errorf("copy has %d notes, want 1", len(notes))
	}
}

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(dir, "notities.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return st, dir
}

package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/files"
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

func TestBackupRemovesFilesNoCopyUses(t *testing.T) {
	ctx := context.Background()
	st, dir := openStore(t)
	fileStore := files.New(filepath.Join(dir, "files"))
	kept, _, _ := fileStore.Save(strings.NewReader("foto"))
	_, _, _ = fileStore.Save(strings.NewReader("weg"))
	noteID, _ := st.CreateNote(ctx, store.NoteInput{Content: "x"})
	_, _ = st.AddAttachment(ctx, store.Attachment{NoteID: noteID, Filename: "f", MimeType: "image/png", SHA256: kept})
	later := func() time.Time { return time.Now().Add(2 * time.Hour) }
	daily := Daily{Store: st, Files: fileStore, Dir: filepath.Join(dir, "backups"), Keep: 2, Now: later}
	if err := daily.EnsureToday(ctx); err != nil {
		t.Fatal(err)
	}
	if hashes, _ := fileStore.Hashes(); len(hashes) != 1 || hashes[0] != kept {
		t.Errorf("files left: %v, want only the used one", hashes)
	}
}

func TestLatestIsTheNewestCopy(t *testing.T) {
	dir := t.TempDir()
	if !Latest(dir).IsZero() {
		t.Error("an empty directory has a latest copy")
	}
	for _, day := range []string{"2026-12-14", "2026-12-15"} {
		if err := os.WriteFile(filepath.Join(dir, "notities-"+day+".db"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	newest := time.Date(2026, 12, 15, 3, 0, 0, 0, time.UTC)
	_ = os.Chtimes(filepath.Join(dir, "notities-2026-12-15.db"), newest, newest)
	if got := Latest(dir); !got.Equal(newest) {
		t.Errorf("latest = %v, want %v", got, newest)
	}
}

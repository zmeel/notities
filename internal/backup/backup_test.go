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

func TestBeforeUpdateKeepsItsFiles(t *testing.T) {
	st, dir := openStore(t)
	fileStore, copies := files.New(dir+"/files"), dir+"/backups"
	hash, _, _ := fileStore.Save(strings.NewReader("foto"))
	noteID, _ := st.CreateNote(t.Context(), store.NoteInput{Content: "x"})
	id, _ := st.AddAttachment(t.Context(), store.Attachment{NoteID: noteID, Filename: "f", SHA256: hash})
	for _, version := range []int{7, 19, 20, 20} {
		if err := BeforeUpdate(copies)(t.Context(), st, version); err != nil {
			t.Fatal(err)
		}
	}
	_ = st.DeleteAttachment(t.Context(), id)
	if err := (Daily{Store: st, Files: fileStore, Dir: copies, Keep: 1, Now: inTwoHours}).EnsureToday(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkUpdateCopies(t, copies)
	if hashes, _ := fileStore.Hashes(); len(hashes) != 1 {
		t.Errorf("files left: %v, want the one a copy uses", hashes)
	}
}

// inTwoHours is late enough to clean up files that are not used.
func inTwoHours() time.Time { return time.Now().Add(2 * time.Hour) }

func checkUpdateCopies(t *testing.T, dir string) {
	t.Helper()
	names, _ := filepath.Glob(filepath.Join(dir, "voor-*"))
	if len(names) != 2 || filepath.Base(names[0]) != "voor-update-0019.db" {
		t.Errorf("copies = %v, want those of 19 and 20", names)
	}
}

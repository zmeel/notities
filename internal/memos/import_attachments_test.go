package memos

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/store"
)

func TestImportAttachmentsLaterWhenFilesAreCopied(t *testing.T) {
	ctx, src, st := context.Background(), openSource(t), newStore(t)
	opts := Options{CreatorID: 1, Files: files.New(t.TempDir())}
	first, err := Import(ctx, src, st, opts)
	if err != nil || first.Attachments != 1 || first.SkippedAttachments != 2 {
		t.Fatalf("first import: %+v, err %v; want the database attachment only", first, err)
	}
	src.LocalDir = localMemosFolder(t)
	second, err := Import(ctx, src, st, opts)
	if err != nil || second.Attachments != 1 || second.SkippedAttachments != 1 || second.Imported != 0 {
		t.Fatalf("second import: %+v, err %v; want the local file", second, err)
	}
	expectAttachmentsOfSoup(t, st, "soep.png", "bon.pdf")
}

// localMemosFolder is a copy of the Memos data folder with one file.
func localMemosFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "assets"), 0o700)
	if err := os.WriteFile(filepath.Join(dir, "assets", "1700000400_bon.pdf"), []byte("%PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// expectAttachmentsOfSoup checks the attachments, which all belong to the
// soup memo: one of its own and one of its comment.
func expectAttachmentsOfSoup(t *testing.T, st *store.Store, names ...string) {
	t.Helper()
	list, err := st.AllAttachments(context.Background())
	if err != nil || len(list) != len(names) {
		t.Fatalf("attachments = %+v, err %v", list, err)
	}
	for i, a := range list {
		note, _ := st.Note(context.Background(), a.NoteID)
		if a.Filename != names[i] || note.SourceID != "m1" {
			t.Errorf("attachment %d: %s on memo %s", i, a.Filename, note.SourceID)
		}
	}
}

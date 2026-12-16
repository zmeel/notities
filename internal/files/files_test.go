package files

import (
	"io"
	"strings"
	"testing"
	"time"
)

func TestSaveKeepsEqualContentOnce(t *testing.T) {
	store := New(t.TempDir())
	first, size, err := store.Save(strings.NewReader("foto"))
	if err != nil || size != 4 {
		t.Fatalf("save: %v, size %d", err, size)
	}
	second, _, err := store.Save(strings.NewReader("foto"))
	if err != nil || second != first {
		t.Fatalf("second save: %v, hash %s want %s", err, second, first)
	}
	hashes, err := store.Hashes()
	if err != nil || len(hashes) != 1 {
		t.Fatalf("hashes = %v, %v; want one file", hashes, err)
	}
	expectContent(t, store, first, "foto")
}

func TestRemoveAndBadHashes(t *testing.T) {
	store := New(t.TempDir())
	hash, _, _ := store.Save(strings.NewReader("weg"))
	if err := store.Remove(hash); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(hash); err != nil {
		t.Errorf("removing twice: %v", err)
	}
	if _, err := store.Open("../../etc/passwd"); err != ErrBadHash {
		t.Errorf("open with a path: %v, want ErrBadHash", err)
	}
}

func TestHashesOfMissingFolder(t *testing.T) {
	hashes, err := New(t.TempDir() + "/nog-niet").Hashes()
	if err != nil || len(hashes) != 0 {
		t.Errorf("hashes = %v, %v", hashes, err)
	}
}

func expectContent(t *testing.T, store *Store, hash, want string) {
	t.Helper()
	file, err := store.Open(hash)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	got, _ := io.ReadAll(file)
	if string(got) != want {
		t.Errorf("content = %q, want %q", got, want)
	}
}

func TestRemoveUnusedKeepsUsedAndNewFiles(t *testing.T) {
	store := New(t.TempDir())
	used, _, _ := store.Save(strings.NewReader("gebruikt"))
	unused, _, _ := store.Save(strings.NewReader("weg"))
	if removed, _ := store.RemoveUnused(map[string]bool{}, time.Now().Add(-time.Hour)); removed != 0 {
		t.Fatalf("removed %d new files", removed)
	}
	removed, err := store.RemoveUnused(map[string]bool{used: true}, time.Now().Add(time.Minute))
	if err != nil || removed != 1 {
		t.Fatalf("removed %d, err %v; want 1", removed, err)
	}
	if hashes, _ := store.Hashes(); len(hashes) != 1 || hashes[0] != used {
		t.Errorf("left %v, want only %s (not %s)", hashes, used, unused)
	}
}

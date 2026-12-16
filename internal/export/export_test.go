package export

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/store"
)

func TestSafeName(t *testing.T) {
	cases := map[string]string{
		"Huis/Tuin: plan?": "Huis-Tuin- plan-",
		" ...":             "fallback",
		"Gewoon":           "Gewoon",
	}
	for in, want := range cases {
		if got := safeName(in, "fallback"); got != want {
			t.Errorf("safeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDocument(t *testing.T) {
	note := store.Note{Title: "Plan", Content: "tekst", Tags: []string{"huis/tuin"}, Archived: true}
	got := document(note)
	for _, want := range []string{"tags: [\"huis/tuin\"]\n", "archived: true\n", "---\n\n# Plan\n\ntekst"} {
		if !strings.Contains(got, want) {
			t.Errorf("document lacks %q:\n%s", want, got)
		}
	}
}

func TestWriteMakesFoldersPerTopic(t *testing.T) {
	st := storeWithNotes(t)
	files := exportedFiles(t, st)
	want := []string{"Huis/_onderwerp.md", "Huis/Tuin/Rozen.md", "Huis/Tuin/rozen (2).md", "Ongesorteerd/Los.md"}
	for _, name := range want {
		if _, ok := files[name]; !ok {
			t.Errorf("export lacks %s; has %v", name, files)
		}
	}
}

// storeWithNotes has two notes with the same title in Huis › Tuin and one
// unsorted note.
func storeWithNotes(t *testing.T) *store.Store {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	huis, _ := st.CreateTopic(ctx, 0, "Huis", "Alles over het huis")
	tuin, _ := st.CreateTopic(ctx, huis, "Tuin", "")
	for _, in := range []store.NoteInput{{TopicID: tuin, Content: "Rozen"}, {TopicID: tuin, Content: "rozen"}, {Content: "Los"}} {
		if _, err := st.CreateNote(ctx, in); err != nil {
			t.Fatal(err)
		}
	}
	return st
}

func exportedFiles(t *testing.T, st *store.Store) map[string]string {
	t.Helper()
	tree, _ := st.Tree(context.Background())
	notes, _ := st.AllNotes(context.Background())
	var buf bytes.Buffer
	if err := Write(&buf, tree, notes); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string)
	for _, file := range archive.File {
		files[file.Name] = readZipFile(file)
	}
	return files
}

func readZipFile(file *zip.File) string {
	rc, err := file.Open()
	if err != nil {
		return ""
	}
	defer rc.Close()
	content, _ := io.ReadAll(rc)
	return string(content)
}

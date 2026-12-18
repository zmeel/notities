package export

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	return writeArchive(t, Archive{Tree: tree, Notes: notes})
}

// writeArchive exports and returns the content of every file by name.
func writeArchive(t *testing.T, a Archive) map[string]string {
	t.Helper()
	var buf bytes.Buffer
	if err := Write(&buf, a); err != nil {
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

func TestAttachmentsGoNextToTheirNote(t *testing.T) {
	note := store.Note{ID: 1, Content: "Kijk: ![roos](/files/7/roos.jpg)"}
	attachments := []store.Attachment{
		{ID: 7, NoteID: 1, Filename: "roos.jpg", SHA256: "a"},
		{ID: 8, NoteID: 1, Filename: "bon 1.pdf", SHA256: "b"},
		{ID: 9, NoteID: 1, Filename: "kwijt.txt", SHA256: "weg"},
	}
	files := writeArchive(t, Archive{Tree: &store.Tree{}, Notes: []store.Note{note}, Attachments: attachments, Open: openTestFile})
	text := files["Ongesorteerd/Kijk- roos.md"]
	if !strings.Contains(text, "![roos](bijlagen/roos.jpg)") || !strings.Contains(text, "- [bon 1.pdf](bijlagen/bon%201.pdf)") {
		t.Errorf("note text: %q (files %v)", text, files)
	}
	if files["Ongesorteerd/bijlagen/roos.jpg"] != "inhoud a" || files["Ongesorteerd/bijlagen/bon 1.pdf"] != "inhoud b" {
		t.Errorf("attachment files: %v", files)
	}
}

// openTestFile pretends the file "weg" was lost.
func openTestFile(hash string) (io.ReadCloser, error) {
	if hash == "weg" {
		return nil, fs.ErrNotExist
	}
	return io.NopCloser(strings.NewReader("inhoud " + hash)), nil
}

func TestLinkedPhotosAreCopied(t *testing.T) {
	note := store.Note{ID: 1, Content: "# Reis\n![IMG 1](/photos/Reis%202023/IMG%201.HEIC)\n" +
		"![nog eens](/photos/Reis%202023/IMG%201.HEIC)\n![kwijt](/photos/weg.jpg)"}
	files := writeArchive(t, Archive{Tree: &store.Tree{}, Notes: []store.Note{note}, Open: openTestFile,
		OpenPhoto: openTestPhoto})
	text := files["Ongesorteerd/Reis.md"]
	if strings.Count(text, "](bijlagen/IMG%201.HEIC)") != 2 || !strings.Contains(text, "![kwijt](/photos/weg.jpg)") {
		t.Errorf("note text: %q", text)
	}
	if files["Ongesorteerd/bijlagen/IMG 1.HEIC"] != "foto Reis 2023/IMG 1.HEIC" || len(files) != 2 {
		t.Errorf("files: %v", files)
	}
}

// openTestPhoto pretends the photo "weg.jpg" was moved.
func openTestPhoto(p string) (io.ReadCloser, time.Time, error) {
	if p == "weg.jpg" {
		return nil, time.Time{}, fs.ErrNotExist
	}
	return io.NopCloser(strings.NewReader("foto " + p)), time.Unix(1_700_000_000, 0), nil
}

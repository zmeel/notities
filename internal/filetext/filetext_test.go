package filetext

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/store"
)

// TestMain is also the process that reads one file.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == Command {
		if err := Serve(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

const helvetica = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>"

// makePDF writes a PDF with one page per text, which is what draws it.
func makePDF(font string, pages ...string) string {
	var kids []string
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", "", font}
	for _, page := range pages {
		n := len(objects) + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", n))
		objects = append(objects, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Contents %d 0 R /Resources << /Font << /F 3 0 R >> >> >>", n+1),
			fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(page), page))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))
	return joinObjects(objects)
}

func joinObjects(objects []string) string {
	var b, table strings.Builder
	b.WriteString("%PDF-2.0\n")
	for i, object := range objects {
		fmt.Fprintf(&table, "%010d 00000 n \n", b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	start := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n%strailer << /Size %[1]d /Root 1 0 R >>\nstartxref\n%[3]d\n%%%%EOF\n",
		len(objects)+1, table.String(), start)
	return b.String()
}

// makeZip writes a document with one part.
func makeZip(t *testing.T, name, content string) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	part, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(part, content)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// read writes a file and reads it the way the app does, as "1:text 2:text".
func read(t *testing.T, name, content string) (string, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	pages, err := Read(t.Context(), file, name)
	texts := make([]string, len(pages))
	for i, page := range pages {
		texts[i] = fmt.Sprintf("%d:%s", page.Number, page.Text)
	}
	return strings.Join(texts, " "), err
}

func TestReadPDF(t *testing.T) {
	for name, test := range map[string][2]string{
		"spaces as jumps": {"BT /F 12 Tf 72 700 Td [(Gar)-10(antie)-333(op)-333(de)-333(w)20(asmachine)] TJ ET", "1:Garantie op de wasmachine"},
		"lines":           {"BT /F 12 Tf 14 TL 72 700 Td (twee) Tj T* (regels) Tj (, een) ' ET", "1:twee regels , een"},
		"columns":         {"BT /F 12 Tf 72 700 Td (links) Tj 200 0 Td (rechts) Tj ET", "1:links rechts"},
		"accents":         {"BT /F 12 Tf (ge\\357nstalleerd) Tj ET", "1:geïnstalleerd"},
		"nothing":         {"0 0 10 10 re f", ""},
		"damage":          {"BT /F 12 Tf (begin) Tj Q Q /X Do ) Tj", "1:begin"},
	} {
		if got, err := read(t, "a.pdf", makePDF(helvetica, test[0])); err != nil || got != test[1] {
			t.Errorf("%s: %q, %v; want %q", name, got, err, test[1])
		}
	}
	got, err := read(t, "a.PDF", makePDF(helvetica, "BT /F 9 Tf (een) Tj ET", "", "BT /F 9 Tf (drie) Tj ET")+"\x00 rubbish")
	if err != nil || got != "1:een 3:drie" {
		t.Errorf("pages: %q, %v", got, err)
	}
}

func TestReadChangedPDF(t *testing.T) {
	whole := makePDF(helvetica, "BT /F 9 Tf (origineel) Tj ET")
	if got, err := read(t, "a.pdf", whole+"9 0 obj\nrubbish\nstartxref\n7\n%%EOF\n"); err != nil || got != "1:origineel" {
		t.Errorf("with a bad change: %q, %v", got, err)
	}
	if got, err := read(t, "a.pdf", whole[:200]); err == nil {
		t.Errorf("half a file gave %q", got)
	}
}

const (
	docx = `<w:document xmlns:w="w"><w:p><w:r><w:t>Lekkende kr</w:t></w:r><w:r><w:t>aan</w:t></w:r></w:p>` +
		`<w:p><w:del><w:r><w:delText>weg</w:delText></w:r></w:del><w:r><w:t>keuken</w:t></w:r></w:p></w:document>`
	odt = `<o:body xmlns:o="o" xmlns:t="t"><t:h>Notulen</t:h><t:p>de <t:span>speel</t:span>tuin</t:p></o:body>`
)

func TestReadDocuments(t *testing.T) {
	for name, test := range map[string][2]string{
		"a.docx": {makeZip(t, "word/document.xml", docx), "0:Lekkende kraan keuken"},
		"a.odt":  {makeZip(t, "content.xml", odt), "0:Notulen de speeltuin"},
		"a.txt":  {"twee\r\nregels", "0:twee regels"},
		"a.csv":  {"caf\xe9;1", "0:café;1"},
		"b.txt":  {"", ""},
	} {
		if got, err := read(t, name, test[0]); err != nil || got != test[1] {
			t.Errorf("%s: %q, %v; want %q", name, got, err, test[1])
		}
	}
	for name, content := range map[string]string{"a.docx": "no zip", "a.txt": "\x00\x01", "a.xlsx": "x"} {
		if got, err := read(t, name, content); err == nil {
			t.Errorf("%s gave %q", name, got)
		}
	}
}

func TestIndexer(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(t.Context(), filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	note, _ := st.CreateNote(t.Context(), store.NoteInput{Content: "Badkamer"})
	stored := files.New(dir)
	for name, content := range map[string]string{"offerte.pdf": makePDF(helvetica, "BT /F 9 Tf (kraan) Tj ET"), "kapot.pdf": "%PDF", "x.zip": "zip"} {
		hash, size, _ := stored.Save(strings.NewReader(content))
		_, _ = st.AddAttachment(t.Context(), store.Attachment{NoteID: note, Filename: name, SHA256: hash, Size: size})
	}
	if err := (Indexer{Store: st, Files: stored}).Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkIndexed(t, st)
}

func checkIndexed(t *testing.T, st *store.Store) {
	t.Helper()
	found, err := st.SearchFiles(context.Background(), "kraan", 0, 10)
	if err != nil || len(found) != 1 || found[0].Filename != "offerte.pdf" || found[0].Page != 1 {
		t.Errorf("found %+v, %v", found, err)
	}
	unread, err := st.UnreadFiles(context.Background())
	if err != nil || len(unread) != 1 || unread[0].Filename != "x.zip" { // the damaged one is not tried again
		t.Errorf("not read yet: %+v, %v", unread, err)
	}
}

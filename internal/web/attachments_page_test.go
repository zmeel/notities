package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// addFiles gives a note n PDF files, the last one the newest.
func (a *testApp) addFiles(noteID int64, n int) {
	a.t.Helper()
	for i := range n {
		file := store.Attachment{NoteID: noteID, Filename: fmt.Sprintf("bon%d.pdf", i), MimeType: "application/pdf",
			SHA256: fmt.Sprintf("%064d", i+1000), CreatedAt: time.Unix(int64(1_700_000_000+i), 0)}
		if _, err := a.store.AddAttachment(a.t.Context(), file); err != nil {
			a.t.Fatal(err)
		}
	}
}

func TestAttachmentsPageListsFilesNewestFirst(t *testing.T) {
	app := loggedIn(t)
	note := app.note(0, "# Bonnen\nVan de keuken")
	app.addFiles(note, filesPerPage+3)
	app.addImages(note, 2)
	status, body := app.get("/attachments")
	expectPage(t, status, body, http.StatusOK, fmt.Sprintf("%d bijlagen uit je notities", filesPerPage+3),
		`PDF · `, `bij <a href="/notes/1">Bonnen</a>`, fmt.Sprintf(`href="/attachments/%d/move">Verplaatsen</a>`, filesPerPage+3),
		fmt.Sprintf(`href="/attachments?count=%d#bijlage-%d">Meer bijlagen`, 2*filesPerPage, filesPerPage),
		`<a href="/attachments" aria-current="page">Bijlagen</a>`)
	expectInOrder(t, body, fmt.Sprintf("bon%d.pdf", filesPerPage+2), fmt.Sprintf("bon%d.pdf", filesPerPage+1))
	if strings.Contains(body, "foto0.jpg") || strings.Count(body, `class="file-list-name"`) != filesPerPage {
		t.Error("the page shows images, or not one page of files")
	}
	_, body = app.get(fmt.Sprintf("/attachments?count=%d", 2*filesPerPage))
	if strings.Count(body, `class="file-list-name"`) != filesPerPage+3 || strings.Contains(body, "Meer bijlagen") {
		t.Error("the second page does not show all files, or still offers more")
	}
}

func TestAttachmentsPageWithoutFiles(t *testing.T) {
	_, body := loggedIn(t).get("/attachments")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Er zijn nog geen bijlagen, behalve")
}

func TestFileKind(t *testing.T) {
	for name, want := range map[string]string{"bon.pdf": "PDF", "brief.docx": "DOCX", "LEESMIJ": "Bestand", "x.verylongext": "Bestand"} {
		if got := fileKind(store.Attachment{Filename: name}); got != want {
			t.Errorf("fileKind(%q) = %q, want %q", name, got, want)
		}
	}
}

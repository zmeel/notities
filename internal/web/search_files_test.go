package web

import (
	"net/http"
	"testing"

	"github.com/zmeel/notities/internal/store"
)

func TestSearchShowsAttachments(t *testing.T) {
	app := loggedIn(t)
	note := app.note(0, "Verbouwing")
	_, err := app.store.AddAttachment(t.Context(), store.Attachment{NoteID: note, Filename: "Offerte <b>.pdf", MimeType: "application/pdf", SHA256: "a"})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.store.SaveFileText(t.Context(), "a", []store.FilePage{{Number: 3, Text: "Eén kraan <i> met thermostaat"}}); err != nil {
		t.Fatal(err)
	}
	status, body := app.get("/search?q=kraan")
	expectPage(t, status, body, http.StatusOK, "Bijlagen", "Offerte &lt;b&gt;.pdf", ".pdf#page=3", "<mark>kraan</mark> &lt;i&gt;",
		"PDF, bladzijde 3", "Verbouwing", "Bekijk de bijlagen hierboven")
	status, body = app.get("/search?q=offerte&quick=1")
	expectPage(t, status, body, http.StatusOK, "quick-item", "bijlage bij Verbouwing")
}

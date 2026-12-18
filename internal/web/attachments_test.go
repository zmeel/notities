package web

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// pngHeader is enough of a PNG file for content sniffing.
var pngHeader = []byte("\x89PNG\r\n\x1a\n0000IHDR")

type upload struct {
	name    string
	content []byte
}

// postNote sends the note form with files, like the browser does.
func (a *testApp) postNote(path string, fields map[string]string, files ...upload) (int, string) {
	a.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for name, value := range fields {
		_ = form.WriteField(name, value)
	}
	for _, file := range files {
		part, _ := form.CreateFormFile("files", file.name)
		_, _ = part.Write(file.content)
	}
	_ = form.Close()
	req, err := http.NewRequest(http.MethodPost, a.url+path, &body)
	if err == nil {
		req.Header.Set("Content-Type", form.FormDataContentType())
	}
	return a.do(req, err)
}

func TestUploadReplacesPlaceholder(t *testing.T) {
	app := loggedIn(t)
	fields := map[string]string{"title": "Tuin", "content": "Voor:\n![voor](bijlage:voor%20%281%29.png)\nEinde"}
	status, body := app.postNote("/notes", fields, upload{"voor (1).png", pngHeader}, upload{"lijst.txt", []byte("hark")})
	expectPage(t, status, body, http.StatusOK, `<img src="/files/1/voor%20%281%29.png"`,
		"Bijlagen", "lijst.txt", `href="/files/2/lijst.txt"`, "1 afbeelding staat in de tekst")
	note, _ := app.store.Note(t.Context(), 1)
	want := "Voor:\n![voor](/files/1/voor%20%281%29.png)\nEinde\n\n[lijst.txt](/files/2/lijst.txt)"
	if note.Content != want {
		t.Errorf("content = %q, want %q", note.Content, want)
	}
}

func TestAttachmentHeadersAreSafe(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Bestanden")
	app.postNote(fmt.Sprintf("/notes/%d/attachments", id), nil,
		upload{"foto.png", pngHeader}, upload{"pagina.html", []byte("<script>alert(1)</script>")})
	for path, want := range map[string]string{"/files/1/foto.png": "inline", "/files/2/x": "attachment"} {
		resp, err := app.client.Get(app.url + path)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		h := resp.Header
		if !strings.HasPrefix(h.Get("Content-Disposition"), want) || h.Get("X-Content-Type-Options") != "nosniff" ||
			!strings.HasPrefix(h.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("%s: headers %v", path, h)
		}
	}
}

func TestDeleteAttachmentRemovesLink(t *testing.T) {
	app := loggedIn(t)
	fields := map[string]string{"content": "Kijk:"}
	app.postNote("/notes", fields, upload{"foto.png", pngHeader})
	status, body := app.post("/files/1/delete", nil)
	expectPage(t, status, body, http.StatusOK, "Bijlage “foto.png” is verwijderd.")
	if note, _ := app.store.Note(t.Context(), 1); note.Content != "Kijk:" {
		t.Errorf("content = %q", note.Content)
	}
}

func TestTooLargeUploadSavesNothing(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Blijft staan")
	big := upload{"groot.bin", make([]byte, 11<<20)}
	status, body := app.postNote(fmt.Sprintf("/notes/%d", id), map[string]string{"content": "weg?"}, big)
	expectPage(t, status, body, http.StatusRequestEntityTooLarge, "te groot")
	if note, _ := app.store.Note(t.Context(), id); note.Content != "Blijft staan" {
		t.Errorf("content = %q", note.Content)
	}
}

func TestCleanFilename(t *testing.T) {
	for in, want := range map[string]string{`C:\Users\foto.jpg`: "foto.jpg", "../../x": "x", "": "bestand", "a\x00b": "ab"} {
		if got := cleanFilename(in); got != want {
			t.Errorf("cleanFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPDFAttachmentsGetNoPolicy(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Bestanden")
	app.postNote(fmt.Sprintf("/notes/%d/attachments", id), nil, upload{"brief.pdf", []byte("%PDF-1.4\n%%EOF")})
	resp, err := app.client.Get(app.url + "/files/1/brief.pdf")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.Header.Get("Content-Type") != "application/pdf" || resp.Header.Get("Content-Security-Policy") != "" {
		t.Errorf("headers %v", resp.Header)
	}
}

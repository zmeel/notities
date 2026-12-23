package web

import (
	"net/http"
	"net/url"
	"testing"
)

func TestNoteInColumns(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "# Krant\n\nTekst")
	status, body := app.post(noteURL(id), url.Values{"content": {"# Krant\n\nTekst"}, "columns": {"3"}})
	expectPage(t, status, body, http.StatusOK, `class="markdown columns-3"`)
	_, body = app.get(noteURL(id) + "/edit")
	expectPage(t, http.StatusOK, body, http.StatusOK, `<option value="3" selected>3 kolommen</option>`)
	app.post(noteURL(id), url.Values{"content": {"# Krant\n\nTekst"}, "columns": {"9"}})
	if note, _ := app.store.Note(t.Context(), id); note.Columns != 1 {
		t.Errorf("columns = %d after a wrong value, want 1", note.Columns)
	}
}

func TestNewNoteInColumns(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/notes", url.Values{"content": {"# Twee\n\nTekst"}, "columns": {"2"}})
	expectPage(t, status, body, http.StatusOK, `class="markdown columns-2"`)
}

func TestNoteOverridesLook(t *testing.T) {
	app := loggedIn(t)
	app.post("/settings", url.Values{"preview": {"3"}, "page": {"narrow"}, "note": {"reading"}})
	id := app.note(0, "# Groot\n\nTekst")
	_, body := app.get(noteURL(id) + "/edit")
	expectPage(t, http.StatusOK, body, http.StatusOK, `<option value="" selected>Standaard (Leesbreedte)</option>`)
	form := url.Values{"content": {"# Groot\n\nTekst"}, "look-size": {"larger"}, "look-note": {"full"}, "look-leading": {"bogus"},
		"look-images": {"large"}}
	status, body := app.post(noteURL(id), form)
	expectPage(t, status, body, http.StatusOK, `class="style-standard leading-normal size-larger page-full note-full images-large"`)
	if note, _ := app.store.Note(t.Context(), id); note.Look != "size=larger note=full images=large" {
		t.Errorf("look = %q", note.Look)
	}
	_, body = app.get(noteURL(id) + "/edit")
	expectPage(t, http.StatusOK, body, http.StatusOK, `<details class="note-look" open>`, `<option value="larger" selected>`)
	_, body = app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-standard leading-normal size-normal page-narrow note-reading images-normal"`)
}

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestNoteInColumns(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "# Krant\n\nTekst")
	status, body := app.post(noteURL(id)+"/look", url.Values{"columns": {"3"}})
	expectPage(t, status, body, http.StatusOK, `class="markdown columns-3"`, `<option value="3" selected>3 kolommen</option>`)
	app.post(noteURL(id)+"/look", url.Values{"columns": {"9"}})
	if note, _ := app.store.Note(t.Context(), id); note.Columns != 1 {
		t.Errorf("columns = %d after a wrong value, want 1", note.Columns)
	}
}

func TestSavingTextKeepsLook(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "# Krant\n\nTekst")
	app.post(noteURL(id)+"/look", url.Values{"columns": {"2"}, "look-size": {"large"}})
	app.post(noteURL(id), url.Values{"content": {"# Krant\n\nNieuwe tekst"}})
	note, _ := app.store.Note(t.Context(), id)
	if note.Columns != 2 || note.Look != "size=large" {
		t.Errorf("columns %d, look %q", note.Columns, note.Look)
	}
	_, body := app.get(noteURL(id) + "/edit")
	if strings.Contains(body, `name="columns"`) || strings.Contains(body, `name="look-size"`) {
		t.Error("the editor still has the look")
	}
}

func TestNoteOverridesLook(t *testing.T) {
	app := loggedIn(t)
	app.post("/settings", url.Values{"preview": {"3"}, "page": {"narrow"}, "note": {"reading"}})
	id := app.note(0, "# Groot\n\nTekst")
	_, body := app.get(noteURL(id))
	expectPage(t, http.StatusOK, body, http.StatusOK, `<option value="" selected>Standaard (Leesbreedte)</option>`)
	form := url.Values{"look-size": {"larger"}, "look-note": {"full"}, "look-leading": {"bogus"}, "look-images": {"large"}}
	const classes = `style-standard leading-normal size-larger page-full note-full images-large`
	status, body := app.post(noteURL(id)+"/look", form)
	expectPage(t, status, body, http.StatusOK, `class="`+classes+`"`, `<option value="larger" selected>`)
	if note, _ := app.store.Note(t.Context(), id); note.Look != "size=larger note=full images=large" {
		t.Errorf("look = %q", note.Look)
	}
	if _, body = app.post(noteURL(id)+"/look", withValue(form, "live", "1")); body != classes {
		t.Errorf("live answer = %q", body)
	}
	_, body = app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-standard leading-normal size-normal page-narrow note-reading images-normal"`)
}

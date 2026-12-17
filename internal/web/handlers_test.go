package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

func TestEmptyHomeOffersImport(t *testing.T) {
	status, body := loggedIn(t).get("/")
	expectPage(t, status, body, http.StatusOK, "Er zijn nog geen notities.", `href="/import"`)
}

func TestCreateTopicAndSubtopic(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/topics", url.Values{"name": {"Huis"}})
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Huis</h1>`, "Subonderwerp")
	status, body = app.post("/topics", url.Values{"name": {"Tuin"}, "parent": {"1"}})
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Tuin</h1>`, `href="/topics/1">Huis</a>`)
}

func TestDuplicateTopicNameShowsError(t *testing.T) {
	app := loggedIn(t)
	app.topic(0, "Huis")
	status, body := app.post("/topics", url.Values{"name": {"huis"}})
	expectPage(t, status, body, http.StatusOK, `class="error"`)
}

func TestDeleteTopicGoesToParent(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	tuin := app.topic(huis, "Tuin")
	status, body := app.post(fmt.Sprintf("/topics/%d/delete", tuin), nil)
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Huis</h1>`, "is verwijderd")
}

func TestUnknownPagesAreNotFound(t *testing.T) {
	app := loggedIn(t)
	for _, path := range []string{"/topics/99", "/notes/99", "/notes/abc", "/bestaat-niet"} {
		status, _ := app.get(path)
		if status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, status)
		}
	}
}

func TestCreateAndEditNote(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	form := url.Values{"topic": {fmt.Sprint(huis)}, "content": {"# Dakgoot\nSchoonmaken in **mei** #klus"}}
	status, body := app.post("/notes", form)
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Dakgoot</h1>`, "<strong>mei</strong>", "#klus")
	form.Set("content", "# Dakgoot\nSchoonmaken in juni")
	status, body = app.post("/notes/1", form)
	expectPage(t, status, body, http.StatusOK, "Schoonmaken in juni")
}

func TestNoteRawHTMLIsNotRendered(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Hallo <script>alert(1)</script>")
	status, body := app.get(fmt.Sprintf("/notes/%d", id))
	expectPage(t, status, body, http.StatusOK, "Hallo")
	if containsAll(body, "<script>alert(1)") {
		t.Error("raw HTML from a note ended up in the page")
	}
}

func TestToggleTask(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "- [ ] melk\n- [ ] brood")
	status, _ := app.post(fmt.Sprintf("/notes/%d/task", id), url.Values{"index": {"1"}})
	if status != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", status)
	}
	note, _ := app.store.Note(context.Background(), id)
	if note.Content != "- [ ] melk\n- [x] brood" {
		t.Errorf("content = %q", note.Content)
	}
	status, _ = app.post(fmt.Sprintf("/notes/%d/task", id), url.Values{"index": {"5"}})
	if status != http.StatusConflict {
		t.Errorf("unknown task: status = %d, want 409", status)
	}
}

func TestPinAndArchiveNote(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Belangrijk")
	_, body := app.post(fmt.Sprintf("/notes/%d/pin", id), url.Values{"value": {"1"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Losmaken")
	_, body = app.post(fmt.Sprintf("/notes/%d/archive", id), url.Values{"value": {"1"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Uit archief halen", "Gearchiveerd.", "Ongedaan maken")
	_, body = app.post(fmt.Sprintf("/notes/%d/archive", id), url.Values{"value": {"0"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "uit het archief gehaald", "Archiveren")
}

func TestDeleteNote(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Weg ermee")
	app.post(fmt.Sprintf("/notes/%d/delete", id), nil)
	if status, _ := app.get(fmt.Sprintf("/notes/%d", id)); status != http.StatusNotFound {
		t.Errorf("deleted note: status = %d, want 404", status)
	}
}

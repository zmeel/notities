package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// twoNotes makes the notes 1 and 2.
func twoNotes(t *testing.T) *testApp {
	app := loggedIn(t)
	topic := app.topic(0, "Reizen")
	app.note(topic, "# Weekend\n- [ ] Boot reserveren")
	app.note(topic, "# Paklijst\n- [ ] Regenjas")
	return app
}

func TestChooseNoteBeside(t *testing.T) {
	app := twoNotes(t)
	_, body := app.get("/notes/1")
	expectPage(t, http.StatusOK, body, http.StatusOK, `href="/notes/1/beside"`)
	status, body := app.get("/notes/1/beside")
	expectPage(t, status, body, http.StatusOK, `href="/notes/1/beside/2">Paklijst</a>`, "Laatst bewerkt")
	if strings.Contains(body, "/notes/1/beside/1") {
		t.Error("the page offers the note itself")
	}
	_, body = app.get("/notes/1/beside?q=regenjas")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Gevonden", `href="/notes/1/beside/2"`)
	_, body = app.get("/notes/1/beside?q=onbekend")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Geen andere notities gevonden met “onbekend”.")
}

func TestNotesBesideEachOther(t *testing.T) {
	app := twoNotes(t)
	status, body := app.get("/notes/1/beside/2")
	expectPage(t, status, body, http.StatusOK, "Weekend en Paklijst", "Boot reserveren", "Regenjas",
		`data-task-url="/notes/1/task"`, `data-task-url="/notes/2/task"`,
		`href="/notes/1/beside/2?edit=2#notitie-2"`, `href="/notes/2" aria-label="Weekend sluiten"`,
		`href="/notes/1" aria-label="Paklijst sluiten"`)
	if strings.Contains(body, "<textarea") {
		t.Error("the editor is open without asking")
	}
}

func TestEditNoteBesideAnother(t *testing.T) {
	app := twoNotes(t)
	_, body := app.get("/notes/1/beside/2?edit=2")
	expectPage(t, http.StatusOK, body, http.StatusOK, `action="/notes/2"`, `data-task-url="/notes/1/task"`,
		`<input type="hidden" name="back" value="/notes/1/beside/2#notitie-2">`,
		`<a href="/notes/1/beside/2#notitie-2" data-cancel-edit>`)
	if n := strings.Count(body, "data-note-editor"); n != 1 {
		t.Errorf("%d editors, want 1", n)
	}
	back := "/notes/1/beside/2#notitie-2"
	_, body = app.post("/notes/2", url.Values{"content": {"# Paklijst\nVerrekijker"}, "back": {back}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Opgeslagen.", "Verrekijker", "Boot reserveren", `class="beside"`)
}

func TestSavingIgnoresAddressElsewhere(t *testing.T) {
	app := twoNotes(t)
	_, body := app.post("/notes/2", url.Values{"content": {"# Paklijst\nBoek"}, "back": {"//elders.example/"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Opgeslagen.", `<h1 class="page-title">Paklijst</h1>`)
}

func TestNotesThatCannotBeBeside(t *testing.T) {
	app := twoNotes(t)
	links, err := app.store.CreateLinkNote(t.Context(), 0, "Links")
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(links, 10)
	for _, path := range []string{"/notes/1/beside/99", "/notes/99/beside/1", "/notes/1/beside/x", "/notes/1/beside/" + id,
		"/notes/" + id + "/beside/1", "/notes/" + id + "/beside", "/notes/99/beside"} {
		if status, _ := app.get(path); status != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, status)
		}
	}
	_, body := app.get("/notes/" + id)
	if strings.Contains(body, "/beside") {
		t.Error("a link note offers to open another note beside it")
	}
	_, body = app.get("/notes/1/beside/1")
	expectPage(t, http.StatusOK, body, http.StatusOK, `<h1 class="page-title">Weekend</h1>`)
}

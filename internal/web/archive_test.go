package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestArchivePageListsArchivedNotes(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	old := app.note(huis, "# Oude verzekering\nOpgezegd in 2024.")
	app.note(huis, "# Nog actueel\nBlijft staan.")
	_ = app.store.SetArchived(t.Context(), old, true)
	status, body := app.get("/archive")
	expectPage(t, status, body, http.StatusOK, "<h1 class=\"page-title\">Archief</h1>",
		"Oude verzekering</a>", "Huis", `action="/notes/restore"`, "Uit archief halen",
		`Archief <span class="count">1</span>`)
	if strings.Contains(body, "Nog actueel") {
		t.Error("the archive lists a note that is not archived")
	}
}

func TestEmptyArchive(t *testing.T) {
	_, body := loggedIn(t).get("/archive")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Het archief is leeg.")
	if strings.Contains(body, `Archief <span class="count">`) {
		t.Error("the sidebar shows a count for an empty archive")
	}
}

func TestRestoreNotesFromArchive(t *testing.T) {
	app := loggedIn(t)
	first, second := app.note(0, "Eerste"), app.note(0, "Tweede")
	for _, id := range []int64{first, second} {
		_ = app.store.SetArchived(t.Context(), id, true)
	}
	form := url.Values{"id": {strconv.FormatInt(first, 10), strconv.FormatInt(second, 10)}}
	status, body := app.post("/notes/restore", form)
	expectPage(t, status, body, http.StatusOK, "2 notities uit het archief gehaald.", "Het archief is leeg.")
	status, body = app.post("/notes/restore", url.Values{})
	expectPage(t, status, body, http.StatusOK, "Selecteer eerst een of meer notities.")
}

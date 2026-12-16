package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func containsAll(body string, texts ...string) bool {
	for _, text := range texts {
		if !strings.Contains(body, text) {
			return false
		}
	}
	return true
}

func TestUnsortedFiltersOnTag(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Tomatensoep #recepten")
	app.note(0, "Dakgoot #huis")
	status, body := app.get("/unsorted?tag=recepten")
	expectPage(t, status, body, http.StatusOK, "Tomatensoep", "Met tag #recepten")
	if strings.Contains(body, "Dakgoot</a>") {
		t.Error("note with another tag is shown")
	}
}

func TestMoveSeveralNotes(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	a, b := app.note(0, "Dakgoot"), app.note(0, "Schuur")
	form := url.Values{"id": {fmt.Sprint(a), fmt.Sprint(b)}, "target": {fmt.Sprint(huis)}, "back": {"/unsorted"}}
	status, body := app.post("/notes/move", form)
	expectPage(t, status, body, http.StatusOK, "2 notities verplaatst naar Huis.", "Geen notities.")
}

func TestMoveToNewTopicPath(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Rozen snoeien")
	form := url.Values{"id": {fmt.Sprint(id)}, "new_topic": {"Huis/Tuin"}, "back": {"/unsorted"}}
	_, body := app.post("/notes/move", form)
	expectPage(t, http.StatusOK, body, http.StatusOK, "1 notitie verplaatst naar Huis › Tuin.")
}

func TestMoveNeedsSelectionAndTarget(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Iets")
	_, body := app.post("/notes/move", url.Values{"back": {"/unsorted"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Selecteer eerst")
	_, body = app.post("/notes/move", url.Values{"id": {fmt.Sprint(id)}, "back": {"/unsorted"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, "Kies eerst waar")
}

func TestMoveIgnoresForeignBackURL(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Iets")
	form := url.Values{"id": {fmt.Sprint(id)}, "target": {"0"}, "back": {"https://evil.example/"}}
	_, body := app.post("/notes/move", form)
	expectPage(t, http.StatusOK, body, http.StatusOK, "Welkom bij je notities")
}

func TestSearch(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Fietsband plakken")
	app.note(0, "Tomatensoep")
	status, body := app.get("/search?q=fiets")
	expectPage(t, status, body, http.StatusOK, "<mark>Fietsband</mark>", "1 resultaat")
	status, body = app.get("/search?q=fiets&partial=1")
	expectPage(t, status, body, http.StatusOK, "<mark>Fietsband</mark>")
	if strings.Contains(body, "<html") {
		t.Error("partial search returned a whole page")
	}
}

func TestSearchWithinTopic(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.note(huis, "Lamp vervangen")
	app.note(0, "Lamp kopen")
	_, body := app.get(fmt.Sprintf("/search?q=lamp&topic=%d", huis))
	expectPage(t, http.StatusOK, body, http.StatusOK, "vervangen")
	if strings.Contains(body, "kopen") {
		t.Error("search within a topic found a note outside it")
	}
}

package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func TestTopicPageShowsSubtopicPanels(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	klussen := app.topic(huis, "Klussen")
	app.topic(klussen, "Badkamer")
	app.note(klussen, "# Dakgoot\nSchoonmaken voor de winter.")
	app.topic(huis, "Tuin")
	status, body := app.get(fmt.Sprintf("/topics/%d", huis))
	expectPage(t, status, body, http.StatusOK,
		`class="panel panel-mint"`, `>Klussen</a> <span class="count">1</span>`, "Dakgoot</a>",
		"Subonderwerp:", ">Badkamer</a> (0)", "Naar Klussen →",
		`class="panel panel-beige"`, "Nog geen notities.",
		"Geen notities direct in Huis")
	if strings.Contains(body, "Schoonmaken voor de winter") {
		t.Error("a subtopic panel shows the text of its notes")
	}
}

func TestTopicPageShowsNotesAsCards(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.topic(huis, "Tuin")
	app.note(huis, "# Sleutels\nReservesleutel ligt bij [de buren](https://example.nl).\n\n|Wie|Waar|\n|-|-|\n|Jan|nr. 12|")
	_, body := app.get(fmt.Sprintf("/topics/%d", huis))
	expectPage(t, http.StatusOK, body, http.StatusOK,
		"<h2>Notities in Huis</h2>", `class="note-card"`, "Sleutels</a>",
		`<div class="markdown note-preview"><p>Reservesleutel ligt bij <span class="link">de buren</span>.</p>`, "<td>Jan</td>")
	expectInOrder(t, body, `class="note-cards"`, `class="move-bar"`)
}

func TestTopicPageWithoutNotes(t *testing.T) {
	app := loggedIn(t)
	leeg := app.topic(0, "Leeg")
	_, body := app.get(fmt.Sprintf("/topics/%d", leeg))
	expectPage(t, http.StatusOK, body, http.StatusOK, "<h2>Notities</h2>", "Nog geen notities.")
	if strings.Contains(body, "Subonderwerpen") || strings.Contains(body, "move-bar") {
		t.Error("an empty topic shows subtopics or move controls")
	}
}

func TestTopicFormSuggestsLinks(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	for _, path := range []string{"/topics/new", fmt.Sprintf("/topics/%d/edit", huis)} {
		_, body := app.get(path)
		expectPage(t, http.StatusOK, body, http.StatusOK, "data-link-suggestions", "data-link-editor")
	}
}

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPropertiesBelowTheTitle(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	tuin := app.topic(huis, "Tuin")
	id := app.note(tuin, "# Snoeien\nIn maart. #tuinwerk")
	_, body := app.get(noteURL(id))
	expectInOrder(t, body, `class="page-title"`, `<details class="properties">`, "Huis › Tuin", `id="move-target"`,
		`href="/search?q=%23tuinwerk"`, `title="Geschiedenis bekijken"`, "Bijlage toevoegen", noteURL(id)+`/delete"`, "In maart.")
	if strings.Count(body, "Verplaatsen</button>") != 1 {
		t.Error("the note can be moved in more than one place")
	}
}

func TestDeletingAsksFirst(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Belangrijk")
	status, body := app.get(noteURL(id) + "/delete")
	expectPage(t, status, body, http.StatusOK, "Notitie verwijderen?", "Belangrijk", "Archiveren kan ook", "Annuleren",
		`action="`+noteURL(id)+`/delete"`)
	if status, _ := app.get(noteURL(id)); status != http.StatusOK {
		t.Error("the note is gone before the answer")
	}
	status, body = app.post(noteURL(id)+"/delete", nil)
	expectPage(t, status, body, http.StatusOK, "is verwijderd.")
	if status, _ := app.get(noteURL(id) + "/delete"); status != http.StatusNotFound {
		t.Errorf("asking about a deleted note: status %d, want 404", status)
	}
}

func TestTagLinkFindsOnlyNotesWithTheTag(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "# Met label\nOver #sam")
	app.note(0, "# Zonder label\nSam belde.")
	_, body := app.get("/search?q=" + url.QueryEscape("#sam"))
	if !strings.Contains(body, "Met label") || strings.Contains(body, "Zonder label") {
		t.Error("searching a tag must find only the notes with that tag")
	}
}

func TestLinesWithOnlyTagsAreNotShown(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "# Polis\nVraag #sam ernaar.\n\n#auto #verzekering")
	_, body := app.get(noteURL(id))
	expectPage(t, http.StatusOK, body, http.StatusOK, "Vraag #sam ernaar.", `">#auto</a>`, `">#verzekering</a>`)
	if strings.Contains(body, "#auto #verzekering") {
		t.Error("the line with only tags is shown in the text")
	}
	_, body = app.get(noteURL(id) + "/edit")
	expectPage(t, http.StatusOK, body, http.StatusOK, "#auto #verzekering")
}

package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestSearchFindsTopics(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.topic(huis, "Tuin")
	app.topic(0, "Moestuinieren")
	app.topic(0, "Fiets")
	status, body := app.get("/search?q=tuin")
	expectPage(t, status, body, http.StatusOK, "Onderwerpen", "Huis › Tuin", "Moestuinieren")
	if strings.Index(body, "Huis › Tuin") > strings.Index(body, "Moestuinieren") {
		t.Error("a name that starts with the query should come first")
	}
	if strings.Contains(body, "filter-pills") {
		t.Error("topic filter shown without results")
	}
}

func TestSearchFilterOnlyTopicsWithResults(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.topic(0, "Fiets")
	app.note(huis, "Dakgoot schoonmaken")
	_, body := app.get("/search?q=dakgoot")
	if !strings.Contains(body, ">Huis</a>") || strings.Contains(body, ">Fiets</a>") {
		t.Errorf("filter should offer only Huis:\n%s", body)
	}
}

func TestQuickSearch(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.note(huis, "# Huisregels\n\nGeen schoenen")
	status, body := app.get("/search?q=huis&quick=1")
	expectPage(t, status, body, http.StatusOK, "quick-results", "onderwerp", "Huisregels",
		"Alle resultaten voor")
	if strings.Contains(body, "<html") {
		t.Error("quick results should be a fragment")
	}
	_, body = app.get("/search?q=onbekendwoord&quick=1")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Niets gevonden")
}

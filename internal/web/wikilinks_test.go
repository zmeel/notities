package web

import (
	"fmt"
	"net/http"
	"testing"
)

func TestWikiLinksAndBacklinks(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	tuin := app.note(huis, "Tuin\nRozen snoeien")
	plan := app.note(huis, "Plan\nZie [[tuin]] en [[Schuur|de schuur]].")
	_, body := app.get(fmt.Sprintf("/notes/%d", plan))
	expectPage(t, http.StatusOK, body, http.StatusOK,
		fmt.Sprintf(`<a href="/notes/%d">tuin</a>`, tuin),
		fmt.Sprintf(`<a href="/notes/new?title=Schuur&amp;topic=%d" title="Bestaat nog niet">de schuur</a>`, huis))
	_, body = app.get(fmt.Sprintf("/notes/%d", tuin))
	expectPage(t, http.StatusOK, body, http.StatusOK, "Links naar deze notitie", fmt.Sprintf(`href="/notes/%d">Plan</a>`, plan))
}

func TestRedLinkPrefillsTitle(t *testing.T) {
	status, body := loggedIn(t).get("/notes/new?title=Schuur&topic=0")
	expectPage(t, status, body, http.StatusOK, `name="title" value="Schuur"`)
}

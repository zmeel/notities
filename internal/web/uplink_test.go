package web

import (
	"fmt"
	"regexp"
	"testing"
)

var upLinkPattern = regexp.MustCompile(`class="up-link[^"]*" href="([^"]*)" title="Terug naar ([^"]*)"`)

// upTarget returns where the arrow above a page leads, and its label.
func (a *testApp) upTarget(path string) string {
	a.t.Helper()
	_, body := a.get(path)
	match := upLinkPattern.FindStringSubmatch(body)
	if match == nil {
		return ""
	}
	return match[1] + " " + match[2]
}

func TestUpLinkLeadsOneLevelUp(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	tuin := app.topic(huis, "Tuin")
	note := app.note(tuin, "# Gazon\n\nMaaien")
	loose := app.note(0, "# Los\n\nZonder onderwerp")
	for path, want := range upLinkCases(huis, tuin, note, loose) {
		if got := app.upTarget(path); got != want {
			t.Errorf("up link of %s = %q, want %q", path, got, want)
		}
	}
}

// upLinkCases maps pages to where their arrow should lead.
func upLinkCases(huis, tuin, note, loose int64) map[string]string {
	topic := func(id int64, name string) string { return fmt.Sprintf("/topics/%d %s", id, name) }
	return map[string]string{
		fmt.Sprintf("/topics/%d", huis):            "/ Hoofdpagina",
		fmt.Sprintf("/topics/%d", tuin):            topic(huis, "Huis"),
		fmt.Sprintf("/topics/%d/edit", tuin):       topic(tuin, "Tuin"),
		fmt.Sprintf("/topics/new?parent=%d", tuin): topic(tuin, "Tuin"),
		fmt.Sprintf("/notes/%d", note):             topic(tuin, "Tuin"),
		fmt.Sprintf("/notes/%d", loose):            "/unsorted Ongesorteerd",
		fmt.Sprintf("/notes/%d/edit", note):        fmt.Sprintf("/notes/%d Gazon", note),
		fmt.Sprintf("/notes/%d/history", note):     fmt.Sprintf("/notes/%d Gazon", note),
		fmt.Sprintf("/notes/new?topic=%d", huis):   topic(huis, "Huis"),
		"/tasks":                                   "/ Hoofdpagina", "/settings": "/ Hoofdpagina", "/": "",
	}
}

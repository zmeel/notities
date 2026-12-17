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

var (
	breadcrumbPattern = regexp.MustCompile(`(?s)<nav class="breadcrumb"[^>]*>(.*?)</nav>`)
	crumbLinkPattern  = regexp.MustCompile(`<a[^>]* href="([^"]*)"[^>]*>(?:<img[^>]*>)?([^<]*)</a>`)
)

// lastCrumb returns the link and label of the last step of the breadcrumb.
func lastCrumb(body string) string {
	nav := breadcrumbPattern.FindStringSubmatch(body)
	if nav == nil {
		return ""
	}
	links := crumbLinkPattern.FindAllStringSubmatch(nav[1], -1)
	last := links[len(links)-1]
	return last[1] + " " + last[2]
}

// TestBreadcrumbEndsAtUpLink checks that wide screens and phones lead to the
// same level above: the last step of the breadcrumb is where the arrow goes.
func TestBreadcrumbEndsAtUpLink(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	tuin := app.topic(huis, "Tuin")
	note := app.note(tuin, "# Gazon\n\nMaaien")
	loose := app.note(0, "# Los\n\nZonder onderwerp")
	for path, want := range upLinkCases(huis, tuin, note, loose) {
		_, body := app.get(path)
		got := lastCrumb(body)
		if want == "/ Hoofdpagina" {
			want = "/ Notities"
		}
		if got != want {
			t.Errorf("last crumb of %s = %q, want %q", path, got, want)
		}
	}
}

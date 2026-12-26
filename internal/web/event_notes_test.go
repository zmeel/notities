package web

import (
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var writeNoteLink = regexp.MustCompile(`href="(/notes/new\?[^"]*)"`)

// withSeries logs in to an app with one dentist appointment in the calendar,
// a later one, and a meeting every Monday in March 2031.
func withSeries(t *testing.T) (*testApp, fakeCalendar) {
	t.Helper()
	app, source := withCalendarSource(t)
	clear(source)
	source["/home/a.ics"] = "UID:a@x\nSUMMARY:Tandarts\nLOCATION:Dorpsstraat 1\nDTSTART:20310305T100000\nDTEND:20310305T103000"
	source["/home/b.ics"] = "UID:b@x\nSUMMARY:tandarts\nDTSTART:20310905T100000\nDTEND:20310905T103000"
	source["/work/c.ics"] = "UID:c@x\nSUMMARY:Overleg\nDTSTART:20310303T090000\nDTEND:20310303T100000\nRRULE:FREQ=WEEKLY;COUNT=4"
	app.post("/calendar/sync", nil)
	return app, source
}

// writeNote follows the nth link to write a note in a month, and saves it.
func (a *testApp) writeNote(month string, nth int, form url.Values) (link, page string) {
	a.t.Helper()
	_, body := a.get("/calendar/" + month)
	link = html.UnescapeString(writeNoteLink.FindAllStringSubmatch(body, -1)[nth][1])
	status, page := a.post(strings.Replace(link, "/notes/new", "/notes", 1), form)
	if status != http.StatusOK {
		a.t.Fatalf("save the note of %s: status %d", link, status)
	}
	return link, page
}

func TestNoteOfAnAppointment(t *testing.T) {
	app, source := withSeries(t)
	link, page := app.writeNote("2031-03", 1, url.Values{"title": {"Gebit"}, "content": {"Vragen"}})
	expectPage(t, http.StatusOK, page, http.StatusOK, "event-card", "wo 5 maart 2031, 10:00–10:30", "· Dorpsstraat 1", "/calendar/2031-03#dag-5")
	status, body := app.get(link)
	expectPage(t, status, body, http.StatusOK, "Vragen", "event-card") // the note, not the editor

	source["/work/moved.ics"] = "UID:a@x\nSUMMARY:Tandarts\nDTSTART:20310307T113000\nDTEND:20310307T120000"
	delete(source, "/home/a.ics")
	app.post("/calendar/sync", nil)
	status, body = app.get(link)
	expectPage(t, status, body, http.StatusOK, "vr 7 maart 2031, 11:30–12:00")
	_, body = app.get("/calendar/2031-03")
	if !strings.Contains(body, `aria-label="Notitie bij Tandarts"`) || strings.Contains(body, `aria-label="Nieuwe notitie bij Tandarts"`) {
		t.Error("the month does not lead to the note")
	}
}

func TestNoteStaysWithoutItsAppointment(t *testing.T) {
	app, source := withSeries(t)
	link, _ := app.writeNote("2031-03", 1, url.Values{"content": {"Vragen"}})
	clear(source)
	app.post("/calendar/sync", nil)
	status, body := app.get("/search?q=Vragen")
	expectPage(t, status, body, http.StatusOK, "Vragen")
	note := regexp.MustCompile(`href="(/notes/\d+)"`).FindStringSubmatch(body)[1]
	status, body = app.get(note)
	expectPage(t, status, body, http.StatusOK, "staat niet meer in de kalender", "wo 5 maart 2031")
	status, _ = app.get(link)
	if status != http.StatusNotFound {
		t.Errorf("status %d for the note of an appointment that is gone", status)
	}
	status, body = app.post(strings.Replace(link, "/notes/new", "/notes", 1), url.Values{"content": {"Toch bewaard"}})
	expectPage(t, status, body, http.StatusOK, "Toch bewaard")
}

func TestEveryTimeOfASeriesHasItsNote(t *testing.T) {
	app, source := withSeries(t)
	app.writeNote("2031-03", 0, url.Values{"title": {"Eerste"}, "content": {"een"}})
	_, page := app.writeNote("2031-03", 1, url.Values{"title": {"Tweede"}, "content": {"twee"}})
	expectPage(t, http.StatusOK, page, http.StatusOK, "ma 10 maart 2031, 09:00–10:00", "Vorige keer:", "Eerste")
	source["/work/c.ics"] = strings.ReplaceAll(source["/work/c.ics"], "T09", "T08") // all of them an hour earlier
	app.post("/calendar/sync", nil)
	_, body := app.get("/calendar/2031-03")
	if n := strings.Count(body, `aria-label="Notitie bij Overleg"`); n != 2 {
		t.Errorf("%d times lead to a note, want 2", n)
	}
}

func TestPreviousTimeGivesTheTopic(t *testing.T) {
	app, _ := withSeries(t)
	topic := strconv.FormatInt(app.topic(0, "Gezondheid"), 10)
	app.writeNote("2031-03", 1, url.Values{"title": {"Voorjaar"}, "topic": {topic}, "content": {"x"}})
	_, body := app.get("/calendar/2031-09")
	status, body := app.get(html.UnescapeString(writeNoteLink.FindStringSubmatch(body)[1]))
	expectPage(t, status, body, http.StatusOK, `value="tandarts, 5 september 2031"`, "Vorige keer:", "Voorjaar",
		`<option value="`+topic+`" selected>`, `href="/calendar/2031-09#dag-5"`)
}

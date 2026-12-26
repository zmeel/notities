package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// fakeCalendar is a server with two calendars and a few appointments.
type fakeCalendar map[string]string

func (f fakeCalendar) Calendars(context.Context) ([]dav.Calendar, error) {
	return []dav.Calendar{{Href: "/home/", Name: "Thuis", Color: "#ff0000"}, {Href: "/work/", Name: "Werk", Color: "#0000ff"}}, nil
}

func (f fakeCalendar) ETags(_ context.Context, calendar string) (map[string]string, error) {
	tags := map[string]string{}
	for href := range f {
		if strings.HasPrefix(href, calendar) {
			tags[href] = f.full(href)
		}
	}
	return tags, nil
}

// full is an appointment as the server sends it. Its ETag is the same text.
func (f fakeCalendar) full(href string) string {
	if strings.HasPrefix(f[href], "BEGIN:") {
		return f[href] // written by Notities
	}
	return "BEGIN:VCALENDAR\nBEGIN:VEVENT\n" + f[href] + "\nEND:VEVENT\nEND:VCALENDAR"
}

func (f fakeCalendar) Events(_ context.Context, _ string, hrefs []string) ([]dav.Item, error) {
	var items []dav.Item
	for _, href := range hrefs {
		if _, there := f[href]; there {
			items = append(items, dav.Item{Href: href, ETag: f.full(href), Data: f.full(href)})
		}
	}
	return items, nil
}

func (f fakeCalendar) Create(_ context.Context, href, data string) error {
	f[href] = data
	return nil
}

func (f fakeCalendar) Replace(_ context.Context, href, etag, data string) error {
	if f.full(href) != etag {
		return dav.ErrChanged
	}
	f[href] = data
	return nil
}

func (f fakeCalendar) Delete(_ context.Context, href, _ string) error {
	delete(f, href)
	return nil
}

// withCalendar logs in to an app that synced a calendar with appointments in
// March 2031, far enough away to never be the current month.
func withCalendar(t *testing.T) *testApp {
	t.Helper()
	app, _ := withCalendarSource(t)
	return app
}

func withCalendarSource(t *testing.T) (*testApp, fakeCalendar) {
	t.Helper()
	source := fakeCalendar{
		"/home/1.ics": "SUMMARY:Tandarts <b>\nLOCATION:Dorpsstraat 1\nDTSTART:20310305T100000\nDTEND:20310305T103000\nDESCRIPTION:Pas mee",
		"/work/2.ics": "SUMMARY:Beurs\nDTSTART;VALUE=DATE:20310330\nDTEND;VALUE=DATE:20310403",
		"/work/3.ics": "SUMMARY:Overleg\nDTSTART:20310303T090000\nRRULE:FREQ=YEARLY;BYWEEKNO=10",
	}
	return loggedIn(t, func(cfg *Config, st *store.Store) {
		cfg.Calendar = calendar.NewSyncer(st, source)
		if err := cfg.Calendar.Sync(context.Background()); err != nil {
			t.Fatal(err)
		}
	}), source
}

func TestMonthPage(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/calendar/2031-03")
	expectPage(t, status, body, http.StatusOK, "Maart 2031", "wo 5", "10:00–10:30", "Tandarts &lt;b&gt;", "· Dorpsstraat 1", "Pas mee",
		"zo 30 – wo 2 apr", "hele dag", `id="dag-5"`, `href="#dag-5"`, "manier die Notities niet kent", `href="/calendar/2031-04"`,
		`<li class="calendar-1">`, `<li class="calendar-0">`, "Schrijf iets over Maart 2031")
	status, body = app.get("/calendar/2031-04")
	expectPage(t, status, body, http.StatusOK, "di 1 – wo 2", "Beurs")
	for _, wrong := range []string{"/calendar/2031-13", "/calendar/x"} {
		if status, _ := app.get(wrong); status != http.StatusNotFound {
			t.Errorf("%s: status %d", wrong, status)
		}
	}
}

func TestLookingAtAMonthMakesNoNote(t *testing.T) {
	app := withCalendar(t)
	app.get("/calendar/2031-03")
	app.get("/calendar/2031-03/write")
	notes, err := app.store.MonthNotes(context.Background())
	if err != nil || len(notes) != 2 {
		t.Errorf("notes of months: %v, %v; want only this month and the next", notes, err)
	}
}

func TestWritingInAMonth(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/calendar/2031-03/write")
	expectPage(t, status, body, http.StatusOK, `action="/calendar/2031-03"`, "in de maand op te klikken")
	for _, text := range []string{"Taart bestellen\n\n#feest", "En slingers"} {
		status, body = app.post("/calendar/2031-03", url.Values{"content": {text}, "title": {"Anders"}, "topic": {"1"}})
		expectPage(t, status, body, http.StatusOK, "Maart 2031", "Taart bestellen", "Tandarts")
	}
	if !strings.Contains(body, "En slingers") || !strings.Contains(body, "feest") {
		t.Error("the second text did not come below the first one")
	}
	status, body = app.get("/topics/1?year=2031")
	expectPage(t, status, body, http.StatusOK, "3 afspraken", "met tekst", "Nu bijwerken")
}

func TestThisMonthGoesToItsNote(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/calendar")
	expectPage(t, status, body, http.StatusOK, calendar.MonthOf(time.Now()).Title(), "Nog geen eigen tekst", `aria-current="date"`, "/edit")
}

func TestSearchFindsAppointments(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/search?q=dorpsstraat")
	expectPage(t, status, body, http.StatusOK, "Kalender", `href="/calendar/2031-03#dag-5"`, "wo 5 maart 2031, 10:00–10:30")
	status, body = app.get("/search?q=tandarts&quick=1")
	expectPage(t, status, body, http.StatusOK, `href="/calendar/2031-03#dag-5"`)
}

func TestExportHasAppointments(t *testing.T) {
	app := withCalendar(t)
	app.post("/calendar/2031-03", url.Values{"content": {"Eigen tekst"}, "topic": {"1"}})
	notes, err := app.store.AllNotes(context.Background())
	server := &Server{store: app.store}
	if err = errors.Join(err, server.writeOutMonths(context.Background(), notes)); err != nil {
		t.Fatal(err)
	}
	for _, note := range notes {
		want := "- wo 5, 10:00–10:30: Tandarts <b> · Dorpsstraat 1"
		if note.Title == "Maart 2031" && (!strings.Contains(note.Content, want) || !strings.Contains(note.Content, "Eigen tekst")) {
			t.Errorf("export:\n%s", note.Content)
		}
	}
}

func TestCalendarColors(t *testing.T) {
	used := map[int]bool{}
	for _, test := range []struct {
		color string
		want  int
	}{{"#2F5BD3FF", 0}, {"#ff0000", 1}, {"#ee1100", 3}, {"", 2}, {"#888888", 4}, {"rood", 5}} {
		if got := nearestColor(test.color, used); got != test.want {
			t.Errorf("%q: color %d, want %d", test.color, got, test.want)
		}
		used[test.want] = true
	}
}

func TestNoCalendarWithoutServer(t *testing.T) {
	app := loggedIn(t)
	if status, _ := app.get("/calendar/2031-03"); status != http.StatusNotFound {
		t.Errorf("status %d", status)
	}
}

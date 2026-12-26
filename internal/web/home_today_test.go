package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// panelText is the panel in short: one line per appointment.
func panelText(rows []todayRow) string {
	var lines []string
	for _, row := range rows {
		line := row.When + " " + row.Title
		if row.Over {
			line += " (over)"
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "; ")
}

func TestTodayPanel(t *testing.T) {
	app, source := withCalendarSource(t)
	source["/home/4.ics"] = "SUMMARY:Congres\nDTSTART:20310304T090000\nDTEND:20310306T170000"
	source["/home/5.ics"] = "SUMMARY:Feest\nDTSTART:20310304T210000\nDTEND:20310305T020000"
	app.post("/calendar/sync", nil)
	for _, test := range []struct{ day, clock, today, tomorrow string }{
		{"2031-03-03", "08:00", "09:00 Overleg", "vanaf 09:00 Congres; 21:00–02:00 Feest"},
		{"2031-03-04", "08:00", "vanaf 09:00 Congres; 21:00–02:00 Feest", "hele dag Congres; 10:00–10:30 Tandarts <b>"},
		{"2031-03-05", "10:30", "hele dag Congres; 10:00–10:30 Tandarts <b> (over)", "tot 17:00 Congres"},
		{"2031-03-06", "18:00", "tot 17:00 Congres (over)", ""},
		{"2031-04-02", "23:59", "hele dag Beurs", ""},
	} {
		panel := app.today(test.day + " " + test.clock)
		if today, tomorrow := panelText(panel.Today), panelText(panel.Tomorrow); today != test.today || tomorrow != test.tomorrow {
			t.Errorf("%s:\n%s\n%s", test.day, today, tomorrow)
		}
	}
}

// today returns the panel as it is at a moment.
func (a *testApp) today(moment string) *todayPanel {
	a.t.Helper()
	now, err := time.ParseInLocation("2006-01-02 15:04", moment, time.Local)
	if err != nil {
		a.t.Fatal(err)
	}
	panel, err := newTodayPanel(a.t.Context(), a.store, now)
	if err != nil {
		a.t.Fatal(err)
	}
	return panel
}

func TestTodayLinksToTheFormOrTheMonth(t *testing.T) {
	app := withCalendar(t)
	for day, want := range map[string]string{"03": "/calendar/2031-03#dag-3", "05": eventURL(app.event("/home/1.ics").ID)} {
		if rows := app.today("2031-03-" + day + " 08:00").Today; len(rows) != 1 || rows[0].URL != want {
			t.Errorf("March %s: %+v; want %s", day, rows, want)
		}
	}
}

func TestHomeShowsToday(t *testing.T) {
	app := withCalendar(t)
	_, body := app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, "<h2>Vandaag", "Geen afspraken vandaag.")
	expectInOrder(t, body, "<h2>Vandaag", "<h2>Onderwerpen")
	tomorrow := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	for i := range 5 {
		_, form := app.get("/events/new")
		app.post("/events", eventInput(url.Values{"uid": {hiddenUID.FindStringSubmatch(form)[1]}, "title": {fmt.Sprintf("Klus %d", i)},
			"start-day": {tomorrow}, "end-day": {tomorrow}}))
	}
	_, body = app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, "<h3>Morgen</h3>", "Klus 0", "Klus 2", "en nog 2")
	if strings.Contains(body, "Klus 3") {
		t.Error("too many appointments of tomorrow")
	}
}

func TestHomeWithoutCalendarHasNoToday(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Kort")
	if _, body := app.get("/"); strings.Contains(body, "<h2>Vandaag") {
		t.Error("there is a panel for today without a calendar")
	}
}

package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

var (
	hiddenUID         = regexp.MustCompile(`name="uid" value="([^"]+)"`)
	hiddenFingerprint = regexp.MustCompile(`name="fingerprint" value="([^"]+)"`)
)

// eventInput is the form of an appointment as a browser sends it.
func eventInput(change url.Values) url.Values {
	form := url.Values{"title": {"Feest"}, "calendar": {"/work/"}, "start-day": {"2031-03-07"}, "start-time": {"20:00"},
		"end-day": {"2031-03-07"}, "end-time": {"23:30"}, "place": {"Buurthuis"}, "description": {"Taart mee"}}
	for name, value := range change {
		form[name] = value
	}
	return form
}

// event finds an appointment by its address on the server.
func (a *testApp) event(href string) store.CalendarEvent {
	a.t.Helper()
	event, err := a.store.EventByHref(context.Background(), href)
	if err != nil {
		a.t.Fatal(err)
	}
	return event
}

func TestNewAppointment(t *testing.T) {
	app, source := withCalendarSource(t)
	status, body := app.get("/events/new?day=2031-03-07")
	expectPage(t, status, body, http.StatusOK, "Nieuwe afspraak", `value="2031-03-07"`, `value="10:00"`, `value="11:00"`, ">Werk<")
	form := eventInput(url.Values{"uid": {hiddenUID.FindStringSubmatch(body)[1]}})
	for range 2 { // sending it twice makes one
		status, body = app.post("/events", form)
		expectPage(t, status, body, http.StatusOK, "Maart 2031", "vr 7", "20:00–23:30", "Feest", "· Buurthuis", "staat nu ook in Synology")
	}
	form.Set("title", "Groot feest")
	status, body = app.post("/events", form)
	expectPage(t, status, body, http.StatusOK, "al een afspraak gemaakt", "Of wijzig de eerste", `value="Groot feest"`)
	form.Set("uid", hiddenUID.FindStringSubmatch(body)[1])
	status, body = app.post("/events", form)
	if expectPage(t, status, body, http.StatusOK, "staat nu ook in Synology", "Groot feest"); len(source) != 5 {
		t.Errorf("%d appointments on the server, want 5", len(source))
	}
	status, body = app.get("/events/new")
	expectPage(t, status, body, http.StatusOK, `<option value="/work/" selected>`)
}

func TestWrongFormKeepsWhatWasTyped(t *testing.T) {
	app := withCalendar(t)
	_, body := app.get("/events/new")
	uid := hiddenUID.FindStringSubmatch(body)[1]
	for problem, change := range map[string]url.Values{
		"Vul een naam in":                {"title": {" "}},
		"eerder dan het begin":           {"end-time": {"19:00"}},
		"een datum en een tijd in":       {"start-day": {""}},
		"staat geen kalender. Kopieer":   {"calendar": {"/elders/"}},
		"Opslaan is niet gelukt. De ver": {"uid": {"../../x"}},
	} {
		form := eventInput(url.Values{"uid": {uid}})
		for name, value := range change {
			form[name] = value
		}
		status, body := app.post("/events", form)
		expectPage(t, status, body, http.StatusOK, problem, "Taart mee", "Buurthuis")
	}
}

func TestEditAppointment(t *testing.T) {
	app, source := withCalendarSource(t)
	path := eventURL(app.event("/home/1.ics").ID)
	status, body := app.get("/calendar/2031-03")
	expectPage(t, status, body, http.StatusOK, `<a href="`+path+`">Tandarts`, "/events/new?day=2031-03-01", "Nieuwe afspraak op 5 maart", "Nog een afspraak op wo 5", "/events/new?day=2031-03-05")
	status, body = app.get(path)
	expectPage(t, status, body, http.StatusOK, "Tandarts &lt;b&gt;", `value="10:30"`, "Pas mee", "Thuis", "Afspraak verwijderen")
	old := hiddenFingerprint.FindStringSubmatch(body)[1]
	status, body = app.post(path, eventInput(url.Values{"fingerprint": {old}, "allday": {"1"}, "end-day": {"2031-03-08"}}))
	expectPage(t, status, body, http.StatusOK, "Opgeslagen in Synology", "vr 7 – za 8", "Feest")
	status, body = app.post(path, eventInput(url.Values{"fingerprint": {old}, "title": {"Te laat"}}))
	expectPage(t, status, body, http.StatusOK, "intussen ergens anders gewijzigd", "Dit had je ingevuld", "Te laat", `value="Feest"`)
	if data := source["/home/1.ics"]; !strings.Contains(data, "SUMMARY:Feest") || !strings.Contains(data, "DTEND;VALUE=DATE:20310309") {
		t.Errorf("on the server:\n%s", data)
	}
}

func TestDeleteAndRestoreAppointment(t *testing.T) {
	app, source := withCalendarSource(t)
	event := app.event("/home/1.ics")
	status, body := app.post(eventURL(event.ID)+"/delete", url.Values{"fingerprint": {"oud"}})
	expectPage(t, status, body, http.StatusOK, "Er is niets verwijderd", "Tandarts")
	status, body = app.post(eventURL(event.ID)+"/delete", url.Values{"fingerprint": {calendar.Fingerprint(event.ICS)}})
	expectPage(t, status, body, http.StatusOK, "Maart 2031", "verwijderd uit Synology")
	if _, there := source["/home/1.ics"]; there {
		t.Error("it is still on the server")
	}
	status, body = app.get("/events/changes")
	expectPage(t, status, body, http.StatusOK, "Tandarts &lt;b&gt;", "verwijderd", "wo 5 maart 2031, 10:00 – 10:30", "Terugzetten in Synology")
	status, body = app.post("/events/changes/1/restore", nil)
	expectPage(t, status, body, http.StatusOK, "teruggezet in Synology", "Pas mee")
	if status, _ := app.post("/events/changes/99/restore", nil); status != http.StatusNotFound {
		t.Errorf("an unknown version: status %d", status)
	}
}

func TestSeriesCannotBeEdited(t *testing.T) {
	app, source := withCalendarSource(t)
	event := app.event("/work/3.ics")
	path := eventURL(event.ID)
	_, body := app.get("/calendar/2031-03")
	if strings.Contains(body, path) || !strings.Contains(body, "· herhaalt") {
		t.Error("a series has a link to change it, or does not say it repeats")
	}
	status, body := app.get(path)
	expectPage(t, status, body, http.StatusOK, "Maart 2031", "Een herhalende afspraak wijzig je in Synology")
	status, body = app.post(path+"/delete", url.Values{"fingerprint": {calendar.Fingerprint(event.ICS)}})
	expectPage(t, status, body, http.StatusOK, "Een herhalende afspraak wijzig je in Synology")
	if len(source) != 3 {
		t.Error("a series was deleted")
	}
}

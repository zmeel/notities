package dav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const homeAnswer = `<d:response><d:href>/cal/sanne/thuis/</d:href><d:propstat><d:prop>
	<d:resourcetype><d:collection/><k:calendar/></d:resourcetype><d:displayname>Thuis</d:displayname>
	<a:calendar-color xmlns:a="http://apple.com/ns/ical/">#2F5BD3FF</a:calendar-color>
	<k:supported-calendar-component-set><k:comp name="VEVENT"/><k:comp name="VTODO"/></k:supported-calendar-component-set>
	</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>
	<d:response><d:href>/cal/sanne/taken/</d:href><d:propstat><d:prop>
	<d:resourcetype><d:collection/><k:calendar/></d:resourcetype>
	<k:supported-calendar-component-set><k:comp name="VTODO"/></k:supported-calendar-component-set>
	</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`

func calendarServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers := map[string]string{
			"PROPFIND 0 /cal/sanne/":       props("/cal/sanne/", `<d:resourcetype><d:collection/></d:resourcetype>`),
			"PROPFIND 1 /cal/sanne/":       homeAnswer,
			"PROPFIND 0 /cal/sanne/thuis/": strings.SplitAfter(homeAnswer, "</d:response>")[0],
			"PROPFIND 0 /cal/sanne/taken/": strings.SplitAfter(homeAnswer, "</d:response>")[1],
			"REPORT 1 /cal/sanne/thuis/":   props("/cal/sanne/thuis/1.ics", `<d:getetag>"1"</d:getetag><k:calendar-data>BEGIN:VCALENDAR</k:calendar-data>`),
		}
		w.WriteHeader(http.StatusMultiStatus)
		answer := answers[r.Method+" "+r.Header.Get("Depth")+" "+r.URL.Path]
		_, _ = io.WriteString(w, `<d:multistatus xmlns:d="DAV:" xmlns:c="`+cardNamespace+`" xmlns:k="`+calNamespace+`">`+answer+`</d:multistatus>`)
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCalendarsOfAnAccountOrJustOne(t *testing.T) {
	server := calendarServer(t)
	for _, path := range []string{"/cal/sanne/", "/cal/sanne/thuis/"} {
		calendars, err := client(t, server.URL+path, "geheim").Calendars(context.Background())
		if err != nil || len(calendars) != 1 || calendars[0] != (Calendar{"/cal/sanne/thuis/", "Thuis", "#2F5BD3FF"}) {
			t.Errorf("%s: calendars = %v, %v", path, calendars, err)
		}
	}
	if _, err := client(t, server.URL+"/cal/sanne/taken/", "geheim").Calendars(context.Background()); !errors.Is(err, ErrNoEvents) {
		t.Errorf("error = %v for a list of tasks", err)
	}
}

func TestEvents(t *testing.T) {
	c := client(t, calendarServer(t).URL+"/cal/sanne/", "geheim")
	events, err := c.Events(context.Background(), "/cal/sanne/thuis/", []string{"/cal/sanne/thuis/1.ics", "/cal/sanne/thuis/weg.ics"})
	if err != nil || len(events) != 1 || events[0].Data != "BEGIN:VCALENDAR" || events[0].ETag != `"1"` {
		t.Errorf("events = %v, %v", events, err)
	}
}

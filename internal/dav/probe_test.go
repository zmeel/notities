package dav

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// copyingCalendar gives every appointment it receives an address of its own,
// so a change becomes a copy.
type copyingCalendar struct {
	events map[string]string
	next   int
}

func (s *copyingCalendar) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch r.Method {
	case http.MethodPut:
		s.next++
		s.events[fmt.Sprintf("/cal/%d.ics", s.next)] = string(body)
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		delete(s.events, r.URL.Path)
	default:
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, s.answer(string(body)))
	}
}

func (s *copyingCalendar) answer(question string) string {
	answers := ""
	if !strings.Contains(question, "multiget") {
		answers = props("/cal/", `<d:resourcetype><d:collection/><k:calendar/></d:resourcetype>`)
	}
	for href, data := range s.events {
		if !strings.Contains(question, "multiget") || strings.Contains(question, ">"+href+"<") {
			answers += props(href, `<d:getetag>"1"</d:getetag><k:calendar-data>`+data+`</k:calendar-data>`)
		}
	}
	return `<d:multistatus xmlns:d="DAV:" xmlns:c="` + cardNamespace + `" xmlns:k="` + calNamespace + `">` + answers + `</d:multistatus>`
}

func TestProbeSeesCopiesAndCleansUp(t *testing.T) {
	calendar := &copyingCalendar{events: map[string]string{"/cal/echt.ics": "BEGIN:VCALENDAR\nBEGIN:VEVENT\nSUMMARY:Echte afspraak\nEND:VEVENT\nEND:VCALENDAR"}}
	server := httptest.NewServer(calendar)
	defer server.Close()
	var out bytes.Buffer
	probe := Probe{Client: client(t, server.URL+"/cal/", "geheim"), Out: &out}
	if err := probe.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Zelfde adres als gevraagd: false", "1 zoals Notities het gaat doen: antwoord 201 Created", "erbij: 1", "Na afloop: 0 erbij en 0 weg"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	if len(calendar.events) != 1 || strings.Contains(out.String(), "Echte") {
		t.Errorf("%d appointments left, want only the real one, and that is not in the report", len(calendar.events))
	}
}

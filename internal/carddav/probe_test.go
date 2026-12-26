package carddav

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// copyingServer gives every contact it receives an address of its own, so a
// change becomes a copy.
type copyingServer struct {
	cards map[string]string
	next  int
}

func (s *copyingServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	switch r.Method {
	case http.MethodPut:
		s.next++
		s.cards[fmt.Sprintf("/book/%d.vcf", s.next)] = string(body)
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		delete(s.cards, r.URL.Path)
	default:
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = io.WriteString(w, s.answer(string(body)))
	}
}

var askedHrefs = regexp.MustCompile(`<d:href>([^<]+)</d:href>`)

func (s *copyingServer) answer(question string) string {
	const ok = `</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
	var b strings.Builder
	b.WriteString(`<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:carddav">`)
	if !strings.Contains(question, "multiget") {
		b.WriteString(`<d:response><d:href>/book/</d:href><d:propstat><d:prop><d:resourcetype><d:collection/><c:addressbook/></d:resourcetype>` + ok)
	}
	for href, data := range s.cards {
		if hrefs := askedHrefs.FindAllString(question, -1); len(hrefs) == 0 || strings.Contains(question, ">"+href+"<") {
			b.WriteString(`<d:response><d:href>` + href + `</d:href><d:propstat><d:prop><d:getetag>"1"</d:getetag><c:address-data>` + data + `</c:address-data>` + ok)
		}
	}
	return b.String() + `</d:multistatus>`
}

func TestProbeSeesCopiesAndCleansUp(t *testing.T) {
	book := &copyingServer{cards: map[string]string{"/book/echt.vcf": "BEGIN:VCARD\nFN:Echt Iemand\nTEL:06 1\nEND:VCARD\n"}}
	server := httptest.NewServer(book)
	defer server.Close()
	var out bytes.Buffer
	probe := Probe{Client: client(t, server.URL+"/book/", "geheim"), Out: &out}
	if err := probe.Run(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"zelfde adres als in de lijst: false", "1 zoals Notities het doet: antwoord 201 Created", "Na afloop: 0 erbij en 0 weg"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("no %q in:\n%s", want, out.String())
		}
	}
	if len(book.cards) != 1 || strings.Contains(out.String(), "Echt") {
		t.Errorf("%d contacts left, want only the real one, and that is not in the report", len(book.cards))
	}
}

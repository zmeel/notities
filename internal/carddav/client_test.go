package carddav

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// fakeServer answers like a CardDAV server: an account with one book and two
// contacts, one of which has an address with an escaped character.
func fakeServer(t *testing.T) *httptest.Server {
	t.Helper()
	answers := map[string]string{
		"PROPFIND 0 /dav/":       props("/dav/", `<d:current-user-principal><d:href>/dav/me/</d:href></d:current-user-principal>`),
		"PROPFIND 1 /dav/":       props("/dav/", `<d:resourcetype><d:collection/></d:resourcetype>`),
		"PROPFIND 0 /dav/me/":    props("/dav/me/", `<c:addressbook-home-set><d:href>/dav/home/</d:href></c:addressbook-home-set>`),
		"PROPFIND 1 /dav/home/":  props("/dav/home/", `<d:resourcetype><d:collection/></d:resourcetype>`) + bookAnswer,
		"PROPFIND 0 /dav/book/":  bookAnswer,
		"PROPFIND 1 /dav/book/":  bookAnswer + props("/dav/book/a%40b.vcf", `<d:getetag>"1"</d:getetag>`) + props("/dav/book/c.vcf", `<d:getetag>"2"</d:getetag>`),
		"REPORT 1 /dav/book/":    props("/dav/book/a@b.vcf", `<d:getetag>"1"</d:getetag><c:address-data>BEGIN:VCARD&#13;&#10;FN:A &amp; B&#13;&#10;END:VCARD</c:address-data>`),
		"PROPFIND 0 /dav/empty/": props("/dav/empty/", `<d:resourcetype><d:collection/></d:resourcetype>`),
		"PROPFIND 1 /dav/empty/": props("/dav/empty/", `<d:resourcetype><d:collection/></d:resourcetype>`),
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answerLikeDAV(w, r, answers)
	}))
	t.Cleanup(server.Close)
	return server
}

func answerLikeDAV(w http.ResponseWriter, r *http.Request, answers map[string]string) {
	if user, password, _ := r.BasicAuth(); user != "sanne" || password != "geheim" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if r.URL.Path == "/old/" {
		http.Redirect(w, r, "/dav/", http.StatusMovedPermanently)
		return
	}
	answer, ok := answers[r.Method+" "+r.Header.Get("Depth")+" "+r.URL.Path]
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="`+cardNamespace+`">`+answer+`</d:multistatus>`)
}

var bookAnswer = props("/dav/book/", `<d:resourcetype><d:collection/><c:addressbook/></d:resourcetype><d:displayname>Privé</d:displayname>`)

// props is an answer with found properties, after one that lacks another.
func props(href, found string) string {
	return `<d:response><d:href>` + href + `</d:href>` +
		`<d:propstat><d:prop><d:owner/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat>` +
		`<d:propstat><d:prop>` + found + `</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`
}

func client(t *testing.T, address, password string) *Client {
	t.Helper()
	c, err := New(address, "sanne", password, true)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestAddressBooksFromAnyAddress(t *testing.T) {
	server := fakeServer(t)
	for _, path := range []string{"/dav/", "/dav/me/", "/dav/book/"} {
		books, err := client(t, server.URL+path, "geheim").AddressBooks(context.Background())
		if err != nil || len(books) != 1 || books[0] != (Book{"/dav/book/", "Privé"}) {
			t.Errorf("%s: books = %v, %v", path, books, err)
		}
	}
}

func TestContactsInABook(t *testing.T) {
	c := client(t, fakeServer(t).URL+"/dav/", "geheim")
	tags, err := c.ETags(context.Background(), "/dav/book/")
	if err != nil || len(tags) != 2 || tags["/dav/book/a%40b.vcf"] != `"1"` {
		t.Fatalf("tags = %v, %v", tags, err)
	}
	cards, err := c.Cards(context.Background(), "/dav/book/", []string{"/dav/book/a%40b.vcf", "/dav/book/gone.vcf"})
	if err != nil || len(cards) != 1 {
		t.Fatalf("cards = %v, %v", cards, err)
	}
	if cards[0].Href != "/dav/book/a%40b.vcf" || !strings.Contains(cards[0].Data, "FN:A & B\r\n") {
		t.Errorf("card = %+v", cards[0])
	}
}

func TestProblemsHaveTheirOwnError(t *testing.T) {
	server := fakeServer(t)
	tests := []struct {
		path, password string
		want           error
	}{{"/dav/", "fout", ErrLogin}, {"/old/", "geheim", ErrRedirect}, {"/dav/empty/", "geheim", ErrNoBooks}}
	for _, test := range tests {
		_, err := client(t, server.URL+test.path, test.password).AddressBooks(context.Background())
		if !errors.Is(err, test.want) {
			t.Errorf("%s: error = %v, want %v", test.path, err, test.want)
		}
	}
}

func TestPasswordStaysWithTheServer(t *testing.T) {
	c := client(t, "https://nas.example.nl:5001/dav/", "geheim")
	got, err := c.resolve("https://elders.example.org/dav/x.vcf")
	if err != nil || got != "https://nas.example.nl:5001/dav/x.vcf" {
		t.Errorf("resolve = %q, %v", got, err)
	}
}

func TestNewRefusesIncompleteSettings(t *testing.T) {
	for _, args := range [][3]string{{"nas:5000", "a", "b"}, {"http://nas:5000/", "", "b"}, {"http://nas:5000/", "a", ""}} {
		if _, err := New(args[0], args[1], args[2], true); err == nil {
			t.Errorf("no error for %v", args)
		}
	}
}

// answerWith is a server that remembers the request and gives one status.
func answerWith(t *testing.T, status int, seen *http.Request) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seen = *r
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return client(t, server.URL, "geheim")
}

func TestWritesNameTheVersion(t *testing.T) {
	var seen http.Request
	c, ctx := answerWith(t, http.StatusNoContent, &seen), context.Background()
	if err := c.Replace(ctx, "/b/1.vcf", `"7"`, "x"); err != nil || seen.Method != "PUT" || seen.Header.Get("If-Match") != `"7"` {
		t.Errorf("replace: %v, %s %v", err, seen.Method, seen.Header)
	}
	if err := c.Create(ctx, "/b/1.vcf", "x"); err != nil || seen.Method != "PUT" || seen.Header.Get("If-None-Match") != "*" {
		t.Errorf("create: %v, %s %v", err, seen.Method, seen.Header)
	}
	if err := c.Delete(ctx, "/b/1.vcf", `"7"`); err != nil || seen.Method != "DELETE" || seen.Header.Get("If-Match") != `"7"` {
		t.Errorf("delete: %v, %s %v", err, seen.Method, seen.Header)
	}
}

func TestWritesWithoutAVersionAreNotSent(t *testing.T) {
	var seen http.Request
	c := answerWith(t, http.StatusNoContent, &seen)
	if err := c.Replace(context.Background(), "/b/1.vcf", "", "x"); err == nil || seen.Method != "" {
		t.Errorf("error %v, request %q", err, seen.Method)
	}
}

func TestRefusedWrites(t *testing.T) {
	var seen http.Request
	for status, want := range map[int]error{401: ErrLogin, 403: ErrReadOnly, 404: ErrGone, 412: ErrChanged, 301: ErrRedirect} {
		err := answerWith(t, status, &seen).Replace(context.Background(), "/b/1.vcf", `"7"`, "x")
		if !errors.Is(err, want) {
			t.Errorf("%d: error = %v, want %v", status, err, want)
		}
	}
}

package web

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/store"
)

// testSite serves a page with preview tags and its image.
func testSite(t *testing.T) *httptest.Server {
	t.Helper()
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/plaatje.png" {
			_, _ = w.Write([]byte("\x89PNG\r\n\x1a\nplaatje"))
			return
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = fmt.Fprint(w, `<title>Focaccia</title><meta property="og:description" content="Luchtig brood.">`+
			`<meta property="og:image" content="/plaatje.png"><meta property="og:site_name" content="Leuke recepten">`)
	}))
	t.Cleanup(site.Close)
	return site
}

func TestAPILinksSavesLinkWithPreview(t *testing.T) {
	app, site := loggedIn(t), testSite(t)
	body := `{"url": "Kijk dit eens: ` + site.URL + `/focaccia", "comment": "voor zaterdag"}`
	status, answer := app.apiPost("/api/links", testAPIToken, body)
	expectPage(t, status, answer, http.StatusCreated, `"title":"Focaccia"`, "Bewaard in Notities")
	status, answer = app.apiPost("/api/links", testAPIToken, body)
	expectPage(t, status, answer, http.StatusOK, "stond al in Notities")
	inbox, err := app.store.LinkNoteByTitle(t.Context(), linkInboxTitle)
	if err != nil {
		t.Fatal(err)
	}
	_, page := app.get(noteURL(inbox))
	expectPage(t, http.StatusOK, page, http.StatusOK, `class="link-card"`, "Focaccia <span",
		"Leuke recepten · ", "Luchtig brood.", "“voor zaterdag”", `src="/links/image/`)
	image := page[strings.Index(page, `/links/image/`):]
	status, _ = app.get(image[:strings.Index(image, `"`)])
	if status != http.StatusOK {
		t.Errorf("the preview image gives status %d", status)
	}
}

func TestLinkNoteSummary(t *testing.T) {
	content := "- [ ] 2026-12-15 · [A](<https://a>)\n- [x] 2026-12-16 · [B](<https://b>)\n- [ ] 2026-12-17 · [C](<https://c>)"
	if got := linkNoteSummary(content); got != "2 te lezen, 1 gelezen. Nieuwste: C; A" {
		t.Errorf("summary = %q", got)
	}
}

func TestShortAddress(t *testing.T) {
	if got := shortAddress("https://www.github.com/golang/go/"); got != "github.com/golang/go" {
		t.Errorf("shortAddress = %q", got)
	}
}

func TestAPILinksRefusesTextWithoutLink(t *testing.T) {
	app := newTestApp(t)
	status, body := app.apiPost("/api/links", testAPIToken, `{"url": "geen link"}`)
	expectPage(t, status, body, http.StatusBadRequest, `"message":"Er staat geen webadres`)
}

// linkNoteWith makes the inbox with one link, without fetching a page.
func linkNoteWith(t *testing.T, app *testApp, line string) int64 {
	t.Helper()
	topic, _ := app.store.EnsureTopicPath(t.Context(), []string{linkTopicName})
	id, err := app.store.CreateLinkNote(t.Context(), topic, linkInboxTitle)
	if err == nil {
		err = app.store.PrependLine(t.Context(), id, line)
	}
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLinkCanBeReadMovedAndDeleted(t *testing.T) {
	app := loggedIn(t)
	inbox := linkNoteWith(t, app, "- [ ] 2026-12-17 · [Focaccia](<https://example.com/f>)")
	link := url.Values{"url": {"https://example.com/f"}}
	app.post(fmt.Sprintf("/notes/%d/links/read", inbox), withValue(link, "value", "1"))
	_, page := app.get(noteURL(inbox))
	expectPage(t, http.StatusOK, page, http.StatusOK, "Gelezen (1)", "Niets meer te lezen")
	_, page = app.post(fmt.Sprintf("/notes/%d/links/move", inbox), withValue(link, "new_name", "Recepten"))
	expectPage(t, http.StatusOK, page, http.StatusOK, "De link staat nu in Recepten.")
	recipes, _ := app.store.LinkNoteByTitle(t.Context(), "Recepten")
	note, _ := app.store.Note(t.Context(), recipes)
	if !strings.Contains(note.Content, "- [x] 2026-12-17 · [Focaccia]") {
		t.Fatalf("Recepten = %q", note.Content)
	}
	_, page = app.post(fmt.Sprintf("/notes/%d/links/delete", recipes), link)
	expectPage(t, http.StatusOK, page, http.StatusOK, "De link is verwijderd.")
	if note, _ = app.store.Note(t.Context(), recipes); strings.Contains(note.Content, "Focaccia") {
		t.Errorf("the link is still there: %q", note.Content)
	}
}

func withValue(values url.Values, key, value string) url.Values {
	copied := url.Values{key: {value}}
	for k, v := range values {
		copied[k] = v
	}
	return copied
}

func TestLinkMoveRefusesOrdinaryNote(t *testing.T) {
	app := loggedIn(t)
	inbox := linkNoteWith(t, app, "- [ ] 2026-12-17 · [Focaccia](<https://example.com/f>)")
	ordinary := app.note(0, "# Gewoon")
	form := url.Values{"url": {"https://example.com/f"}, "target": {fmt.Sprint(ordinary)}}
	_, page := app.post(fmt.Sprintf("/notes/%d/links/move", inbox), form)
	expectPage(t, http.StatusOK, page, http.StatusOK, "alleen naar een andere linknotitie")
	if note, _ := app.store.Note(t.Context(), inbox); note.Kind != store.KindLinks || !strings.Contains(note.Content, "Focaccia") {
		t.Errorf("the link left its note: %q", note.Content)
	}
}

func TestLinksOpensAndMakesLinkNotes(t *testing.T) {
	app := loggedIn(t)
	_, page := app.get("/links")
	expectPage(t, http.StatusOK, page, http.StatusOK, "<h1 class=\"page-title\">Nieuwe links", "+ Nieuwe linknotitie")
	_, page = app.post("/links/new", url.Values{"name": {"Reizen"}})
	expectPage(t, http.StatusOK, page, http.StatusOK, "<h1 class=\"page-title\">Reizen", `aria-current="page">Reizen`)
	expectInOrder(t, page, ">Nieuwe links <span", ">Reizen <span")
}

func TestLinkPreviewsDoNotReachTheHomeNetwork(t *testing.T) {
	site := testSite(t)
	srv, err := New(Config{FilesDir: t.TempDir()}, nil)
	if err != nil {
		t.Fatal(err)
	}
	preview := srv.fetchPreview(t.Context(), site.URL+"/focaccia")
	if preview.Title != "" || preview.ImageSHA256 != "" {
		t.Errorf("a page on %s was read: %+v", site.URL, preview)
	}
}

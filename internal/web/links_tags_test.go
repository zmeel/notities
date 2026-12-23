package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const focacciaLine = "- [ ] 2026-12-17 · [Focaccia](<https://example.com/f>) · voor zaterdag"

func TestLinkGetsTags(t *testing.T) {
	app := loggedIn(t)
	inbox := linkNoteWith(t, app, focacciaLine)
	form := url.Values{"url": {"https://example.com/f"}, "tags": {"lekker, #snel"}}
	_, page := app.post(noteURL(inbox)+"/links/tags", form)
	expectPage(t, http.StatusOK, page, http.StatusOK, "De tags zijn bewaard.", "“voor zaterdag”", `value="#lekker #snel"`, `">#snel</a>`)
	note, _ := app.store.Note(t.Context(), inbox)
	if !strings.Contains(note.Content, focacciaLine+" #lekker #snel") || strings.Join(note.Tags, " ") != "lekker snel" {
		t.Errorf("content %q, tags %v", note.Content, note.Tags)
	}
	form.Set("tags", "mac&cheese")
	_, page = app.post(noteURL(inbox)+"/links/tags", form)
	expectPage(t, http.StatusOK, page, http.StatusOK, "kan geen tag zijn", `value="#lekker #snel"`)
	form.Set("tags", "")
	_, page = app.post(noteURL(inbox)+"/links/tags", form)
	expectPage(t, http.StatusOK, page, http.StatusOK, `name="tags" value=""`)
	if note, _ = app.store.Note(t.Context(), inbox); len(note.Tags) != 0 {
		t.Errorf("tags left on the note: %v", note.Tags)
	}
}

func TestSearchShowsLinksWithTag(t *testing.T) {
	app := loggedIn(t)
	inbox := linkNoteWith(t, app, focacciaLine+" #lekker\n- [x] 2026-12-18 · [Waterijs](<https://example.com/w>) · #zomer")
	other := app.topic(0, "Koken")
	for query, found := range map[string]bool{"#Lekker": true, "#lekker zater": true, "#lekker ijs": false, "#zomer": false, "focaccia": false} {
		_, page := app.get("/search?q=" + url.QueryEscape(query))
		if got := strings.Contains(page, `href="https://example.com/f"`); got != found {
			t.Errorf("search %q shows the link: %v", query, got)
		}
	}
	_, page := app.get("/search?quick=1&q=%23zomer")
	expectPage(t, http.StatusOK, page, http.StatusOK, "Waterijs ↗", "link in Nieuwe links")
	note, _ := app.store.Note(t.Context(), inbox)
	for topic, found := range map[int64]bool{note.TopicID: true, other: false} {
		_, page = app.get("/search?q=%23lekker&topic=" + strings.TrimPrefix(topicURL(topic), "/topics/"))
		if got := strings.Contains(page, `href="https://example.com/f"`); got != found {
			t.Errorf("search in topic %d shows the link: %v", topic, got)
		}
	}
}

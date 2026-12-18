package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// apiPost sends JSON to the API with a token, without a session.
func (a *testApp) apiPost(path, token, body string) (int, string) {
	a.t.Helper()
	req, err := http.NewRequest(http.MethodPost, a.url+path, strings.NewReader(body))
	if err == nil {
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return a.do(req, err)
}

func TestAPILogMakesNoteWithNewestOnTop(t *testing.T) {
	app := newTestApp(t)
	status, body := app.apiPost("/api/log", testLogToken, `{"note": "Inlogpogingen", "text": "Move: gelukt\nvoor jan"}`)
	expectPage(t, status, body, http.StatusCreated, `"note":1`)
	when := time.Date(2026, 12, 17, 9, 30, 12, 0, time.Local).Format(time.RFC3339)
	status, body = app.apiPost("/api/log", testLogToken, `{"note": "inlogpogingen", "text": "Stap: mislukt", "time": "`+when+`"}`)
	expectPage(t, status, body, http.StatusOK, `"url":"/notes/1"`)
	note, _ := app.store.Note(t.Context(), 1)
	lines := strings.Split(strings.TrimSpace(note.Content), "\n")
	if len(lines) != 2 || lines[0] != `- 2026-12-17 09:30:12 · Stap\: mislukt` ||
		!strings.HasSuffix(lines[1], ` · Move\: gelukt voor jan`) {
		t.Errorf("content = %q", note.Content)
	}
}

func TestAPIRefusesWrongToken(t *testing.T) {
	app := newTestApp(t)
	for _, token := range []string{"", "fout", testLogToken + "x", testAPIToken} {
		status, body := app.apiPost("/api/log", token, `{"note": "X", "text": "Y"}`)
		expectPage(t, status, body, http.StatusUnauthorized, "Geen geldig token")
	}
	if notes, _ := app.store.AllNotes(t.Context()); len(notes) != 0 {
		t.Errorf("a refused request made %d notes", len(notes))
	}
}

func TestAPIRefusesBadEntries(t *testing.T) {
	app := newTestApp(t)
	for _, body := range []string{`nonsense`, `{"note": "X"}`, `{"text": "Y"}`,
		`{"note": "` + strings.Repeat("a", maxLogTitle+1) + `", "text": "Y"}`} {
		status, answer := app.apiPost("/api/log", testLogToken, body)
		var reply map[string]string
		if status != http.StatusBadRequest || json.Unmarshal([]byte(answer), &reply) != nil || reply["error"] == "" {
			t.Errorf("body %.30q: status %d, answer %q", body, status, answer)
		}
	}
}

func TestLongLogTextIsShortened(t *testing.T) {
	entry := logEntry{Text: cutRunes(strings.Repeat("é", maxLogText+5), maxLogText)}
	if n := len([]rune(entry.Text)); n != maxLogText || !strings.HasSuffix(entry.Text, "…") {
		t.Errorf("shortened to %d characters: %q…", n, entry.Text[:10])
	}
}

func TestAPIIsOffWithoutToken(t *testing.T) {
	app := newTestApp(t)
	srv := app.server(Config{Password: testPassword})
	req := httptest.NewRequest(http.MethodPost, "/api/log", strings.NewReader(`{"note": "X", "text": "Y"}`))
	req.Header.Set("Authorization", "Bearer ")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	expectPage(t, rec.Code, rec.Body.String(), http.StatusNotFound, "Deze API staat uit")
}

func TestAPINeedsNoSession(t *testing.T) {
	app := newTestApp(t)
	status, _ := app.get("/")
	if status != http.StatusOK {
		t.Fatalf("status %d", status)
	}
	status, body := app.apiPost("/api/log", testLogToken, `{"note": "Zonder sessie", "text": "werkt"}`)
	expectPage(t, status, body, http.StatusCreated)
}

// server makes a second server on the same store with another config.
func (a *testApp) server(cfg Config) http.Handler {
	a.t.Helper()
	srv, err := New(cfg, a.store)
	if err != nil {
		a.t.Fatal(err)
	}
	return srv
}

func TestAPILinksTokenOnlyOpensLinks(t *testing.T) {
	app := newTestApp(t)
	status, body := app.apiPost("/api/links", testLogToken, `{"url": "https://example.com"}`)
	expectPage(t, status, body, http.StatusUnauthorized, "Geen geldig token")
	status, body = app.apiPost("/api/log", testLogToken2, `{"note": "Inlogpogingen Stap", "text": "werkt"}`)
	expectPage(t, status, body, http.StatusCreated)
}

func TestAPILogLeavesTheUsersNotesAlone(t *testing.T) {
	app := newTestApp(t)
	own, _ := app.store.CreateNote(t.Context(), store.NoteInput{Title: "Beveiligingsmeldingen", Content: "Alles goed."})
	status, body := app.apiPost("/api/log", testLogToken, `{"note": "beveiligingsmeldingen", "text": "nep"}`)
	expectPage(t, status, body, http.StatusConflict, "gewone notitie")
	if note, _ := app.store.Note(t.Context(), own); note.Content != "Alles goed." {
		t.Errorf("the user's note changed: %q", note.Content)
	}
}

func TestAPILogTextCannotAddLinksOrImages(t *testing.T) {
	app := loggedIn(t)
	text := `mislukt voor ![x](https://evil.example/p.png) [Log opnieuw in](https://evil.example/phish) https://evil.example`
	status, body := app.apiPost("/api/log", testLogToken, `{"note": "Inlogpogingen", "text": "`+text+`"}`)
	expectPage(t, status, body, http.StatusCreated)
	_, page := app.get("/notes/1")
	if strings.Contains(page, "evil.example/p.png\"") || strings.Contains(page, `href="https://evil`) {
		t.Errorf("the log line became a link or image")
	}
	expectPage(t, http.StatusOK, page, http.StatusOK, "[Log opnieuw in](https://evil.example/phish)")
}

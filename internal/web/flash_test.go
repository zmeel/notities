package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestFlashRoundTrip(t *testing.T) {
	for _, secure := range []bool{false, true} {
		srv := &Server{cfg: Config{SecureCookie: secure}}
		recorder := httptest.NewRecorder()
		srv.writeFlash(recorder, flash{Text: "Gearchiveerd.", Undo: &undoAction{URL: "/notes/3/archive", Value: "0", Label: "Ongedaan maken"}})
		request := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, cookie := range recorder.Result().Cookies() {
			request.AddCookie(cookie)
			expectCookie(t, cookie, secure)
		}
		got := srv.popFlash(httptest.NewRecorder(), request)
		if got == nil || got.Text != "Gearchiveerd." || got.Error || got.Undo == nil || got.Undo.URL != "/notes/3/archive" {
			t.Fatalf("flash = %+v", got)
		}
	}
	if parseFlash("text%3D") != nil {
		t.Error("empty text should give no flash")
	}
}

func expectCookie(t *testing.T, cookie *http.Cookie, secure bool) {
	t.Helper()
	if cookie.Secure != secure || (secure && cookie.Name != "__Host-notities_flash") {
		t.Errorf("secure %v: cookie %s, Secure %v", secure, cookie.Name, cookie.Secure)
	}
}

// The flash cookie is not signed, so its undo button may only take a note
// out of the archive, never post to another address.
func TestFlashUndoOnlyUnarchives(t *testing.T) {
	for _, undo := range []string{"/notes/12/delete", "/settings", "//evil.example/x", "/notes/1/archive/../delete"} {
		f := parseFlash(url.QueryEscape(url.Values{"text": {"Sessie verlopen"}, "undo": {undo}}.Encode()))
		if f == nil || f.Undo != nil {
			t.Errorf("undo %q: flash %+v", undo, f)
		}
	}
}

func TestMoveWithoutTargetIsAnError(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Los")
	_, body := app.post("/notes/move", url.Values{"id": {strconv.FormatInt(id, 10)}, "back": {"/unsorted"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="flash is-error"`, "Kies eerst waar")
}

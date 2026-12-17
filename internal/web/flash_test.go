package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

func TestFlashRoundTrip(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeFlash(recorder, flash{Text: "Gearchiveerd.", Undo: &undoAction{URL: "/notes/3/archive", Value: "0", Label: "Ongedaan maken"}})
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, cookie := range recorder.Result().Cookies() {
		request.AddCookie(cookie)
	}
	got := popFlash(httptest.NewRecorder(), request)
	if got == nil || got.Text != "Gearchiveerd." || got.Error || got.Undo == nil || got.Undo.URL != "/notes/3/archive" {
		t.Fatalf("flash = %+v", got)
	}
	if parseFlash("text%3D") != nil {
		t.Error("empty text should give no flash")
	}
}

func TestMoveWithoutTargetIsAnError(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Los")
	_, body := app.post("/notes/move", url.Values{"id": {strconv.FormatInt(id, 10)}, "back": {"/unsorted"}})
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="flash is-error"`, "Kies eerst waar")
}

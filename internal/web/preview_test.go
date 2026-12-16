package web

import (
	"net/http"
	"net/url"
	"testing"
)

func TestPreviewRendersLikeTheNotePage(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Verbouwing badkamer")
	form := url.Values{"title": {""}, "content": {"# Plan <b>\r\n\r\n- [ ] Tegels\r\n\r\nZie [[Verbouwing badkamer]] en ![foto](bijlage:foto.png)"}}
	status, body := app.post("/notes/preview", form)
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Plan &lt;b&gt;</h1>`,
		`type="checkbox"`, `href="/notes/1"`, `src="bijlage:foto.png"`)
}

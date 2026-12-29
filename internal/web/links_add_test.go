package web

import (
	"html"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAddLinkInTheBrowser(t *testing.T) {
	app := loggedIn(t)
	address := "http://127.0.0.1:1/recept?a=1&b=2" // at home, so Notities does not read it
	status, body := app.get(addLinkPath + "?title=Soep&url=" + url.QueryEscape(address))
	expectPage(t, status, body, http.StatusOK, `value="`+html.EscapeString(address)+`"`, "Soep")
	if strings.Contains(body, "javascript:") {
		t.Error("the window that the button opens does not need the button")
	}
	form := url.Values{"url": {address}, "title": {"Soep"}, "comment": {"voor  morgen"}, "tags": {"lekker, #snel"}}
	status, body = app.post(addLinkPath, form)
	expectPage(t, status, body, http.StatusOK, "Bewaard in Notities: Soep", "voor morgen", "#lekker", "#snel")
	_, body = app.post(addLinkPath, form)
	expectPage(t, status, body, http.StatusOK, "stond al in Notities: Soep. Je opmerking en tags zijn niet toegevoegd.")
}

func TestAddLinkKeepsAWrongForm(t *testing.T) {
	app := loggedIn(t)
	for want, form := range map[string]url.Values{
		"Dit is geen webadres":    {"url": {"javascript:alert(1)"}, "comment": {"bewaar mij"}},
		"“a/!” kan geen tag zijn": {"url": {"https://example.com"}, "tags": {"a/!"}, "comment": {"bewaar mij"}},
	} {
		status, body := app.post(addLinkPath, form)
		expectPage(t, status, body, http.StatusOK, want, `value="bewaar mij"`)
	}
}

func TestButtonForTheBookmarksBar(t *testing.T) {
	app := loggedIn(t)
	status, body := app.get(addLinkPath)
	expectPage(t, status, body, http.StatusOK, `href="javascript:`, strings.TrimPrefix(app.url, "http://")+addLinkPath+"?url=")
}

func TestLoginLeadsBackToTheLink(t *testing.T) {
	app := newTestApp(t)
	page := addLinkPath + "?url=" + url.QueryEscape("https://example.com/?a=1&b=2")
	status, body := app.get(page)
	action := "/login?back=" + url.QueryEscape(page)
	expectPage(t, status, body, http.StatusOK, `type="password"`, "/login?back=")
	status, body = app.post(action, url.Values{"password": {"fout"}})
	expectPage(t, status, body, http.StatusUnauthorized, "/login?back=")
	status, body = app.post(action, url.Values{"password": {testPassword}})
	expectPage(t, status, body, http.StatusOK, "Link bewaren", `value="https://example.com/?a=1&amp;b=2"`)
}

func TestLoginLeadsNowhereElse(t *testing.T) {
	for _, back := range []string{"https://evil.example/", "//evil.example/", "/\t/evil.example", "/settings", "/links/add"} {
		r, _ := http.NewRequest(http.MethodPost, "/login?back="+url.QueryEscape(back), nil)
		if got := pageAfterLogin(r); got != "" {
			t.Errorf("after login %q leads to %q", back, got)
		}
	}
}

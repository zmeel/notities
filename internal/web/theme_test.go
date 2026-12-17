package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestThemeButtonRemembersChoice(t *testing.T) {
	app := loggedIn(t)
	_, body := app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, `content="light dark"`, `value="dark"`, `value="light"`)
	status, body := app.post("/theme", url.Values{"theme": {"dark"}})
	expectPage(t, status, body, http.StatusOK, `theme-dark"`, `<meta name="color-scheme" content="dark">`)
	if strings.Contains(body, "#ffffff") {
		t.Error("a light theme colour is still offered in dark mode")
	}
	_, body = app.get("/settings")
	expectPage(t, http.StatusOK, body, http.StatusOK, `value="dark" checked`)
}

func TestSettingsCanFollowDeviceAgain(t *testing.T) {
	app := loggedIn(t)
	app.post("/theme", url.Values{"theme": {"light"}})
	status, body := app.post("/settings", url.Values{"preview": {"3"}, "theme": {""}})
	expectPage(t, status, body, http.StatusOK, `content="light dark"`, `value="" checked`)
	if strings.Contains(body, "theme-light") {
		t.Error("the theme choice was not removed")
	}
}

func TestBackToStaysInTheApp(t *testing.T) {
	cases := map[string]string{
		"":                                    "/",
		"http://notities.local/notes/3?x=1":   "/notes/3?x=1",
		"https://elders.example/search?q=a":   "/search?q=a",
		"http://notities.local//evil.example": "/",
		"http://notities.local/\\evil":        "/",
		"not a url %":                         "/",
	}
	for referer, want := range cases {
		r := httptest.NewRequest(http.MethodPost, "/theme", nil)
		r.Header.Set("Referer", referer)
		if got := backTo(r); got != want {
			t.Errorf("backTo(%q) = %q, want %q", referer, got, want)
		}
	}
}

package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestPagesNeedLogin(t *testing.T) {
	app := newTestApp(t)
	for _, path := range []string{"/", "/unsorted", "/search?q=x", "/import", "/topics/new"} {
		status, body := app.get(path)
		expectPage(t, status, body, http.StatusOK, `action="/login"`)
	}
}

func TestStaticFilesNeedNoLogin(t *testing.T) {
	app := newTestApp(t)
	status, body := app.get("/static/css/app.css")
	expectPage(t, status, body, http.StatusOK, ":root")
}

func TestWrongPassword(t *testing.T) {
	app := newTestApp(t)
	status, body := app.post("/login", url.Values{"password": {"fout"}})
	expectPage(t, status, body, http.StatusUnauthorized, "Dat wachtwoord klopt niet.")
}

func TestTooManyLoginAttempts(t *testing.T) {
	app := newTestApp(t)
	for range maxFailures {
		app.post("/login", url.Values{"password": {"fout"}})
	}
	status, body := app.post("/login", url.Values{"password": {testPassword}})
	expectPage(t, status, body, http.StatusTooManyRequests, "Te veel pogingen")
}

func TestLogout(t *testing.T) {
	app := loggedIn(t)
	app.post("/logout", nil)
	status, body := app.get("/")
	expectPage(t, status, body, http.StatusOK, `action="/login"`)
}

func TestCrossOriginPostIsRefused(t *testing.T) {
	app := loggedIn(t)
	req, _ := http.NewRequest(http.MethodPost, app.url+"/topics", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	status, _ := app.do(req, nil)
	if status != http.StatusForbidden {
		t.Errorf("status = %d, want 403", status)
	}
}

func TestLoginReadsNoLargeBody(t *testing.T) {
	app := newTestApp(t)
	big := url.Values{"password": {testPassword}, "filler": {strings.Repeat("x", maxLoginBody)}}
	status, _ := app.post("/login", big)
	if status != http.StatusUnauthorized {
		t.Errorf("a large login body gave status %d, want 401", status)
	}
}

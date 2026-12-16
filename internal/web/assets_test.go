package web

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func TestAssetVersionFollowsContent(t *testing.T) {
	first, _ := assetVersion(fstest.MapFS{"css/app.css": {Data: []byte("a")}})
	second, _ := assetVersion(fstest.MapFS{"css/app.css": {Data: []byte("b")}})
	if first == second || len(first) != 12 {
		t.Errorf("versions %q and %q should differ and be 12 characters", first, second)
	}
}

var stylesheetURL = regexp.MustCompile(`href="(/static/css/app\.css\?v=[0-9a-f]{12})"`)

func TestPagesUseVersionedAssets(t *testing.T) {
	app := newTestApp(t)
	_, body := app.get("/login")
	match := stylesheetURL.FindStringSubmatch(body)
	if match == nil {
		t.Fatal("login page has no versioned stylesheet link")
	}
	resp, err := app.client.Get(app.url + match[1])
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != versionedCache {
		t.Errorf("status %d, Cache-Control %q", resp.StatusCode, resp.Header.Get("Cache-Control"))
	}
}

func TestInstallFilesArePublic(t *testing.T) {
	app := newTestApp(t)
	for _, path := range []string{"/manifest.webmanifest", "/sw.js"} {
		resp, err := app.client.Get(app.url + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		html := strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html")
		if resp.StatusCode != http.StatusOK || html || strings.Contains(string(body), `"dev"`) {
			t.Errorf("%s: status %d, body %.80s", path, resp.StatusCode, body)
		}
	}
}

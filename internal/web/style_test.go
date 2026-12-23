package web

import (
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestStyleVeldgidsOnEveryPage(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/settings", url.Values{"preview": {"3"}, "style": {"veldgids"}})
	expectPage(t, status, body, http.StatusOK, `value="veldgids" checked`)
	for _, path := range []string{"/", "/login", "/notes/999"} {
		_, body = app.get(path)
		expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-veldgids `,
			`content="#f4f1e7"`, `content="#0d0d0b"`, "fonts/bricolage-grotesque.woff2", "fonts/newsreader.woff2")
		if strings.Contains(body, "instrument-sans") {
			t.Errorf("%s loads the font of the standard style", path)
		}
	}
}

func TestStandardStyleLoadsOneFont(t *testing.T) {
	_, body := loggedIn(t).get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-standard `, `content="#ffffff"`)
	if strings.Count(body, `rel="preload"`) != 1 || !strings.Contains(body, "fonts/instrument-sans.woff2") {
		t.Error("the standard style must preload only Instrument Sans")
	}
}

// The window colours are in Go and in the stylesheet; they must not drift apart.
func TestWindowColoursMatchStylesheet(t *testing.T) {
	css, err := os.ReadFile("static/css/app.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{styleStandard, styleVeldgids} {
		p := &page{Look: look{styleClass: style}}
		if want := "--color-bg: light-dark(" + p.LightColor() + ", " + p.DarkColor() + ");"; !strings.Contains(string(css), want) {
			t.Errorf("app.css has no %q for style %s", want, style)
		}
	}
}

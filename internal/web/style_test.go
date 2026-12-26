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

func TestStyleVeldglasComesOnTopOfVeldgids(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/settings", url.Values{"preview": {"3"}, "style": {"veldglas"}})
	expectPage(t, status, body, http.StatusOK, `value="veldglas" checked`)
	_, body = app.get("/login")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-veldgids glass style-veldglas `,
		`content="#fcf9f1"`, `content="#11120e"`, "fonts/newsreader.woff2")
	status, body = app.get("/static/img/contours.svg")
	expectPage(t, status, body, http.StatusOK, "<svg")
}

func TestStyleLiquidGlass(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/settings", url.Values{"preview": {"3"}, "style": {"liquid"}})
	expectPage(t, status, body, http.StatusOK, `value="liquid" checked`, `class="glass style-liquid `, "fonts/instrument-sans.woff2")
	if strings.Contains(body, "newsreader.woff2") {
		t.Error("Liquid Glass loads a font it does not use")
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
	for style, variable := range map[string]string{styleStandard: "--color-bg", styleVeldgids: "--color-bg", styleVeldglas: "--map", styleLiquid: "--surface"} {
		p := &page{Look: look{styleClass: style}}
		if want := variable + ": light-dark(" + p.LightColor() + ", " + p.DarkColor() + ");"; !strings.Contains(string(css), want) {
			t.Errorf("app.css has no %q for style %s", want, style)
		}
	}
}

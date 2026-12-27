package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/files"
	"github.com/zmeel/notities/internal/store"
	"github.com/zmeel/notities/internal/tiles"
)

const testRoute = `<gpx><wpt lat="52.005" lon="5.01"><name>Kerk &lt;b&gt;</name></wpt><trk><trkseg>
<trkpt lat="52" lon="5"><ele>10</ele><time>2026-05-01T10:00:00Z</time></trkpt>
<trkpt lat="52.1" lon="5.02"><ele>54</ele><time>2026-05-01T12:48:00Z</time></trkpt></trkseg></trk></gpx>`

// withFile is a note with one file, in an app with a map.
func withFile(t *testing.T, name, content string) (*testApp, int64) {
	t.Helper()
	var dir string
	app := loggedIn(t, func(cfg *Config, _ *store.Store) { dir, cfg.Tiles = cfg.FilesDir, testTiles(t) })
	hash, size, err := files.New(dir).Save(strings.NewReader(content))
	if err != nil {
		t.Fatal(err)
	}
	note := app.note(0, "Wandeling")
	_, err = app.store.AddAttachment(t.Context(), store.Attachment{NoteID: note, Filename: name, SHA256: hash, Size: size})
	if err != nil {
		t.Fatal(err)
	}
	return app, note
}

// testTiles is a map that is the same everywhere.
func testTiles(t *testing.T) *tiles.Store {
	t.Helper()
	osm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("\x89PNG kaart"))
	}))
	t.Cleanup(osm.Close)
	kept := tiles.New(t.TempDir())
	kept.Server = osm.URL
	return kept
}

func TestNoteShowsRoute(t *testing.T) {
	app, note := withFile(t, "Rondje.GPX", testRoute)
	for range 2 { // the second time from memory
		status, body := app.get(noteURL(note))
		expectPage(t, status, body, http.StatusOK, "11,2 km", "44 m", "54 m", "2 u 48 min", "Kerk &lt;b&gt;",
			`href="/tiles/11/`, "openstreetmap.org/copyright", "js/route.js", "route-profile", "Verplaatsen")
		if strings.Contains(body, "attachment-grid") {
			t.Error("the route also shows as an ordinary file")
		}
	}
	status, body := app.get("/tiles/12/2105/1351")
	expectPage(t, status, body, http.StatusOK, "\x89PNG kaart")
	for _, path := range []string{"/tiles/99/0/0", "/tiles/a/0/0"} {
		if status, _ := app.get(path); status != http.StatusNotFound {
			t.Errorf("%s: status %d", path, status)
		}
	}
}

func TestBrokenRouteIsAnOrdinaryFile(t *testing.T) {
	app, note := withFile(t, "kapot.gpx", "<gpx>")
	status, body := app.get(noteURL(note))
	expectPage(t, status, body, http.StatusOK, "attachment-grid", "kapot.gpx")
	if strings.Contains(body, "route.js") {
		t.Error("a broken file has a map")
	}
}

func TestTilesNeedLogin(t *testing.T) {
	if _, body := newTestApp(t).get("/tiles/1/0/0"); !strings.Contains(body, "Wachtwoord") {
		t.Error("the map is there without a login")
	}
}

func TestRouteTexts(t *testing.T) {
	for got, want := range map[string]string{
		distanceText(849.6): "850 m", distanceText(12449): "12,4 km",
		durationText(48 * time.Minute): "48 min", durationText(168 * time.Minute): "2 u 48 min",
	} {
		if got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}

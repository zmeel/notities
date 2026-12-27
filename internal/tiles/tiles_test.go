package tiles

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const png = "\x89PNG made up"

// testServer counts what it is asked, and answers with status.
func testServer(t *testing.T) (s *Store, asked *[]string, status *int) {
	t.Helper()
	asked, status = new([]string), new(int)
	*status = http.StatusOK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.URL.Path+" "+r.UserAgent()+r.Referer())
		w.WriteHeader(*status)
		_, _ = w.Write([]byte(png))
	}))
	t.Cleanup(ts.Close)
	s = New(t.TempDir())
	s.Server = ts.URL
	return s, asked, status
}

func TestTileIsKept(t *testing.T) {
	s, asked, status := testServer(t)
	path, old := filepath.Join(s.Dir, "3", "4", "2.png"), time.Now().Add(-time.Hour)
	get := func(want int) {
		if tile, err := s.Tile(t.Context(), 3, 4, 2); err != nil || string(tile) != png || len(*asked) != want {
			t.Errorf("tile %q, %v, asked %v; want %d times", tile, err, *asked, want)
		}
	}
	get(1)
	get(1)
	_ = os.Chtimes(path, old, old)
	*status = http.StatusTeapot
	get(2) // the old one will do
	*status = http.StatusOK
	get(3) // and now there is a new one
	info, err := os.Stat(path)
	if err != nil || time.Until(info.ModTime()) < minFresh-time.Minute || (*asked)[0] != "/3/4/2.png "+userAgent {
		t.Errorf("kept as %v, %v; asked %v", info, err, *asked)
	}
}

func TestNoTile(t *testing.T) {
	s, asked, status := testServer(t)
	for _, at := range [][3]int{{-1, 0, 0}, {20, 0, 0}, {2, 4, 0}, {2, 0, -1}} {
		if _, err := s.Tile(t.Context(), at[0], at[1], at[2]); !errors.Is(err, ErrNoTile) {
			t.Errorf("%v: %v", at, err)
		}
	}
	*status = http.StatusForbidden
	if tile, err := s.Tile(t.Context(), 1, 0, 0); err == nil || tile != nil || len(*asked) != 1 {
		t.Errorf("a refusal gave %q, %v", tile, err)
	}
}

func TestClean(t *testing.T) {
	s, _, _ := testServer(t)
	if err := New(filepath.Join(s.Dir, "none")).Clean(time.Now()); err != nil {
		t.Errorf("no folder yet: %v", err)
	}
	_, _ = s.Tile(t.Context(), 1, 0, 0)
	_, _ = s.Tile(t.Context(), 1, 1, 0)
	old := time.Now().Add(-keepOld - time.Hour)
	_ = os.Chtimes(filepath.Join(s.Dir, "1", "0", "0.png"), old, old)
	if err := s.Clean(time.Now().Add(-keepOld)); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(s.Dir, "1", "*", "*")); len(left) != 1 {
		t.Errorf("left: %v", left)
	}
}

func TestFreshFor(t *testing.T) {
	for header, want := range map[string]time.Duration{"": minFresh, "max-age=60": minFresh,
		"public, max-age=1209600": 14 * 24 * time.Hour, "max-age=999999999": maxFresh} {
		if got := freshFor(header); got != want {
			t.Errorf("%q: %v, want %v", header, got, want)
		}
	}
}

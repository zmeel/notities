package web

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

const (
	testPassword  = "geheim"
	testAPIToken  = "links-token-voor-de-tests-0123456789" // for /api/links
	testLogToken  = "log-token-voor-de-tests-abcdefghijk"  // for /api/log
	testLogToken2 = "tweede-log-token-voor-tests-9876543"  // a second app on /api/log
)

// testApp is a running server with a browser-like client that keeps cookies.
type testApp struct {
	t       *testing.T
	url     string
	client  *http.Client
	store   *store.Store
	uploads string
	photos  string // the photo library of the test
}

// newTestApp starts a server; adjust can change its settings first.
func newTestApp(t *testing.T, adjust ...func(*Config, *store.Store)) *testApp {
	t.Helper()
	dir := t.TempDir()
	st := testStore(t, dir)
	cfg := testConfig(dir)
	for _, change := range adjust {
		change(&cfg, st)
	}
	mkdirErr := os.MkdirAll(cfg.PhotosDir, 0o755)
	srv, err := New(cfg, st)
	if err = errors.Join(mkdirErr, err); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	return &testApp{t: t, url: ts.URL, client: &http.Client{Jar: jar}, store: st, uploads: cfg.UploadDir,
		photos: cfg.PhotosDir}
}

func testStore(t *testing.T, dir string) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(dir, "notities.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// testConfig has both API routes on and reaches the test's own web sites.
func testConfig(dir string) Config {
	return Config{Password: testPassword, UploadDir: filepath.Join(dir, "uploads"),
		FilesDir: filepath.Join(dir, "files"), MaxUpload: 10 << 20, LinksToken: testAPIToken,
		LogTokens: []string{testLogToken, testLogToken2}, PhotosDir: filepath.Join(dir, "photos"),
		LinkClient: &http.Client{Timeout: linkFetchTimeout}}
}

// loggedIn returns a test app with an active session.
func loggedIn(t *testing.T, adjust ...func(*Config, *store.Store)) *testApp {
	t.Helper()
	app := newTestApp(t, adjust...)
	status, body := app.post("/login", url.Values{"password": {testPassword}})
	if status != http.StatusOK || !strings.Contains(body, "Uitloggen") {
		t.Fatalf("login failed: status %d", status)
	}
	return app
}

func (a *testApp) get(path string) (int, string) {
	a.t.Helper()
	return a.do(http.NewRequest(http.MethodGet, a.url+path, nil))
}

func (a *testApp) post(path string, form url.Values) (int, string) {
	a.t.Helper()
	req, err := http.NewRequest(http.MethodPost, a.url+path, strings.NewReader(form.Encode()))
	if err == nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return a.do(req, err)
}

func (a *testApp) do(req *http.Request, err error) (int, string) {
	a.t.Helper()
	if err != nil {
		a.t.Fatal(err)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

// expectPage checks the status and that the body contains every text.
func expectPage(t *testing.T, status int, body string, wantStatus int, texts ...string) {
	t.Helper()
	if status != wantStatus {
		t.Errorf("status = %d, want %d", status, wantStatus)
	}
	for _, text := range texts {
		if !strings.Contains(body, text) {
			t.Errorf("page does not contain %q", text)
		}
	}
}

func (a *testApp) topic(parentID int64, name string) int64 {
	a.t.Helper()
	id, err := a.store.CreateTopic(context.Background(), parentID, name, "")
	if err != nil {
		a.t.Fatal(err)
	}
	return id
}

func (a *testApp) note(topicID int64, content string) int64 {
	a.t.Helper()
	id, err := a.store.CreateNote(context.Background(), store.NoteInput{
		TopicID: topicID, Content: content, Tags: markdown.Tags(content),
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return id
}

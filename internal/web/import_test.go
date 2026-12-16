package web

import (
	"bytes"
	"database/sql"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const memosFixture = `
INSERT INTO user (id, username, role, password_hash) VALUES (1, 'eigenaar', 'ADMIN', 'x');
INSERT INTO memo (id, uid, creator_id, created_ts, updated_ts, row_status, content, pinned, payload) VALUES
 (1, 'm1', 1, 1700000000, 1700000100, 'NORMAL', 'Tomatensoep #recepten', 0, '{"tags":["recepten"]}'),
 (2, 'm2', 1, 1700000200, 1700000200, 'NORMAL', 'Dakgoot #huis/klussen', 0, '{"tags":["huis/klussen"]}'),
 (3, 'm3', 1, 1700000300, 1700000300, 'NORMAL', 'Zomaar iets', 0, '{}');
`

// memosFile builds a small Memos v0.31.0 database and returns its bytes.
func memosFile(t *testing.T) []byte {
	t.Helper()
	schema := readFile(t, filepath.Join("..", "memos", "testdata", "memos-v0.31.0.sql"))
	path := filepath.Join(t.TempDir(), "memos_prod.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(schema) + memosFixture); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	return readFile(t, path)
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func (a *testApp) upload(path string, content []byte) (int, string) {
	a.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("file", "memos_prod.db")
	_, _ = part.Write(content)
	_ = form.Close()
	req, err := http.NewRequest(http.MethodPost, a.url+path, &body)
	if err == nil {
		req.Header.Set("Content-Type", form.FormDataContentType())
	}
	return a.do(req, err)
}

var tokenInPage = regexp.MustCompile(`name="token" value="([0-9a-f]{64})"`)

func TestImportFromMemos(t *testing.T) {
	app := loggedIn(t)
	status, body := app.upload("/import/preview", memosFile(t))
	expectPage(t, status, body, http.StatusOK, "<strong>3</strong> memo's worden notities", "#huis/klussen", `value="Huis/Klussen"`)
	match := tokenInPage.FindStringSubmatch(body)
	if match == nil {
		t.Fatal("no upload token in preview")
	}
	form := url.Values{
		"token": {match[1]}, "creator": {"1"},
		"tag": {"huis/klussen", "recepten"}, "choice": {"new", ""}, "path": {"Huis/Klussen", "Recepten"},
	}
	status, body = app.post("/import/run", form)
	expectPage(t, status, body, http.StatusOK, "<strong>3</strong> notities geïmporteerd", "Ongesorteerd bekijken (2)")
	if entries, _ := os.ReadDir(app.uploads); len(entries) != 0 {
		t.Errorf("uploaded file was not removed: %d files left", len(entries))
	}
}

func TestImportRejectsOtherFiles(t *testing.T) {
	app := loggedIn(t)
	status, body := app.upload("/import/preview", []byte("geen database"))
	expectPage(t, status, body, http.StatusOK, "geen database van Memos")
	status, body = app.post("/import/run", url.Values{"token": {"../../etc/passwd"}})
	expectPage(t, status, body, http.StatusOK, "Upload het bestand opnieuw.")
}

package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// addPhotos puts files in the test's photo library.
func (a *testApp) addPhotos(files map[string]string) {
	a.t.Helper()
	for name, content := range files {
		full := filepath.Join(a.photos, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			a.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			a.t.Fatal(err)
		}
	}
}

// photoResponse fetches a photo with its headers.
func (a *testApp) photoResponse(path string) (string, http.Header) {
	a.t.Helper()
	response, err := a.client.Get(a.url + path)
	if err != nil {
		a.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		a.t.Fatal(err)
	}
	return string(body), response.Header
}

func photoApp(t *testing.T) *testApp {
	app := loggedIn(t)
	app.addPhotos(map[string]string{
		"Reis 2023/IMG_1.HEIC":                               "heic",
		"Reis 2023/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_XL.jpg": "groot",
		"Reis 2023/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_SM.jpg": "klein",
		"Reis 2023/lijst.txt":                                "tekst",
	})
	return app
}

func TestPhotoFolders(t *testing.T) {
	app := photoApp(t)
	status, body := app.get("/photos/")
	expectPage(t, status, body, http.StatusOK, "<h1 class=\"page-title\">Photos</h1>", `href="/photos/Reis%202023"`)
	status, body = app.get("/photos/Reis%202023")
	expectPage(t, status, body, http.StatusOK, `<h1 class="page-title">Reis 2023</h1>`,
		`src="/photos/Reis%202023/IMG_1.HEIC?size=small"`,
		`data-photo-insert="![IMG_1](/photos/Reis%202023/IMG_1.HEIC)"`, `href="/photos/">Photos</a>`)
	if strings.Contains(body, "lijst.txt") || strings.Contains(body, "@eaDir") {
		t.Error("the folder shows a file that is no photo, or a hidden folder")
	}
	_, body = app.get("/photos/Reis%202023?picker=1")
	if strings.Contains(body, "<html") || !strings.Contains(body, `<span aria-current="page">Reis 2023</span>`) {
		t.Errorf("the picker gets more or less than the folder: %.200s", body)
	}
}

func TestSendPhotoInSizes(t *testing.T) {
	app := photoApp(t)
	for query, want := range map[string]string{"": "groot", "?size=small": "klein",
		"?size=medium": "heic", "?size=original": "heic"} {
		if body, _ := app.photoResponse("/photos/Reis%202023/IMG_1.HEIC" + query); body != want {
			t.Errorf("size %q: got %q, want %q", query, body, want)
		}
	}
	_, header := app.photoResponse("/photos/Reis%202023/IMG_1.HEIC")
	if got := header.Get("Content-Type"); got != "image/jpeg" {
		t.Errorf("content type of the large version = %q", got)
	}
}

func TestPhotosStayInTheLibrary(t *testing.T) {
	app := photoApp(t)
	for _, path := range []string{"/photos/Reis%202023/lijst.txt", "/photos/..%2f..%2fetc%2fpasswd",
		"/photos/Reis%202023/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_XL.jpg", "/photos/bestaat-niet.jpg"} {
		if status, _ := app.get(path); status != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, status)
		}
	}
}

func TestPhotoPickerOnlyWithLibrary(t *testing.T) {
	app := photoApp(t)
	_, body := app.get("/notes/new")
	expectPage(t, http.StatusOK, body, http.StatusOK, "data-photo-picker", "data-photo-dialog")
	cfg := testConfig(t.TempDir())
	cfg.PhotosDir = ""
	without := httptest.NewServer(app.server(cfg))
	t.Cleanup(without.Close)
	response, err := app.client.Get(without.URL + "/notes/new")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if strings.Contains(string(page), "data-photo-picker") || !strings.Contains(string(page), "Uitloggen") {
		t.Error("the editor offers Photos without a library, or the session did not carry over")
	}
}

func TestLinkedPhotosAreImages(t *testing.T) {
	app := photoApp(t)
	app.addImages(app.note(0, "# Bijlage\nFoto"), 1)
	app.note(0, "# Op reis\n![IMG_1](/photos/Reis%202023/IMG_1.HEIC)\n![IMG_1](/photos/Reis%202023/IMG_1.HEIC)")
	status, body := app.get("/images")
	expectPage(t, status, body, http.StatusOK, "2 afbeeldingen uit je notities",
		`<a href="/photos/Reis%202023/IMG_1.HEIC" target="_blank" rel="noopener"><img src="/photos/Reis%202023/IMG_1.HEIC?size=medium"`,
		`class="image-note" href="/notes/2">Op reis</a>`)
	app.post("/settings", url.Values{"preview": {"3"}, "row-image": {"1"}})
	_, body = app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, `src="/photos/Reis%202023/IMG_1.HEIC?size=medium" alt="Uit Op reis"`)
}

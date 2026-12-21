package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/photos"
)

// datedPhotoApp has photos of three days, in folders below each other, and
// the list of when they were taken.
func datedPhotoApp(t *testing.T) *testApp {
	t.Helper()
	app := loggedIn(t)
	app.addPhotos(map[string]string{
		"Reis/dag 1/IMG_20261218_090000.jpg": "a", "Reis/IMG_20261219_100000.jpg": "b",
		"IMG_20261219_120000.jpg": "c", "Thuis/IMG_20261220_080000.jpg": "d",
	})
	library, err := photos.Open(app.photos)
	if err != nil {
		t.Fatal(err)
	}
	defer library.Close()
	if err := photos.NewIndex(library, app.store).Update(t.Context()); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestPhotosByDateInAllFolders(t *testing.T) {
	app := datedPhotoApp(t)
	status, body := app.get("/photos/?from=2026-12-18&to=2026-12-19")
	expectPage(t, status, body, http.StatusOK, "3 foto&#39;s in deze periode", "vrijdag 18 december 2026",
		`data-photo-insert="![IMG_20261218_090000](/photos/Reis/dag%201/IMG_20261218_090000.jpg)"`,
		`<a class="image-note" href="/photos/Reis/dag%201" data-photo-nav>dag 1</a>`,
		`value="2026-12-18"`, `<a href="/photos/" data-photo-nav>Wis filter</a>`)
	newest, oldest := strings.Index(body, "IMG_20261219_120000"), strings.Index(body, "IMG_20261218_090000")
	if newest > oldest || strings.Contains(body, "IMG_20261220") || strings.Contains(body, `class="photo-folders"`) {
		t.Error("want the newest photo first, no photo of another day, and no folders")
	}
}

func TestPhotosByDateInOneFolder(t *testing.T) {
	app := datedPhotoApp(t)
	_, body := app.get("/photos/Reis?from=2026-12-01&picker=1")
	expectPage(t, http.StatusOK, body, http.StatusOK, "2 foto&#39;s in deze periode", `action="/photos/Reis"`)
	if strings.Contains(body, "<html") || strings.Contains(body, "IMG_20261219_120000") {
		t.Error("the picker shows a whole page, or a photo outside the folder")
	}
	_, body = app.get("/photos/Reis?from=2025-01-01&to=2025-01-31")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Geen foto's gevonden.")
}

func TestPhotoFilterReadsPeriod(t *testing.T) {
	for query, want := range map[string]string{
		"from=2026-12-20&to=2026-12-01": "2026-12-01 2026-12-20", "from=2026-12-20": "2026-12-20 ",
		"from=gisteren&to=2026-13-01": " ", "from=&to=": " ",
	} {
		values, _ := url.ParseQuery(query)
		f := newPhotoFilter("", values)
		if got := f.From + " " + f.To; got != want || f.On() != (want != " ") {
			t.Errorf("%s: period %q, on %v; want %q", query, got, f.On(), want)
		}
	}
}

func TestPhotoPeriods(t *testing.T) {
	f := photoFilter{Folder: "Reis", From: "2026-12-26", To: "2027-01-01"}
	periods := f.periodsAt(time.Date(2027, 1, 1, 12, 0, 0, 0, time.Local))
	for i, want := range []string{"2027-01-01", "2026-12-26", "2027-01-01"} {
		if got := periods[i]; got.URL != "/photos/Reis?from="+want+"&to=2027-01-01" || got.Current != (i == 1) {
			t.Errorf("period %q = %+v, want it to start on %s", got.Label, got, want)
		}
	}
}

func TestPhotoFolderOf(t *testing.T) {
	for p, want := range map[string]string{"a.jpg": "Photos", "Reis/dag 1/a.jpg": "dag 1", "2026/a.jpg": "2026",
		"Telefoon/2026/12/a.jpg": "2026/12"} {
		if got := photoFolderOf(p).Name; got != want {
			t.Errorf("folder of %s = %q, want %q", p, got, want)
		}
	}
}

func TestPhotoPickerIsOutsideTheNoteForm(t *testing.T) {
	_, body := photoApp(t).get("/notes/new")
	form := body[strings.Index(body, `class="editor"`):]
	if dialog := strings.Index(form, "data-photo-dialog"); dialog < strings.Index(form, "</form>") {
		t.Error("the photo dialog is in the note form, where its own form cannot work")
	}
}

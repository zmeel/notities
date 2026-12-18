package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// addImages gives a note n images, the last one the newest.
func (a *testApp) addImages(noteID int64, n int) {
	a.t.Helper()
	for i := range n {
		file := store.Attachment{NoteID: noteID, Filename: fmt.Sprintf("foto%d.jpg", i), MimeType: "image/jpeg",
			SHA256: fmt.Sprintf("%064d", i), CreatedAt: time.Unix(int64(1_700_000_000+i), 0)}
		if _, err := a.store.AddAttachment(a.t.Context(), file); err != nil {
			a.t.Fatal(err)
		}
	}
}

func TestHomeShowsImagesOfTheDay(t *testing.T) {
	app := loggedIn(t)
	app.addImages(app.note(0, "# Vakantie\nFoto's"), 8)
	app.post("/settings", url.Values{"preview": {"3"}, "row-image": {"1"}})
	_, body := app.get("/")
	panel := body[strings.Index(body, "<h2>Afbeeldingen"):]
	panel = panel[:strings.Index(panel, "</section>")]
	if got := strings.Count(panel, "<img"); got != imagesOnHome {
		t.Errorf("the panel has %d images, want %d", got, imagesOnHome)
	}
	expectPage(t, http.StatusOK, panel, http.StatusOK, `alt="Uit Vakantie"`, `href="/images">Alle afbeeldingen`)
}

func TestImagesPageShowsNewestFirstWithMore(t *testing.T) {
	app := loggedIn(t)
	app.addImages(app.note(0, "# Vakantie\nFoto's"), imagesPerPage+5)
	status, body := app.get("/images")
	expectPage(t, status, body, http.StatusOK, fmt.Sprintf("%d afbeeldingen uit je notities", imagesPerPage+5),
		`class="image-note" href="/notes/1">Vakantie</a>`,
		fmt.Sprintf(`href="/images?count=%d#afbeelding-%d">Meer afbeeldingen`, 2*imagesPerPage, imagesPerPage))
	expectInOrder(t, body, fmt.Sprintf("foto%d.jpg", imagesPerPage+4), fmt.Sprintf("foto%d.jpg", imagesPerPage+3))
	if got := strings.Count(body, `class="image-note"`); got != imagesPerPage {
		t.Errorf("first page shows %d images, want %d", got, imagesPerPage)
	}
	_, body = app.get(fmt.Sprintf("/images?count=%d", 2*imagesPerPage))
	if strings.Count(body, `class="image-note"`) != imagesPerPage+5 || strings.Contains(body, "Meer afbeeldingen") {
		t.Error("the second page does not show all images, or still offers more")
	}
}

func TestImagesPageWithoutImages(t *testing.T) {
	_, body := loggedIn(t).get("/images")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Er zijn nog geen afbeeldingen.")
}

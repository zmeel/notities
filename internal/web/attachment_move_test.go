package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// attachedNote makes a note with one uploaded image in its text, and an
// empty second note to move it to.
func attachedNote(t *testing.T) (*testApp, int64) {
	app := loggedIn(t)
	app.postNote("/notes", map[string]string{"content": "# Bonnen\nKijk:"}, upload{"foto.png", pngHeader})
	return app, app.note(app.topic(0, "Huis"), "# Keuken\nDe nieuwe keuken.")
}

func TestMovePageOffersOtherNotes(t *testing.T) {
	app, _ := attachedNote(t)
	status, body := app.get("/attachments/1/move")
	expectPage(t, status, body, http.StatusOK, "<h1 class=\"page-title\">Bijlage verplaatsen</h1>", "foto.png",
		`Nu bij <a href="/notes/1">Bonnen</a>`, `href="/notes/2">Keuken</a>`, `<span class="move-target-place">Huis</span>`,
		`<input type="hidden" name="note" value="2">`)
	if strings.Contains(body, `name="note" value="1"`) {
		t.Error("the page offers the note the attachment is in")
	}
	_, body = app.get("/attachments/1/move?q=keuken")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Gevonden", `value="keuken"`, `name="note" value="2"`)
	_, body = app.get("/attachments/1/move?q=onbekend")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Geen andere notities gevonden met “onbekend”.")
}

func TestMoveAttachmentCarriesItsLink(t *testing.T) {
	app, to := attachedNote(t)
	status, body := app.post("/attachments/1/move", url.Values{"note": {"2"}})
	expectPage(t, status, body, http.StatusOK, "Bijlage “foto.png” is verplaatst naar “Keuken”.")
	from, _ := app.store.Note(t.Context(), 1)
	moved, _ := app.store.Note(t.Context(), to)
	if strings.Contains(from.Content, "/files/1/") || !strings.HasSuffix(moved.Content, "\n\n![foto.png](/files/1/foto.png)") {
		t.Errorf("old text %q, new text %q", from.Content, moved.Content)
	}
	if list, _ := app.store.Attachments(t.Context(), to); len(list) != 1 {
		t.Errorf("the new note has %d attachments, want 1", len(list))
	}
}

func TestMoveAttachmentRefusesBadTargets(t *testing.T) {
	app, _ := attachedNote(t)
	links, err := app.store.CreateLinkNote(t.Context(), 0, "Links")
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"1", "99", "", strconv.FormatInt(links, 10)} {
		if status, _ := app.post("/attachments/1/move", url.Values{"note": {target}}); status != http.StatusNotFound {
			t.Errorf("target %q: status %d, want 404", target, status)
		}
	}
	if file, _ := app.store.Attachment(t.Context(), 1); file.NoteID != 1 {
		t.Errorf("the attachment moved to note %d", file.NoteID)
	}
}

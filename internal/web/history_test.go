package web

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

func TestHistoryShowsAndRestoresVersions(t *testing.T) {
	app := loggedIn(t)
	id := app.restedNote("Boodschappen\n- melk\n- brood")
	if err := app.store.UpdateNote(t.Context(), id, store.NoteInput{Content: "Boodschappen\n- melk\n- kaas"}); err != nil {
		t.Fatal(err)
	}
	status, body := app.get(fmt.Sprintf("/notes/%d/history", id))
	expectPage(t, status, body, http.StatusOK, "Huidige versie", fmt.Sprintf(`href="/notes/%d/history/1"`, id))
	status, body = app.get(fmt.Sprintf("/notes/%d/history/1", id))
	expectPage(t, status, body, http.StatusOK, `<del class="diff-line removed">- brood</del>`,
		`<ins class="diff-line added">- kaas</ins>`, "Deze versie terugzetten")
	status, body = app.post(fmt.Sprintf("/notes/%d/history/1/restore", id), nil)
	expectPage(t, status, body, http.StatusOK, "is teruggezet", "brood")
}

func TestVersionOfAnotherNoteIsNotFound(t *testing.T) {
	app := loggedIn(t)
	id := app.restedNote("a")
	_ = app.store.UpdateNote(t.Context(), id, store.NoteInput{Content: "b"})
	other := app.note(0, "ander")
	if status, _ := app.get(fmt.Sprintf("/notes/%d/history/1", other)); status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
}

// restedNote adds a note that was last changed an hour ago, so the next
// change keeps a version.
func (a *testApp) restedNote(content string) int64 {
	a.t.Helper()
	note := store.Note{Content: content, Source: "test", SourceID: content, UpdatedAt: time.Now().Add(-time.Hour)}
	err := a.store.Import(a.t.Context(), func(im *store.Importer) error {
		_, err := im.AddNote(a.t.Context(), note)
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
	notes, _ := a.store.AllNotes(a.t.Context())
	return notes[len(notes)-1].ID
}

package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// contact adds a contact as a sync does and returns the id of its note.
func (a *testApp) contact(topicID int64, name, card string) int64 {
	a.t.Helper()
	contact := store.Contact{Href: "/book/" + name, ETag: "1", Name: name, Phone: "06 12 34 56 78",
		VCard: "BEGIN:VCARD\nFN:" + name + "\n" + card + "END:VCARD\n"}
	if err := a.store.SaveContacts(context.Background(), topicID, []store.Contact{contact}); err != nil {
		a.t.Fatal(err)
	}
	notes, err := a.store.Notes(context.Background(), store.NoteFilter{TopicID: topicID})
	if err != nil {
		a.t.Fatal(err)
	}
	for _, note := range notes {
		if note.Title == name {
			return note.ID
		}
	}
	a.t.Fatal("the contact has no note")
	return 0
}

func TestContactPage(t *testing.T) {
	app := loggedIn(t)
	id := app.contact(app.topic(0, "Contacten"), "Sanne Voorbeeld", "TEL;CELL:+31 (0)6 12 34\nEMAIL:a&b@example.nl\n"+
		"URL:example.nl/fiets\nURL:javascript:alert(1)\nTITLE:Fietsenmaker\nORG:Wielerhuis\n")
	status, body := app.get(noteURL(id))
	expectPage(t, status, body, http.StatusOK, "Fietsenmaker · Wielerhuis", ">SV<", `href="tel:&#43;3161234"`,
		`href="mailto:a&amp;b@example.nl"`, `href="https://example.nl/fiets" target="_blank"`, "Contact verwijderen…")
	if strings.Contains(body, `href="javascript`) {
		t.Error("a script in the vCard became a link")
	}
}

func TestContactListFiltersOnTag(t *testing.T) {
	app := loggedIn(t)
	topic := app.topic(0, "Contacten")
	sanne := app.contact(topic, "Sanne Voorbeeld", "")
	app.contact(topic, "Anna Bedacht", "")
	app.post(noteURL(sanne), url.Values{"content": {"Belt liever.\n\n#fietsen"}, "topic": {"1"}})
	status, body := app.get(topicURL(topic))
	expectPage(t, status, body, http.StatusOK, "Anna Bedacht", "Sanne Voorbeeld", `href="tel:0612345678"`, "?tag=fietsen")
	if strings.Index(body, "Anna Bedacht") > strings.Index(body, "Sanne Voorbeeld") {
		t.Error("the contacts are not sorted by name")
	}
	_, body = app.get(topicURL(topic) + "?tag=fietsen")
	if strings.Contains(body, "Anna Bedacht") || !strings.Contains(body, "Sanne Voorbeeld") {
		t.Error("the filter on a tag does not work")
	}
}

func TestContactNeedsTheServerToBeDeleted(t *testing.T) {
	app := loggedIn(t)
	id := app.contact(app.topic(0, "Contacten"), "Sanne Voorbeeld", "")
	status, body := app.post(noteURL(id)+"/delete", nil)
	expectPage(t, status, body, http.StatusOK, "Verwijder dit contact daar")
	if _, err := app.store.Note(context.Background(), id); err != nil {
		t.Errorf("the contact is gone: %v", err)
	}
}

func TestContactEditorKeepsTheName(t *testing.T) {
	app := loggedIn(t)
	id := app.contact(app.topic(0, "Contacten"), "Sanne Voorbeeld", "")
	_, body := app.get(noteURL(id) + "/edit")
	if strings.Contains(body, `id="note-title"`) || !strings.Contains(body, "Deze tekst en tags blijven in Notities") {
		t.Error("the editor of a contact offers to change the name")
	}
	status, body := app.post(noteURL(id), url.Values{"content": {"Belt liever."}, "topic": {"1"}})
	expectPage(t, status, body, http.StatusOK, "Sanne Voorbeeld", "Belt liever.")
}

func TestExportHasContactDetails(t *testing.T) {
	app := loggedIn(t)
	app.contact(app.topic(0, "Contacten"), "Sanne Voorbeeld", "TEL;CELL:06 12 34 56 78\n")
	notes, err := app.store.AllNotes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{store: app.store}
	if err := server.writeOutContacts(context.Background(), notes); err != nil {
		t.Fatal(err)
	}
	if notes[0].Content != "- Mobiel: 06 12 34 56 78" {
		t.Errorf("content = %q", notes[0].Content)
	}
}

func TestSyncProblemNamesTheCertificate(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	for check, want := range map[bool]string{true: "CERT_CHECK=off", false: "logboek"} {
		client, err := dav.New(server.URL, "sanne", "geheim", check)
		if err != nil {
			t.Fatal(err)
		}
		_, err = client.AddressBooks(context.Background())
		if got := syncProblem(err, "NOTITIES_CONTACTS"); !strings.Contains(got, want) {
			t.Errorf("check %v: %q does not contain %q", check, got, want)
		}
	}
}

func TestSyncWithoutServerIsNotFound(t *testing.T) {
	app := loggedIn(t)
	status, _ := app.post("/contacts/sync", nil)
	if status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
}

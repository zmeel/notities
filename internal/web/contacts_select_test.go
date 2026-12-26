package web

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// lockedBook refuses to delete Tom.
type lockedBook struct{ fakeBook }

func (b lockedBook) Delete(ctx context.Context, href, etag string) error {
	if href == "/book/tom.vcf" {
		return dav.ErrReadOnly
	}
	return b.fakeBook.Delete(ctx, href, etag)
}

// threeContacts has a server with Eva, Sanne and Tom, and returns the ids of
// their notes as form fields.
func threeContacts(t *testing.T) (*testApp, lockedBook, url.Values) {
	t.Helper()
	book := lockedBook{fakeBook{}}
	for _, name := range []string{"Eva", "Sanne", "Tom"} {
		book.fakeBook["/book/"+strings.ToLower(name)+".vcf"] = "BEGIN:VCARD\nFN:" + name + "\nEND:VCARD\n"
	}
	app := loggedIn(t, func(cfg *Config, st *store.Store) { cfg.Contacts = contacts.NewSyncer(st, book) })
	app.post("/contacts/sync", nil)
	all, err := app.store.Contacts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(all))
	for id := range all {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	slices.SortFunc(ids, func(a, b string) int { return strings.Compare(nameOf(all, a), nameOf(all, b)) })
	return app, book, url.Values{"id": ids, "back": {"/archive"}}
}

func nameOf(all map[int64]store.Contact, id string) string {
	number, _ := strconv.ParseInt(id, 10, 64)
	return all[number].Name
}

func TestDeleteSeveralContacts(t *testing.T) {
	app, book, form := threeContacts(t)
	form["id"] = form["id"][:2]
	status, body := app.get("/contacts/delete?" + form.Encode())
	expectPage(t, status, body, http.StatusOK, "2 contacten verwijderen?", "Eva", "Sanne", "Ja, verwijder deze 2 contacten")
	if len(book.fakeBook) != 3 {
		t.Fatal("asking already deleted a contact")
	}
	status, body = app.post("/contacts/delete", form)
	expectPage(t, status, body, http.StatusOK, "2 contacten verwijderd uit Synology", "Eva", "Sanne")
	if len(book.fakeBook) != 1 {
		t.Errorf("%d contacts on the server, want 1", len(book.fakeBook))
	}
}

func TestDeleteGoesOnAfterARefusal(t *testing.T) {
	app, book, form := threeContacts(t)
	slices.Reverse(form["id"]) // Tom first
	status, body := app.post("/contacts/delete", form)
	expectPage(t, status, body, http.StatusOK, "2 van de 3 contacten verwijderd.", "alleen lezen")
	if _, there := book.fakeBook["/book/tom.vcf"]; !there || len(book.fakeBook) != 1 {
		t.Error("only Tom should be left")
	}
}

func TestArchiveSeveralContacts(t *testing.T) {
	app, book, form := threeContacts(t)
	status, body := app.post("/contacts/archive", form)
	expectPage(t, status, body, http.StatusOK, "3 contacten gearchiveerd.", "Eva", "Sanne", "Tom")
	app.post("/contacts/sync", nil)
	_, body = app.get("/archive")
	expectPage(t, http.StatusOK, body, http.StatusOK, "Eva", "Sanne", "Tom")
	if len(book.fakeBook) != 3 {
		t.Error("archiving changed the server")
	}
}

func TestNoContactsSelected(t *testing.T) {
	app, _, _ := threeContacts(t)
	for _, path := range []string{"/contacts/archive", "/contacts/delete"} {
		status, body := app.post(path, nil)
		expectPage(t, status, body, http.StatusOK, nothingSelected)
	}
	status, body := app.get("/contacts/delete")
	expectPage(t, status, body, http.StatusOK, nothingSelected)
}

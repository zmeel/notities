package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// fakeBook is a server with one address book; the ETag of a contact is its
// vCard.
type fakeBook map[string]string

func (b fakeBook) AddressBooks(context.Context) ([]dav.Book, error) {
	return []dav.Book{{Href: "/book/"}}, nil
}

func (b fakeBook) ETags(context.Context, string) (map[string]string, error) { return b, nil }

func (b fakeBook) Cards(_ context.Context, _ string, hrefs []string) ([]dav.Item, error) {
	var cards []dav.Item
	for _, href := range hrefs {
		if data, ok := b[href]; ok {
			cards = append(cards, dav.Item{Href: href, ETag: data, Data: data})
		}
	}
	return cards, nil
}

func (b fakeBook) Create(_ context.Context, href, data string) error {
	b[href] = data
	return nil
}

func (b fakeBook) Replace(_ context.Context, href, _, data string) error {
	b[href] = data
	return nil
}

func (b fakeBook) Delete(_ context.Context, href, _ string) error {
	delete(b, href)
	return nil
}

const sanneHref = "/book/sanne.vcf"

// contactsApp has a server with Sanne, and returns the address of her note.
func contactsApp(t *testing.T) (*testApp, fakeBook, string) {
	t.Helper()
	book := fakeBook{sanneHref: "BEGIN:VCARD\nFN:Sanne Voorbeeld\nN:Voorbeeld;Sanne;;;\nTEL;TYPE=CELL:06 1\n" +
		"item1.TEL:06 2\nitem1.X-ABLabel:Balie\nX-EIGEN:blijft\nEND:VCARD\n"}
	app := loggedIn(t, func(cfg *Config, st *store.Store) { cfg.Contacts = contacts.NewSyncer(st, book) })
	app.post("/contacts/sync", nil)
	contact, err := app.store.ContactByHref(context.Background(), sanneHref)
	if err != nil {
		t.Fatal(err)
	}
	return app, book, noteURL(contact.NoteID)
}

// sanneForm is the form as the page of Sanne sends it.
func sanneForm(book fakeBook) url.Values {
	return url.Values{"fingerprint": {contacts.Fingerprint(book[sanneHref])}, "given": {"Sanne"}, "family": {"Voorbeeld"},
		"tel-place": {"0", "1"}, "tel-label": {"mobile", "own"}, "tel-own": {"", "Balie"}, "tel-value": {"06 1", "06 2"}}
}

func TestEditContact(t *testing.T) {
	app, book, page := contactsApp(t)
	status, body := app.get(page + "/contact")
	expectPage(t, status, body, http.StatusOK, `value="Voorbeeld"`, `value="06 1"`, `<option value="own" selected>Balie`)
	form := sanneForm(book)
	form["tel-value"][0], form["family"] = "06 3", []string{"Nieuw"}
	status, body = app.post(page+"/contact", form)
	expectPage(t, status, body, http.StatusOK, "Opgeslagen in Synology.", "Sanne Nieuw", "06 3", "Balie")
	if !strings.Contains(book[sanneHref], "X-EIGEN:blijft") {
		t.Error("a line that Notities does not know is gone")
	}
	status, body = app.get(page + "/history")
	expectPage(t, status, body, http.StatusOK, "Gegevens in Synology", "Sanne Voorbeeld", "Terugzetten in Synology")
}

func TestMoreFieldsKeepWhatWasTyped(t *testing.T) {
	app, book, page := contactsApp(t)
	before := book[sanneHref]
	form := sanneForm(book)
	form.Set("job", "Bakker")
	form.Set("more", "tel")
	status, body := app.post(page+"/contact", form)
	expectPage(t, status, body, http.StatusOK, `value="Bakker"`, `name="tel-place" value="-1"`)
	if book[sanneHref] != before {
		t.Error("adding a field already saved the contact")
	}
}

func TestEditShowsProblems(t *testing.T) {
	app, book, page := contactsApp(t)
	form := sanneForm(book)
	form.Set("birthday", "gisteren")
	status, body := app.post(page+"/contact", form)
	expectPage(t, status, body, http.StatusOK, "Schrijf de verjaardag als", `value="gisteren"`)
	form = sanneForm(book)
	form.Set("org", "Wielerhuis")
	book[sanneHref] = strings.Replace(book[sanneHref], "06 1", "06 99", 1)
	status, body = app.post(page+"/contact", form)
	expectPage(t, status, body, http.StatusOK, "intussen ergens anders gewijzigd", `value="06 99"`, "Dit had je ingevuld", "Wielerhuis")
	if strings.Contains(book[sanneHref], "Wielerhuis") {
		t.Error("the newer version was overwritten")
	}
}

func TestNewContact(t *testing.T) {
	app, book, _ := contactsApp(t)
	status, body := app.get("/contacts/new")
	expectPage(t, status, body, http.StatusOK, "Nieuw contact", `name="book" value="/book/"`)
	uid := regexp.MustCompile(`name="uid" value="([^"]+)"`).FindStringSubmatch(body)[1]
	form := url.Values{"book": {"/book/"}, "uid": {uid}, "given": {"Eva"}, "adr-place": {"-1"}, "adr-label": {"home"},
		"adr-street": {"Laan 1"}, "adr-code": {"1234 AB"}, "adr-town": {"Oord"}, "adr-country": {""}}
	status, body = app.post("/contacts", form)
	expectPage(t, status, body, http.StatusOK, "Het contact staat nu ook in Synology.", "Adres privé", "1234 AB Oord")
	form.Set("job", "Bakker") // back in the browser, a change, and saved again
	status, body = app.post("/contacts", form)
	expectPage(t, status, body, http.StatusOK, "Dit contact was al gemaakt", "Dit had je ingevuld", "Bakker", "/contact\"")
	if len(book) != 2 {
		t.Errorf("%d contacts on the server, want 2", len(book))
	}
	status, body = app.post("/contacts", url.Values{"book": {"/book/"}, "uid": {dav.NewUID()}})
	expectPage(t, status, body, http.StatusOK, "Vul een naam, een bedrijf of een nummer in.")
}

func TestDeleteAndRestoreContact(t *testing.T) {
	app, book, page := contactsApp(t)
	status, body := app.get(page + "/delete")
	expectPage(t, status, body, http.StatusOK, "verdwijnt uit Synology Contacts")
	status, body = app.post(page+"/delete", nil)
	expectPage(t, status, body, http.StatusOK, "verwijderd uit Synology", "gearchiveerd", "staat niet meer in Synology")
	if len(book) != 0 {
		t.Fatal("the contact is still on the server")
	}
	status, body = app.post(page+"/contact/restore", url.Values{"version": {"1"}})
	expectPage(t, status, body, http.StatusOK, "teruggezet in Synology")
	if len(book) != 1 || strings.Contains(body, "gearchiveerd") {
		t.Error("the contact is not back")
	}
}

// twoBooks is a server with an address book that cannot be changed.
type twoBooks struct{ fakeBook }

func (twoBooks) AddressBooks(context.Context) ([]dav.Book, error) {
	return []dav.Book{{Href: "/book/", Name: "Team"}, {Href: "/mine/", Name: "Privé"}}, nil
}

func (twoBooks) Delete(context.Context, string, string) error { return dav.ErrReadOnly }

func TestRefusedDeleteNamesTheAddressBook(t *testing.T) {
	book := twoBooks{fakeBook{sanneHref: "BEGIN:VCARD\nFN:Sanne\nN:Sanne;;;;\nEND:VCARD\n"}}
	app := loggedIn(t, func(cfg *Config, st *store.Store) { cfg.Contacts = contacts.NewSyncer(st, book) })
	app.post("/contacts/sync", nil)
	contact, err := app.store.ContactByHref(context.Background(), sanneHref)
	if err != nil {
		t.Fatal(err)
	}
	status, body := app.get(noteURL(contact.NoteID))
	expectPage(t, status, body, http.StatusOK, "Staat in het adresboek Team in Synology")
	status, body = app.post(noteURL(contact.NoteID)+"/delete", nil)
	expectPage(t, status, body, http.StatusOK, "Dit contact staat in het adresboek Team. Synology weigert daar deze wijziging")
}

func TestChooseAddressBooks(t *testing.T) {
	book := twoBooks{fakeBook{sanneHref: "BEGIN:VCARD\nFN:Sanne\nN:Sanne;;;;\nEND:VCARD\n"}}
	app := loggedIn(t, func(cfg *Config, st *store.Store) { cfg.Contacts = contacts.NewSyncer(st, book) })
	app.post("/contacts/sync", nil)
	status, body := app.get("/settings")
	expectPage(t, status, body, http.StatusOK, "Adresboeken", `value="/book/" checked>Team`, `value="/mine/" checked>Privé`)
	status, body = app.post("/settings", url.Values{"preview": {"3"}, "choose-books": {"1"}, "book": {"/mine/"}})
	expectPage(t, status, body, http.StatusOK, "De instellingen zijn opgeslagen.", `value="/book/">Team`, `value="/mine/" checked>Privé`)
	app.post("/settings", url.Values{"preview": {"3"}}) // a page without the choice leaves it alone
	_, body = app.get("/settings")
	expectPage(t, http.StatusOK, body, http.StatusOK, `value="/book/">Team`)
	status, body = app.post("/settings/reset", nil)
	expectPage(t, status, body, http.StatusOK, `value="/book/" checked>Team`)
}

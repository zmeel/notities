package web

import (
	"cmp"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"

	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

func (s *Server) contactRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /contacts/sync", s.syncContacts)
	mux.HandleFunc("GET /contacts/new", s.withContacts(s.newContact))
	mux.HandleFunc("POST /contacts", s.withContacts(s.createContact))
	mux.HandleFunc("POST /contacts/archive", s.archiveContacts)
	mux.HandleFunc("GET /contacts/delete", s.withContacts(s.confirmDeleteContacts))
	mux.HandleFunc("POST /contacts/delete", s.withContacts(s.deleteContacts))
	mux.HandleFunc("GET /notes/{id}/contact", s.withContacts(s.editContact))
	mux.HandleFunc("POST /notes/{id}/contact", s.withContacts(s.updateContact))
	mux.HandleFunc("POST /notes/{id}/contact/restore", s.withContacts(s.restoreContact))
}

// withContacts answers "not found" when there is no server with contacts.
func (s *Server) withContacts(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Contacts == nil {
			s.fail(w, r, store.ErrNotFound)
			return
		}
		handler(w, r)
	}
}

// contactForm is the page to change a contact, or to make one: then its
// note has no id.
type contactForm struct {
	Note        store.Note
	Fingerprint string // of the details the form was made from
	Form        contacts.Form
	UID         string          // of a new contact, so sending the form twice makes one
	Books       []contacts.Book // for a new contact
	Book        string
	Problem     string
	Typed       []contacts.Field // what was filled in when someone else was first

	path trail
}

func (f contactForm) crumbs() trail { return f.path }

// Action is where the form is sent.
func (f contactForm) Action() string {
	if f.Note.ID == 0 {
		return "/contacts"
	}
	return noteURL(f.Note.ID) + "/contact"
}

// Lists are the parts of the form with several entries.
func (f contactForm) Lists() []contactFormList {
	return []contactFormList{
		{"tel", "Telefoon", "tel", phoneLabels(), f.Form.Phones},
		{"email", "E-mail", "email", placeLabels(), f.Form.Emails},
		{"adr", "Adres", "", placeLabels(), f.Form.Addresses},
		{"url", "Website", "url", nil, f.Form.Websites},
	}
}

// contactFormList is one such part; Name starts the names of its fields.
type contactFormList struct {
	Name    string
	Title   string
	Mode    string // the keyboard a phone shows
	Labels  []option
	Entries []contacts.Entry
}

func phoneLabels() []option {
	return []option{{Value: contacts.LabelMobile, Label: "Mobiel"}, {Value: contacts.LabelHome, Label: "Thuis"},
		{Value: contacts.LabelWork, Label: "Werk"}, {Value: contacts.LabelFax, Label: "Fax"}, {Value: contacts.LabelOther, Label: "Overig"}}
}

func placeLabels() []option {
	return []option{{Value: contacts.LabelHome, Label: "Privé"}, {Value: contacts.LabelWork, Label: "Werk"},
		{Value: contacts.LabelOther, Label: "Overig"}}
}

// Options are the labels for one entry, with the one it has selected. A
// label from another device is offered only where it is.
func (l contactFormList) Options(e contacts.Entry) []option {
	options := slices.Clone(l.Labels)
	if e.Own != "" {
		options = append(options, option{Value: contacts.LabelOwn, Label: e.Own})
	} else if e.Label == contacts.LabelFax && !slices.ContainsFunc(options, isFax) {
		options = append(options, option{Value: contacts.LabelFax, Label: "Fax"})
	}
	for i := range options {
		options[i].Selected = options[i].Value == e.Label
	}
	return options
}

func isFax(o option) bool { return o.Value == contacts.LabelFax }

// withRoom adds an empty entry to every list that has none, so there is
// always a place to type.
func withRoom(form contacts.Form) contacts.Form {
	form.Phones = withEmptyEntry(form.Phones, contacts.LabelMobile, false)
	form.Emails = withEmptyEntry(form.Emails, contacts.LabelHome, false)
	form.Addresses = withEmptyEntry(form.Addresses, contacts.LabelHome, false)
	form.Websites = withEmptyEntry(form.Websites, contacts.LabelOther, false)
	return form
}

func withEmptyEntry(entries []contacts.Entry, label string, always bool) []contacts.Entry {
	if len(entries) > 0 && !always {
		return entries
	}
	return append(entries, contacts.Entry{Place: contacts.NewEntry, Label: label})
}

// readContactForm reads what was filled in.
func readContactForm(r *http.Request) contacts.Form {
	return contacts.Form{
		Given: r.FormValue("given"), Family: r.FormValue("family"), Org: r.FormValue("org"),
		JobTitle: r.FormValue("job"), Nickname: r.FormValue("nickname"),
		Birthday: r.FormValue("birthday"), Note: r.FormValue("note"),
		Phones: readEntries(r, "tel"), Emails: readEntries(r, "email"),
		Addresses: readEntries(r, "adr"), Websites: readEntries(r, "url"),
	}
}

// readEntries reads the fields of one list: each has the same number of
// values, in the order of the page.
func readEntries(r *http.Request, name string) []contacts.Entry {
	at := func(field string, i int) string {
		if values := r.PostForm[name+"-"+field]; i < len(values) {
			return values[i]
		}
		return ""
	}
	var entries []contacts.Entry
	for i, place := range r.PostForm[name+"-place"] {
		number, err := strconv.Atoi(place)
		if err != nil || number < 0 {
			number = contacts.NewEntry
		}
		entries = append(entries, contacts.Entry{Place: number, Label: at("label", i), Own: at("own", i), Value: at("value", i),
			Street: at("street", i), PostalCode: at("code", i), Town: at("town", i), Country: at("country", i)})
	}
	return entries
}

// addEntry handles the buttons that add an empty line to a list, and
// reports whether one was pressed. They post the whole form, so they work
// without JavaScript and nothing that was typed gets lost.
func addEntry(r *http.Request, form *contacts.Form) bool {
	switch r.FormValue("more") {
	case "tel":
		form.Phones = withEmptyEntry(form.Phones, contacts.LabelMobile, true)
	case "email":
		form.Emails = withEmptyEntry(form.Emails, contacts.LabelHome, true)
	case "adr":
		form.Addresses = withEmptyEntry(form.Addresses, contacts.LabelHome, true)
	case "url":
		form.Websites = withEmptyEntry(form.Websites, contacts.LabelOther, true)
	default:
		return false
	}
	return true
}

func (s *Server) newContact(w http.ResponseWriter, r *http.Request) {
	s.showContactForm(w, r, contactForm{UID: dav.NewUID(), Form: withRoom(contacts.Form{})})
}

// showContactForm shows the form, with the address books for a new contact.
func (s *Server) showContactForm(w http.ResponseWriter, r *http.Request, form contactForm) {
	tree, err := s.store.Tree(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title, topicID := "Contact bewerken", form.Note.TopicID
	if form.Note.ID == 0 {
		status := s.cfg.Contacts.Status()
		title, topicID, form.Books = "Nieuw contact", status.TopicID, status.ShownBooks()
		form.path = topicCrumbs(tree, topicID)
	} else {
		form.path = noteCrumbs(tree, form.Note)
	}
	s.renderInTopic(w, r, "contact_form", title, topicID, form)
}

func (s *Server) createContact(w http.ResponseWriter, r *http.Request) {
	page := contactForm{UID: r.FormValue("uid"), Form: readContactForm(r), Book: r.FormValue("book")}
	if addEntry(r, &page.Form) {
		s.showContactForm(w, r, page)
		return
	}
	id, err := s.cfg.Contacts.Create(r.Context(), page.Book, page.UID, page.Form)
	if errors.Is(err, contacts.ErrExists) {
		s.showNewerContact(w, r, id, page.Form, err)
		return
	}
	if err != nil {
		page.Problem = writeProblem(err)
		s.showContactForm(w, r, page)
		return
	}
	s.setFlash(w, "Het contact staat nu ook in Synology.")
	redirect(w, r, noteURL(id))
}

func (s *Server) editContact(w http.ResponseWriter, r *http.Request) {
	page, ok := s.loadContactForm(w, r)
	if ok {
		s.showContactForm(w, r, page)
	}
}

// loadContactForm reads the contact in the URL into a form. When that fails
// it has already answered the request and returns false.
func (s *Server) loadContactForm(w http.ResponseWriter, r *http.Request) (contactForm, bool) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return contactForm{}, false
	}
	return s.contactFormOf(w, r, note)
}

// contactFormOf does the same for a note that is already loaded.
func (s *Server) contactFormOf(w http.ResponseWriter, r *http.Request, note store.Note) (contactForm, bool) {
	contact, err := s.store.Contact(r.Context(), note.ID)
	if err == nil && contact.Gone {
		s.setError(w, "Dit contact staat niet meer in Synology. Zet het bij Geschiedenis eerst terug.")
		redirect(w, r, noteURL(note.ID))
		return contactForm{}, false
	}
	form, formErr := contacts.FormOf(contact.VCard)
	if err = cmp.Or(err, formErr); err != nil {
		s.fail(w, r, err)
		return contactForm{}, false
	}
	return contactForm{Note: note, Fingerprint: contacts.Fingerprint(contact.VCard), Form: withRoom(form)}, true
}

func (s *Server) updateContact(w http.ResponseWriter, r *http.Request) {
	page, ok := s.loadContactForm(w, r)
	if !ok {
		return
	}
	page.Form, page.Fingerprint = readContactForm(r), r.FormValue("fingerprint")
	if addEntry(r, &page.Form) {
		s.showContactForm(w, r, page)
		return
	}
	s.saveContact(w, r, page)
}

func (s *Server) saveContact(w http.ResponseWriter, r *http.Request, page contactForm) {
	err := s.cfg.Contacts.Save(r.Context(), page.Note.ID, page.Fingerprint, page.Form)
	switch {
	case errors.Is(err, dav.ErrChanged):
		s.showNewerContact(w, r, page.Note.ID, page.Form, err)
	case err != nil:
		page.Problem = writeProblem(err)
		s.showContactForm(w, r, page)
	default:
		s.setFlash(w, "Opgeslagen in Synology.")
		redirect(w, r, noteURL(page.Note.ID))
	}
}

// showNewerContact shows the form with the details that were saved first,
// next to what was filled in now, and why that was not saved.
func (s *Server) showNewerContact(w http.ResponseWriter, r *http.Request, id int64, typed contacts.Form, reason error) {
	note, err := s.store.Note(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, ok := s.contactFormOf(w, r, note)
	if !ok {
		return
	}
	page.Problem = writeProblem(reason)
	page.Typed = typed.Fields()
	s.showContactForm(w, r, page)
}

// restoreContact puts an earlier version of a contact back in Synology.
func (s *Server) restoreContact(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	err := s.cfg.Contacts.Restore(r.Context(), note.ID, formID(r, "version"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if err != nil {
		s.setError(w, writeProblem(err))
	} else {
		s.setFlash(w, "Het contact is teruggezet in Synology.")
	}
	redirect(w, r, noteURL(note.ID))
}

// writeProblem explains why a change did not reach the server, and logs it.
func writeProblem(err error) string {
	switch {
	case errors.Is(err, contacts.ErrNoName):
		return "Vul een naam, een bedrijf of een nummer in."
	case errors.Is(err, contacts.ErrBirthday):
		return "Schrijf de verjaardag als 14-03-1986, of als 14-03 als je het jaar niet weet."
	}
	slog.Warn("change a contact on the server", "error", err)
	return serverProblem(err)
}

func serverProblem(err error) string {
	switch {
	case errors.Is(err, contacts.ErrExists):
		return "Dit contact was al gemaakt. Er is niets gewijzigd. Hieronder staat het zoals het in Synology staat; wijzig het hier."
	case errors.Is(err, contacts.ErrNotCopied):
		return "De wijziging staat in Synology, maar Notities kon die niet overnemen. Klik bij Contacten op Nu bijwerken."
	case errors.Is(err, dav.ErrChanged):
		return "Er is niets opgeslagen: dit contact is intussen ergens anders gewijzigd. Hieronder staan de nieuwste gegevens."
	case errors.Is(err, dav.ErrGone):
		return "Dit contact staat niet meer in Synology. Klik bij Contacten op Nu bijwerken."
	case errors.Is(err, dav.ErrReadOnly):
		return readOnlyProblem(err)
	}
	return "Opslaan is niet gelukt. " + syncProblem(err, "NOTITIES_CONTACTS")
}

// readOnlyProblem names the address book: an account can have several, and
// not be allowed to change them all.
func readOnlyProblem(err error) string {
	var refused *contacts.ReadOnlyError
	if !errors.As(err, &refused) || refused.Book == "" {
		return "Synology laat deze gebruiker het adresboek alleen lezen. Er is niets gewijzigd."
	}
	return "Dit contact staat in het adresboek " + refused.Book + ". Synology weigert daar deze wijziging. Er is niets gewijzigd."
}

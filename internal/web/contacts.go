package web

import (
	"context"
	"html/template"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/store"
)

// contactView is what the page of a contact shows above its text.
type contactView struct {
	Initials string
	About    string // the job and the company
	Rows     []contactRow
	Book     string // the address book; empty when there is only one
	Gone     bool   // no longer on the server
	NoteID   int64
}

// contactRow is one detail, such as a phone number that can be called.
type contactRow struct {
	Label    string
	Value    string
	Href     template.URL // empty when there is nothing to open
	External bool         // Href is another website
}

func (s *Server) contactView(ctx context.Context, noteID int64) (*contactView, error) {
	contact, err := s.store.Contact(ctx, noteID)
	if err != nil {
		return nil, err
	}
	details, err := contacts.Read(contact.VCard, time.Now())
	if err != nil {
		return nil, err
	}
	view := &contactView{Initials: initials(contact.Name), Gone: contact.Gone, NoteID: noteID}
	about := []string{details.JobTitle, details.Org}
	view.About = strings.Join(slices.DeleteFunc(about, func(part string) bool { return part == "" }), " · ")
	for _, field := range details.Fields {
		view.Rows = append(view.Rows, newContactRow(field))
	}
	if status := s.contactStatus(); len(status.Books) > 1 && !contact.Gone {
		view.Book = status.BookName(contact.Href)
	}
	return view, nil
}

// contactStatus is the state of the sync; empty when there is no server.
func (s *Server) contactStatus() contacts.Status {
	if s.cfg.Contacts == nil {
		return contacts.Status{}
	}
	return s.cfg.Contacts.Status()
}

func newContactRow(field contacts.Field) contactRow {
	row := contactRow{Label: field.Label, Value: field.Value}
	switch field.Kind {
	case contacts.Phone:
		row.Href = phoneURL(field.Value)
	case contacts.Email:
		row.Href = template.URL("mailto:" + url.PathEscape(field.Value)) //nolint:gosec // escaped, and the scheme is fixed
	case contacts.Website:
		row.Href, row.External = websiteURL(field.Value), true
	}
	return row
}

// phoneURL is a link that calls a number. Only digits and a plus are kept,
// so it cannot hold anything else.
func phoneURL(number string) template.URL {
	digits := strings.Map(func(r rune) rune {
		if r == '+' || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, strings.ReplaceAll(number, "(0)", ""))
	if digits == "" {
		return ""
	}
	return template.URL("tel:" + digits) //nolint:gosec // digits only
}

// websiteURL is the address of a website, also when it is written without
// https://. Anything that is not a website gets no link.
func websiteURL(value string) template.URL {
	if !strings.Contains(value, ":") {
		value = "https://" + value
	}
	parsed, err := url.Parse(value)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return template.URL(parsed.String()) //nolint:gosec // http and https only
}

// initials are the first letters of the first and the last word of a name.
func initials(name string) string {
	var letters []rune
	for _, word := range strings.Fields(name) {
		if first := []rune(word)[0]; unicode.IsLetter(first) || unicode.IsDigit(first) {
			letters = append(letters, unicode.ToUpper(first))
		}
	}
	if len(letters) > 2 {
		letters = []rune{letters[0], letters[len(letters)-1]}
	}
	return string(letters)
}

// contactHistory feeds the "contact-versions" template.
type contactHistory struct {
	NoteID   int64
	Versions []contactVersion
}

type contactVersion struct {
	ID      int64
	SavedAt time.Time
	Rows    []contacts.Field
}

// contactHistory returns the earlier details of a contact, or nil when it
// has none.
func (s *Server) contactHistory(ctx context.Context, noteID int64) (*contactHistory, error) {
	versions, err := s.store.ContactVersions(ctx, noteID)
	if err != nil || len(versions) == 0 {
		return nil, err
	}
	history := &contactHistory{NoteID: noteID}
	for _, v := range versions {
		form, err := contacts.FormOf(v.VCard)
		if err != nil {
			return nil, err
		}
		history.Versions = append(history.Versions, contactVersion{v.ID, v.SavedAt, form.Fields()})
	}
	return history, nil
}

// writeOutContacts puts the details of contacts at the top of their text,
// so an export has them too.
func (s *Server) writeOutContacts(ctx context.Context, notes []store.Note) error {
	all, err := s.store.Contacts(ctx)
	for i, note := range notes {
		if details, readErr := contacts.Read(all[note.ID].VCard, time.Now()); readErr == nil {
			notes[i].Content = strings.TrimSpace(details.Markdown() + "\n" + note.Content)
		}
	}
	return err
}

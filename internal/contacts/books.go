package contacts

import (
	"context"
	"slices"
	"strings"

	"github.com/zmeel/notities/internal/dav"
)

const (
	// settingHidden holds the addresses of the address books that are not
	// shown, one on each line, or noneHidden. Empty: the user did not choose.
	settingHidden = "contacts_hidden_books"
	noneHidden    = "-"

	// teamBook is the list Synology keeps of the accounts on the NAS. It
	// refuses every change there, so it is hidden until the user wants it.
	teamBook = "Team Contacts"
)

// Book is an address book, and whether its contacts are left out here.
type Book struct {
	dav.Book
	Hidden bool
}

// ShownBooks are the address books with contacts in Notities.
func (s Status) ShownBooks() []Book {
	return slices.DeleteFunc(slices.Clone(s.Books), func(b Book) bool { return b.Hidden })
}

// BookOf is the address book a contact is in; the zero Book when it is not
// known.
func (s Status) BookOf(href string) Book {
	for _, book := range s.Books {
		if book.Href == bookOf(href) {
			return book
		}
	}
	return Book{}
}

// expects reports whether one of these contacts is not in a hidden address
// book, so the server should still have it.
func (s Status) expects(known map[string]string) bool {
	for href := range known {
		if !s.BookOf(href).Hidden {
			return true
		}
	}
	return false
}

// books finds the address books, and remembers them for the pages.
func (s *Syncer) books(ctx context.Context) (Status, error) {
	found, err := s.source.AddressBooks(ctx)
	if err != nil {
		return Status{}, err
	}
	settings, err := s.store.Settings(ctx)
	if err != nil {
		return Status{}, err
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.status.Books = withHidden(found, settings[settingHidden])
	return s.status, nil
}

// withHidden marks the address books that are hidden according to the setting.
func withHidden(found []dav.Book, setting string) []Book {
	hidden := strings.Split(setting, "\n")
	books := make([]Book, len(found))
	for i, book := range found {
		books[i] = Book{book, slices.Contains(hidden, book.Href)}
		if setting == "" {
			books[i].Hidden = len(found) > 1 && book.Name == teamBook
		}
	}
	return books
}

// ShowBooks shows only the address books at these addresses from now on.
func (s *Syncer) ShowBooks(ctx context.Context, shown []string) error {
	var hidden []string
	for _, book := range s.Status().Books {
		if !slices.Contains(shown, book.Href) {
			hidden = append(hidden, book.Href)
		}
	}
	if len(hidden) == 0 {
		hidden = []string{noneHidden}
	}
	return s.hideBooks(ctx, strings.Join(hidden, "\n"))
}

// ResetBooks goes back to the address books shown when the user chose none.
func (s *Syncer) ResetBooks(ctx context.Context) error { return s.hideBooks(ctx, "") }

// hideBooks saves the choice, and syncs so that it shows right away.
func (s *Syncer) hideBooks(ctx context.Context, hidden string) error {
	settings, err := s.store.Settings(ctx)
	if err != nil || settings[settingHidden] == hidden {
		return err
	}
	if err := s.store.SaveSettings(ctx, map[string]string{settingHidden: hidden}); err != nil {
		return err
	}
	return s.Sync(ctx)
}

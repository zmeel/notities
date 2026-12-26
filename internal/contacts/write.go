package contacts

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"path"
	"reflect"
	"slices"
	"strconv"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

var (
	// ErrExists says that a form for a new contact was sent before.
	ErrExists = errors.New("this contact was already made, with other details")
	// ErrNotCopied says that a change is on the server, but not saved here.
	ErrNotCopied = errors.New("the change is on the server, but could not be saved here")

	errUID = errors.New("the id of the new contact is not a UUID")
)

// ReadOnlyError says in which address book a change was refused.
type ReadOnlyError struct {
	Book string // its name; can be empty
	err  error
}

func (e *ReadOnlyError) Error() string {
	return "address book " + strconv.Quote(e.Book) + ": " + e.err.Error()
}

// Unwrap returns the answer of the server.
func (e *ReadOnlyError) Unwrap() error { return e.err }

// refused adds the address book to an error about one that is read-only.
func (s *Syncer) refused(href string, err error) error {
	if !errors.Is(err, dav.ErrReadOnly) {
		return err
	}
	return &ReadOnlyError{Book: s.Status().BookOf(href).Name, err: err}
}

// Save writes the form to the server. The form was made from the vCard with
// this fingerprint; when the contact has changed since, nothing is written,
// the newest details are saved here and the error is dav.ErrChanged.
func (s *Syncer) Save(ctx context.Context, noteID int64, fingerprint string, form Form) error {
	s.running.Lock()
	defer s.running.Unlock()
	contact, current, err := s.current(ctx, noteID)
	if err != nil {
		return err
	}
	if Fingerprint(current.Data) != fingerprint {
		s.refresh(ctx, contact.Href)
		return dav.ErrChanged
	}
	changed, err := Edit(current.Data, form)
	if err != nil {
		return err
	}
	return s.replace(ctx, contact, current, changed)
}

// current returns a contact as it is on the server right now.
func (s *Syncer) current(ctx context.Context, noteID int64) (store.Contact, dav.Item, error) {
	contact, err := s.store.Contact(ctx, noteID)
	if err != nil {
		return contact, dav.Item{}, err
	}
	if contact.Gone {
		return contact, dav.Item{}, dav.ErrGone
	}
	cards, err := s.source.Cards(ctx, bookOf(contact.Href), []string{contact.Href})
	if err != nil {
		return contact, dav.Item{}, err
	}
	if len(cards) == 0 {
		return contact, dav.Item{}, dav.ErrGone
	}
	return contact, cards[0], nil
}

// bookOf is the address book a contact is in.
func bookOf(href string) string { return path.Dir(href) + "/" }

// keeping stores how a contact is, and then changes it on the server. When
// that is refused there is nothing to undo, so the version goes again.
func (s *Syncer) keeping(ctx context.Context, contact store.Contact, current dav.Item, change func() error) error {
	if err := s.store.KeepContactVersion(ctx, contact.NoteID, current.Data); err != nil {
		return err
	}
	err := s.refused(contact.Href, change())
	if errors.Is(err, dav.ErrReadOnly) {
		return errors.Join(err, s.store.DropContactVersion(ctx, contact.NoteID, current.Data))
	}
	return err
}

// replace writes a changed contact, after keeping how it was.
func (s *Syncer) replace(ctx context.Context, contact store.Contact, current dav.Item, changed string) error {
	same, err := parseCard(current.Data)
	if err != nil || same.String() == changed {
		return err
	}
	err = s.keeping(ctx, contact, current, func() error {
		return s.source.Replace(ctx, contact.Href, current.ETag, changed)
	})
	if err != nil {
		return err
	}
	return s.readBack(ctx, contact.Href, current.ETag, changed)
}

// refresh copies one contact from the server. When that fails, the next sync
// tries again.
func (s *Syncer) refresh(ctx context.Context, href string) {
	cards, err := s.source.Cards(ctx, bookOf(href), []string{href})
	if err == nil {
		err = s.saveCards(ctx, s.Status().TopicID, cards)
	}
	if err != nil {
		slog.Error("read a contact from the server", "error", err)
	}
}

// readBack saves a contact as the server has it after a change.
func (s *Syncer) readBack(ctx context.Context, href, old, sent string) error {
	card := dav.ReadBack(dav.Item{Href: href, Data: sent}, old, s.pause, func() ([]dav.Item, error) {
		return s.source.Cards(ctx, bookOf(href), []string{href})
	})
	if err := s.saveCards(ctx, s.Status().TopicID, []dav.Item{card}); err != nil {
		return errors.Join(ErrNotCopied, err)
	}
	return nil
}

// Create adds a contact to an address book and returns the id of its note.
// The uid, made with dav.NewUID, belongs to the form: sending the same form again
// never makes a second contact. When it has other details by then, nothing is
// written, and the error is ErrExists next to the id of the first.
func (s *Syncer) Create(ctx context.Context, book, uid string, form Form) (int64, error) {
	s.running.Lock()
	defer s.running.Unlock()
	if err := s.checkPlace(book, uid); err != nil {
		return 0, err
	}
	data, err := Edit(newCard(uid), form)
	if err != nil {
		return 0, err
	}
	href := book + uid + ".vcf"
	if id, err := s.existing(ctx, book, href, data); id != 0 || err != nil {
		return id, err
	}
	if err := s.create(ctx, href, data); err != nil {
		return 0, err
	}
	contact, err := s.store.ContactByHref(ctx, href)
	return contact.NoteID, err
}

// checkPlace makes sure that a new contact ends up in an address book.
func (s *Syncer) checkPlace(book, uid string) error {
	if !dav.IsUID(uid) {
		return errUID
	}
	if !slices.ContainsFunc(s.Status().ShownBooks(), func(b Book) bool { return b.Href == book }) {
		return dav.ErrNoBooks
	}
	return nil
}

// existing returns the note of the contact at this address, or 0 when there
// is none. The error is ErrExists when it has other details than data.
func (s *Syncer) existing(ctx context.Context, book, href, data string) (int64, error) {
	tags, err := s.source.ETags(ctx, book)
	if err != nil {
		return 0, err
	}
	if _, there := tags[href]; there {
		s.refresh(ctx, href)
	}
	contact, err := s.store.ContactByHref(ctx, href)
	if errors.Is(err, store.ErrNotFound) || contact.Gone {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !sameDetails(contact.VCard, data) {
		return contact.NoteID, ErrExists
	}
	return contact.NoteID, nil
}

func sameDetails(a, b string) bool {
	formA, errA := FormOf(a)
	formB, errB := FormOf(b)
	return errA == nil && errB == nil && reflect.DeepEqual(formA, formB)
}

// create writes a new contact and saves it here.
func (s *Syncer) create(ctx context.Context, href, data string) error {
	if err := s.source.Create(ctx, href, data); err != nil {
		return s.refused(href, err)
	}
	return s.readBack(ctx, href, "", data)
}

// Delete removes a contact from the server. The note goes to the archive,
// with the contact as it was, so this can be undone.
func (s *Syncer) Delete(ctx context.Context, noteID int64) error {
	s.running.Lock()
	defer s.running.Unlock()
	contact, current, err := s.current(ctx, noteID)
	if err != nil {
		return err
	}
	err = s.keeping(ctx, contact, current, func() error {
		return s.source.Delete(ctx, contact.Href, current.ETag)
	})
	if err != nil {
		return err
	}
	return s.store.DropContacts(ctx, []string{contact.Href})
}

// DeleteAll deletes several contacts. It returns how many are gone from the
// server, and the first reason why others are not. One that is refused does
// not stop the rest, but any other error does: without a connection every
// contact would wait, and after a wrong password the NAS blocks the address.
func (s *Syncer) DeleteAll(ctx context.Context, noteIDs []int64) (deleted int, refused error) {
	for _, id := range noteIDs {
		err := s.Delete(ctx, id)
		if err == nil {
			deleted++
			continue
		}
		if !concernsOne(err) {
			return deleted, err
		}
		refused = cmp.Or(refused, err)
	}
	return deleted, refused
}

// concernsOne reports whether an error is about one contact, or its address
// book, and not about the connection.
func concernsOne(err error) bool {
	reasons := []error{dav.ErrReadOnly, dav.ErrChanged, dav.ErrGone, store.ErrNotFound}
	return slices.ContainsFunc(reasons, func(reason error) bool { return errors.Is(err, reason) })
}

// Restore puts an earlier version of a contact back on the server, also when
// the contact was deleted there. How it is now is kept as a version too.
func (s *Syncer) Restore(ctx context.Context, noteID, versionID int64) error {
	s.running.Lock()
	defer s.running.Unlock()
	version, err := s.store.ContactVersion(ctx, noteID, versionID)
	if err != nil {
		return err
	}
	old, err := parseCard(version.VCard)
	if err != nil {
		return err
	}
	contact, current, err := s.current(ctx, noteID)
	if contact.Gone {
		return s.create(ctx, contact.Href, old.String())
	}
	if err != nil {
		return err
	}
	return s.replace(ctx, contact, current, old.String())
}

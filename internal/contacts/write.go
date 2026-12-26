package contacts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"reflect"
	"regexp"
	"slices"
	"time"

	"github.com/zmeel/notities/internal/carddav"
	"github.com/zmeel/notities/internal/store"
)

var (
	// ErrExists says that a form for a new contact was sent before.
	ErrExists = errors.New("this contact was already made, with other details")
	// ErrNotCopied says that a change is on the server, but not saved here.
	ErrNotCopied = errors.New("the change is on the server, but could not be saved here")

	errUID = errors.New("the id of the new contact is not a UUID")
)

// Save writes the form to the server. The form was made from the vCard with
// this fingerprint; when the contact has changed since, nothing is written,
// the newest details are saved here and the error is carddav.ErrChanged.
func (s *Syncer) Save(ctx context.Context, noteID int64, fingerprint string, form Form) error {
	s.running.Lock()
	defer s.running.Unlock()
	contact, current, err := s.current(ctx, noteID)
	if err != nil {
		return err
	}
	if Fingerprint(current.Data) != fingerprint {
		s.refresh(ctx, contact.Href)
		return carddav.ErrChanged
	}
	changed, err := Edit(current.Data, form)
	if err != nil {
		return err
	}
	return s.replace(ctx, contact, current, changed)
}

// current returns a contact as it is on the server right now.
func (s *Syncer) current(ctx context.Context, noteID int64) (store.Contact, carddav.Card, error) {
	contact, err := s.store.Contact(ctx, noteID)
	if err != nil {
		return contact, carddav.Card{}, err
	}
	if contact.Gone {
		return contact, carddav.Card{}, carddav.ErrGone
	}
	cards, err := s.source.Cards(ctx, bookOf(contact.Href), []string{contact.Href})
	if err != nil {
		return contact, carddav.Card{}, err
	}
	if len(cards) == 0 {
		return contact, carddav.Card{}, carddav.ErrGone
	}
	return contact, cards[0], nil
}

// bookOf is the address book a contact is in.
func bookOf(href string) string { return path.Dir(href) + "/" }

// replace writes a changed contact, after keeping how it was.
func (s *Syncer) replace(ctx context.Context, contact store.Contact, current carddav.Card, changed string) error {
	same, err := parseCard(current.Data)
	if err != nil || same.String() == changed {
		return err
	}
	if err := s.store.KeepContactVersion(ctx, contact.NoteID, current.Data); err != nil {
		return err
	}
	if err := s.source.Replace(ctx, contact.Href, current.ETag, changed); err != nil {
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

// readBack saves a contact as the server has it after a change; before that
// it had the ETag old. The change is done by then. So when the server does
// not show it yet, what was sent is saved, without an ETag: then the next
// sync reads it again.
func (s *Syncer) readBack(ctx context.Context, href, old, sent string) error {
	card := carddav.Card{Href: href, Data: sent}
	for try := range readBackTries {
		if try > 0 {
			time.Sleep(s.pause)
		}
		cards, err := s.source.Cards(ctx, bookOf(href), []string{href})
		if err == nil && len(cards) == 1 && cards[0].ETag != old {
			card = cards[0]
			break
		}
		slog.Info("the server does not show a changed contact yet", "attempt", try+1, "error", err)
	}
	if err := s.saveCards(ctx, s.Status().TopicID, []carddav.Card{card}); err != nil {
		return errors.Join(ErrNotCopied, err)
	}
	return nil
}

// Create adds a contact to an address book and returns the id of its note.
// The uid, made with NewUID, belongs to the form: sending the same form again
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
	if !uidShape.MatchString(uid) {
		return errUID
	}
	if !slices.ContainsFunc(s.Status().Books, func(b carddav.Book) bool { return b.Href == book }) {
		return carddav.ErrNoBooks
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
		return err
	}
	return s.readBack(ctx, href, "", data)
}

var uidShape = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// NewUID makes a random id for a contact, in the usual form of a UUID.
func NewUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails, see crypto/rand
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	id := hex.EncodeToString(b)
	return fmt.Sprintf("%s-%s-%s-%s-%s", id[:8], id[8:12], id[12:16], id[16:20], id[20:])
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
	if err := s.store.KeepContactVersion(ctx, noteID, current.Data); err != nil {
		return err
	}
	if err := s.source.Delete(ctx, contact.Href, current.ETag); err != nil {
		return err
	}
	return s.store.DropContacts(ctx, []string{contact.Href})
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

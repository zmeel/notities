package contacts

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"path"
	"slices"

	"github.com/zmeel/notities/internal/carddav"
	"github.com/zmeel/notities/internal/store"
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
	s.refresh(ctx, contact.Href)
	return nil
}

// refresh copies one contact from the server. The change on the server is
// done by then, so a failure is only logged: the next sync tries again.
func (s *Syncer) refresh(ctx context.Context, href string) {
	cards, err := s.source.Cards(ctx, bookOf(href), []string{href})
	if err == nil {
		err = s.saveCards(ctx, s.Status().TopicID, cards)
	}
	if err != nil {
		slog.Error("read a contact back after a change", "error", err)
	}
}

// Create adds a contact to an address book and returns the id of its note.
func (s *Syncer) Create(ctx context.Context, book string, form Form) (int64, error) {
	s.running.Lock()
	defer s.running.Unlock()
	if !slices.ContainsFunc(s.Status().Books, func(b carddav.Book) bool { return b.Href == book }) {
		return 0, carddav.ErrNoBooks
	}
	uid := newUID()
	data, err := Edit(newCard(uid), form)
	if err != nil {
		return 0, err
	}
	href := book + uid + ".vcf"
	if err := s.source.Create(ctx, href, data); err != nil {
		return 0, err
	}
	s.refresh(ctx, href)
	contact, err := s.store.ContactByHref(ctx, href)
	return contact.NoteID, err
}

// newUID makes a random id for a contact, in the usual form of a UUID.
func newUID() string {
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
		return s.recreate(ctx, contact.Href, old.String())
	}
	if err != nil {
		return err
	}
	return s.replace(ctx, contact, current, old.String())
}

func (s *Syncer) recreate(ctx context.Context, href, data string) error {
	if err := s.source.Create(ctx, href, data); err != nil {
		return err
	}
	s.refresh(ctx, href)
	return nil
}

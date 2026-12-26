package contacts

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zmeel/notities/internal/carddav"
	"github.com/zmeel/notities/internal/store"
)

const (
	topicName    = "Contacten"
	settingTopic = "contacts_topic" // the id of the topic with new contacts
	interval     = 15 * time.Minute
	batchSize    = 25 // contacts per request; each can carry a photo

	readBackTries = 4 // a server can take a moment before it shows a change
	readBackPause = 700 * time.Millisecond
)

// errEmpty stops a sync: a server that suddenly has no contacts at all more
// likely has a problem than an owner who removed everyone.
var errEmpty = errors.New("the server has no contacts any more; nothing is changed here")

// errGroup says that a card is a list of contacts, not someone.
var errGroup = errors.New("this card is a group")

// Source is the server with the contacts; carddav.Client is one.
type Source interface {
	AddressBooks(ctx context.Context) ([]carddav.Book, error)
	ETags(ctx context.Context, book string) (map[string]string, error)
	Cards(ctx context.Context, book string, hrefs []string) ([]carddav.Card, error)
	Create(ctx context.Context, href, data string) error
	Replace(ctx context.Context, href, etag, data string) error
	Delete(ctx context.Context, href, etag string) error
}

// Status is how the last sync went.
type Status struct {
	Books   []carddav.Book
	TopicID int64     // the topic with the contacts; 0 before the first sync
	Last    time.Time // the last sync that worked; zero when none did
	Err     error     // why the latest one failed; nil when it worked
}

// Syncer copies the contacts of a server into notes, and writes changes made
// in Notities to the server.
type Syncer struct {
	store  *store.Store
	source Source
	now    func() time.Time
	pause  time.Duration // between attempts to read a change back

	running sync.Mutex // one sync or change at a time
	lock    sync.Mutex // guards status
	status  Status
}

// NewSyncer prepares a sync from source to the notes in st.
func NewSyncer(st *store.Store, source Source) *Syncer {
	return &Syncer{store: st, source: source, now: time.Now, pause: readBackPause}
}

// Status returns how the last sync went.
func (s *Syncer) Status() Status {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.status
}

// Run syncs now and then every interval, until ctx ends. After a refused
// password it waits for a sync by hand: a NAS blocks an address that keeps
// trying.
func (s *Syncer) Run(ctx context.Context) {
	for {
		if !errors.Is(s.Status().Err, carddav.ErrLogin) {
			if err := s.Sync(ctx); err != nil && ctx.Err() == nil {
				slog.Error("sync contacts", "error", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Sync copies what changed on the server since the last time.
func (s *Syncer) Sync(ctx context.Context) error {
	s.running.Lock()
	defer s.running.Unlock()
	topicID, err := s.topic(ctx)
	if err == nil {
		err = s.copyChanges(ctx, topicID)
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.status.TopicID, s.status.Err = topicID, err
	if err == nil {
		s.status.Last = s.now()
	}
	return err
}

// topic returns the topic for new contacts, and makes it when it is not
// there. The user can rename or move it. When it was deleted, its contacts
// ended up without a topic; they come back to the new one.
func (s *Syncer) topic(ctx context.Context) (int64, error) {
	settings, err := s.store.Settings(ctx)
	if err != nil {
		return 0, err
	}
	if id, err := strconv.ParseInt(settings[settingTopic], 10, 64); err == nil {
		if _, err := s.store.Topic(ctx, id); !errors.Is(err, store.ErrNotFound) {
			return id, err
		}
	}
	id, err := s.store.EnsureTopicPath(ctx, []string{topicName})
	if err != nil {
		return 0, err
	}
	if err := s.store.MoveUnsortedContacts(ctx, id); err != nil {
		return 0, err
	}
	return id, s.store.SaveSettings(ctx, map[string]string{settingTopic: strconv.FormatInt(id, 10)})
}

// changes is what one sync keeps track of.
type changes struct {
	topicID int64
	known   map[string]string // the ETags in the database, by address
	present map[string]string // the ETags on the server, by address
}

// copyChanges fetches the contacts that are new or changed, and lets go of
// those that are no longer on the server.
func (s *Syncer) copyChanges(ctx context.Context, topicID int64) error {
	known, err := s.store.ContactETags(ctx)
	if err != nil {
		return err
	}
	books, err := s.books(ctx)
	if err != nil {
		return err
	}
	c := changes{topicID: topicID, known: known, present: map[string]string{}}
	for _, book := range books {
		if err := s.copyBook(ctx, c, book.Href); err != nil {
			return err
		}
	}
	if len(c.present) == 0 && len(known) > 0 {
		return errEmpty
	}
	return s.dropMissing(ctx, c)
}

// books finds the address books, and remembers them for new contacts.
func (s *Syncer) books(ctx context.Context) ([]carddav.Book, error) {
	books, err := s.source.AddressBooks(ctx)
	if err != nil {
		return nil, err
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.status.Books = books
	return books, nil
}

// copyBook saves the changed contacts of one address book.
func (s *Syncer) copyBook(ctx context.Context, c changes, book string) error {
	tags, err := s.source.ETags(ctx, book)
	if err != nil {
		return err
	}
	maps.Copy(c.present, tags)
	var changed []string
	for href, tag := range tags {
		if c.known[href] != tag {
			changed = append(changed, href)
		}
	}
	slices.Sort(changed)
	for batch := range slices.Chunk(changed, batchSize) {
		if err := s.copyCards(ctx, c, book, batch); err != nil {
			return err
		}
	}
	return nil
}

func (s *Syncer) copyCards(ctx context.Context, c changes, book string, hrefs []string) error {
	cards, err := s.source.Cards(ctx, book, hrefs)
	if err != nil {
		return err
	}
	for i := range cards {
		cards[i].ETag = c.present[cards[i].Href]
	}
	return s.saveCards(ctx, c.topicID, cards)
}

// saveCards stores contacts of the server; new ones get a note in the topic.
func (s *Syncer) saveCards(ctx context.Context, topicID int64, cards []carddav.Card) error {
	contacts := make([]store.Contact, 0, len(cards))
	for _, card := range cards {
		contact, err := s.contact(card)
		if err == nil {
			contacts = append(contacts, contact)
		} else if !errors.Is(err, errGroup) {
			// Without its name or address: a log is no place for contacts.
			slog.Warn("skip a contact that cannot be read", "error", err)
		}
	}
	return s.store.SaveContacts(ctx, topicID, contacts)
}

// contact turns a card of the server into what the database keeps.
func (s *Syncer) contact(card carddav.Card) (store.Contact, error) {
	if isGroup(card.Data) {
		return store.Contact{}, errGroup
	}
	details, err := Read(card.Data, s.now())
	if err != nil {
		return store.Contact{}, err
	}
	return store.Contact{
		Href: card.Href, ETag: card.ETag, VCard: withoutFiles(card.Data),
		Name: details.Name, Org: details.Org, Phone: details.MainPhone(),
		Search: details.searchText(), Numbers: details.numbers(),
	}, nil
}

// isGroup reports whether a card is a list of contacts, not someone.
func isGroup(data string) bool {
	properties, _ := parse(data)
	return slices.ContainsFunc(properties, func(p property) bool {
		return (p.name == "KIND" || p.name == "X-ADDRESSBOOKSERVER-KIND") && strings.EqualFold(p.text(), "group")
	})
}

func (s *Syncer) dropMissing(ctx context.Context, c changes) error {
	var gone []string
	for href := range c.known {
		if _, ok := c.present[href]; !ok {
			gone = append(gone, href)
		}
	}
	return s.store.DropContacts(ctx, gone)
}

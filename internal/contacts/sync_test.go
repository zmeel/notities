package contacts

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path/filepath"
	"testing"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// fakeSource is a server with one address book; the ETag of a card is the
// card itself.
type fakeSource struct {
	refuseDelete error // the answer to every deletion
	deletes      int   // how many were tried

	cards   map[string]string
	fetched int
	written int
	err     error // of every sync
	refuse  error // of every change

	lag    int               // how often a changed contact still reads as before
	late   int               // how often it still does
	before map[string]string // the contacts before the last change
}

// change starts a change of the contacts, which shows after the lag.
func (f *fakeSource) change() {
	f.before, f.late = maps.Clone(f.cards), f.lag
}

func (f *fakeSource) AddressBooks(context.Context) ([]dav.Book, error) {
	return []dav.Book{{Href: "/book/", Name: "Privé"}}, f.err
}

func (f *fakeSource) ETags(context.Context, string) (map[string]string, error) {
	tags := map[string]string{}
	for href, data := range f.cards {
		tags[href] = data
	}
	return tags, nil
}

func (f *fakeSource) Cards(_ context.Context, _ string, hrefs []string) ([]dav.Item, error) {
	from := f.cards
	if f.late > 0 {
		from = f.before
		f.late--
	}
	var cards []dav.Item
	for _, href := range hrefs {
		if data, ok := from[href]; ok {
			cards = append(cards, dav.Item{Href: href, ETag: data, Data: data})
		}
	}
	f.fetched += len(cards)
	return cards, nil
}

func (f *fakeSource) Create(_ context.Context, href, data string) error {
	if _, ok := f.cards[href]; ok {
		return dav.ErrChanged
	}
	f.change()
	f.cards[href] = data
	return f.refuse
}

func (f *fakeSource) Replace(_ context.Context, href, etag, data string) error {
	if f.refuse != nil || f.cards[href] != etag {
		return cmp.Or(f.refuse, dav.ErrChanged)
	}
	f.change()
	f.cards[href] = data
	f.written++
	return nil
}

func (f *fakeSource) Delete(_ context.Context, href, etag string) error {
	f.deletes++
	if f.refuseDelete != nil || f.cards[href] != etag {
		return cmp.Or(f.refuseDelete, dav.ErrChanged)
	}
	delete(f.cards, href)
	return nil
}

func vcard(name, more string) string { return "BEGIN:VCARD\nFN:" + name + "\n" + more + "END:VCARD\n" }

// syncTest is a sync with a server that has two contacts and a group.
type syncTest struct {
	*testing.T
	source *fakeSource
	syncer *Syncer
	store  *store.Store
}

func newSyncTest(t *testing.T) syncTest {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	source := &fakeSource{cards: map[string]string{
		"/book/1.vcf": vcard("Anna Bedacht", "TEL;TYPE=CELL:06 12 34 56 78\n"),
		"/book/2.vcf": vcard("Tom Modelman", ""),
		"/book/3.vcf": vcard("Familie", "X-ADDRESSBOOKSERVER-KIND:group\n"),
	}}
	test := syncTest{T: t, source: source, syncer: NewSyncer(st, source), store: st}
	test.syncer.pause = 0
	test.sync()
	return test
}

func (t syncTest) sync() {
	t.Helper()
	if err := t.syncer.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// note finds the contact by name; the zero Note means there is none.
func (t syncTest) note(name string, archived bool) store.Note {
	t.Helper()
	notes, err := t.store.Notes(context.Background(), store.NoteFilter{Archived: archived})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range notes {
		if n.Title == name {
			return n
		}
	}
	return store.Note{}
}

func (t syncTest) write(id int64, content string) {
	t.Helper()
	in := store.NoteInput{Title: "Andere naam", Content: content}
	if err := t.store.UpdateNote(context.Background(), id, in); err != nil {
		t.Fatal(err)
	}
}

func TestSyncCopiesContacts(t *testing.T) {
	test := newSyncTest(t)
	anna := test.note("Anna Bedacht", false)
	if anna.Kind != store.KindContact || anna.TopicID != test.syncer.Status().TopicID {
		t.Errorf("contact note = %+v", anna)
	}
	if test.note("Familie", false).ID != 0 {
		t.Error("a group became a contact")
	}
	recent, err := test.store.RecentNotes(context.Background(), 10)
	if err != nil || len(recent) != 0 {
		t.Errorf("recent notes: %d, %v; want no contacts", len(recent), err)
	}
}

func TestSyncChangesOnlyTheDetails(t *testing.T) {
	test := newSyncTest(t)
	id := test.note("Anna Bedacht", false).ID
	test.write(id, "Belt liever.")
	test.source.fetched = 0
	test.source.cards["/book/1.vcf"] = vcard("Anna Verzonnen", "")
	test.sync()
	anna := test.note("Anna Verzonnen", false)
	if anna.ID != id || anna.Content != "Belt liever." {
		t.Errorf("after a change: %+v", anna)
	}
	if test.source.fetched != 2 { // Anna, and the group that is never kept
		t.Errorf("fetched %d contacts, want 2", test.source.fetched)
	}
}

func TestSyncKeepsWhatTheUserWrote(t *testing.T) {
	test := newSyncTest(t)
	test.write(test.note("Anna Bedacht", false).ID, "Belt liever.")
	cards := test.source.cards
	test.source.cards = map[string]string{"/book/3.vcf": cards["/book/3.vcf"]}
	test.sync()
	if test.note("Tom Modelman", false).ID != 0 || test.note("Tom Modelman", true).ID != 0 {
		t.Error("a contact without text of the user is still there")
	}
	if test.note("Anna Bedacht", true).Content != "Belt liever." {
		t.Error("the text of the user is gone")
	}
	test.source.cards = cards
	test.sync()
	if test.note("Anna Bedacht", false).Content != "Belt liever." {
		t.Error("a contact that came back is not active again")
	}
}

func TestSyncStopsWhenTheServerIsEmpty(t *testing.T) {
	test := newSyncTest(t)
	test.source.cards = nil
	if err := test.syncer.Sync(context.Background()); !errors.Is(err, errEmpty) {
		t.Errorf("error = %v, want errEmpty", err)
	}
	if test.note("Tom Modelman", false).ID == 0 {
		t.Error("contacts were removed")
	}
}

func TestDeletedTopicComesBackWithItsContacts(t *testing.T) {
	test := newSyncTest(t)
	if err := test.store.DeleteTopic(context.Background(), test.syncer.Status().TopicID); err != nil {
		t.Fatal(err)
	}
	test.sync()
	if got, want := test.note("Anna Bedacht", false).TopicID, test.syncer.Status().TopicID; got != want || got == 0 {
		t.Errorf("topic = %d, want %d", got, want)
	}
}

func TestSearchFindsPhoneNumbers(t *testing.T) {
	test := newSyncTest(t)
	for _, query := range []string{"0612345678", "06 12 34", "+31 6 1234", "06-1234 56", "anna", "anna 34"} {
		results, err := test.store.Search(context.Background(), query, 0)
		if err != nil || len(results) != 1 || results[0].Title != "Anna Bedacht" {
			t.Errorf("%q finds %d results, %v", query, len(results), err)
		}
	}
}

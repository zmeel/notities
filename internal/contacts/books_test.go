package contacts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// manyBooks is a server with an address book of the user, and the one
// Synology keeps itself.
type manyBooks struct{ *fakeSource }

func (manyBooks) AddressBooks(context.Context) ([]dav.Book, error) {
	return []dav.Book{{Href: "/book/", Name: "My Contacts"}, {Href: "/team/", Name: teamBook}}, nil
}

func (m manyBooks) ETags(ctx context.Context, book string) (map[string]string, error) {
	all, err := m.fakeSource.ETags(ctx, book)
	tags := map[string]string{}
	for href, tag := range all {
		if strings.HasPrefix(href, book) {
			tags[href] = tag
		}
	}
	return tags, err
}

const teamHref = "/team/1.vcf"

func newBooksTest(t *testing.T) syncTest {
	t.Helper()
	test := newSyncTest(t)
	test.source.cards[teamHref] = vcard("Beheerder", "")
	test.syncer.source = manyBooks{test.source}
	test.sync()
	return test
}

func (t syncTest) shows(name string) bool {
	t.Helper()
	return t.note(name, false).ID != 0
}

func TestTeamContactsAreHiddenAtFirst(t *testing.T) {
	test := newBooksTest(t)
	if test.shows("Beheerder") || !test.shows("Anna Bedacht") {
		t.Error("only the contacts of the user should show")
	}
	if status := test.syncer.Status(); len(status.Books) != 2 || len(status.ShownBooks()) != 1 {
		t.Errorf("books = %+v", status.Books)
	}
	if _, err := test.syncer.Create(context.Background(), "/team/", dav.NewUID(), eva()); !errors.Is(err, dav.ErrNoBooks) {
		t.Errorf("a new contact in a hidden address book: %v", err)
	}
}

func TestChooseBooks(t *testing.T) {
	test := newBooksTest(t)
	for _, step := range []struct {
		books      []string
		anna, team bool
	}{
		{[]string{"/book/", "/team/"}, true, true},
		{[]string{"/team/"}, false, true},
		{nil, false, false},
		{[]string{"/book/"}, true, false},
	} {
		if err := test.syncer.ShowBooks(context.Background(), step.books); err != nil {
			t.Fatal(err)
		}
		test.sync()
		if anna, team := test.shows("Anna Bedacht"), test.shows("Beheerder"); anna != step.anna || team != step.team {
			t.Errorf("%v: Anna %v, team %v", step.books, anna, team)
		}
	}
}

func TestShowOnlyAnEmptyBook(t *testing.T) {
	test := newBooksTest(t)
	delete(test.source.cards, teamHref)
	if err := test.syncer.ShowBooks(context.Background(), []string{"/team/"}); err != nil || test.shows("Anna Bedacht") {
		t.Errorf("error = %v; Anna should not show", err)
	}
	if err := test.syncer.ResetBooks(context.Background()); err != nil || !test.shows("Anna Bedacht") {
		t.Errorf("error = %v; Anna should show", err)
	}
	clear(test.source.cards)
	if err := test.syncer.Sync(context.Background()); !errors.Is(err, errEmpty) || !test.shows("Anna Bedacht") {
		t.Errorf("a server that is suddenly empty: error = %v", err)
	}
}

func TestHiddenContactKeepsOwnText(t *testing.T) {
	test, ctx := newBooksTest(t), context.Background()
	id := test.note("Anna Bedacht", false).ID
	if err := test.store.UpdateNote(ctx, id, store.NoteInput{Title: "Anna Bedacht", Content: "Houdt van taart"}); err != nil {
		t.Fatal(err)
	}
	if err := test.syncer.ShowBooks(ctx, []string{"/team/"}); err != nil {
		t.Fatal(err)
	}
	if note := test.note("Anna Bedacht", true); note.ID != id || note.Content != "Houdt van taart" {
		t.Errorf("not in the archive: %+v", note)
	}
	if err := test.syncer.ShowBooks(ctx, []string{"/book/"}); err != nil {
		t.Fatal(err)
	}
	if test.note("Anna Bedacht", false).ID != id {
		t.Error("the note did not come back")
	}
}

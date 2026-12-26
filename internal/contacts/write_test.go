package contacts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

const annaHref = "/book/1.vcf"

// editAnna opens the form of Anna and returns it with its fingerprint.
func (t syncTest) editAnna() (int64, string, Form) {
	t.Helper()
	id := t.note("Anna Bedacht", false).ID
	contact, err := t.store.Contact(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return id, Fingerprint(contact.VCard), formOf(t.T, contact.VCard)
}

func (t syncTest) versions(id int64) []store.ContactVersion {
	t.Helper()
	versions, err := t.store.ContactVersions(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

func TestSaveAndRestore(t *testing.T) {
	test, ctx := newSyncTest(t), context.Background()
	photo := "PHOTO;ENCODING=b:AAAA\n"
	test.source.cards[annaHref] = vcard("Anna Bedacht", photo+"TEL;TYPE=CELL:06 12\n") // the photo is new
	test.sync()
	id, base, form := test.editAnna()
	form.Family = "Nieuw"
	if err := test.syncer.Save(ctx, id, base, form); err != nil {
		t.Fatal(err)
	}
	if got := test.source.cards[annaHref]; !strings.Contains(got, "PHOTO") || !strings.Contains(got, "FN:Anna Bedacht Nieuw") {
		t.Errorf("on the server:\n%s", got)
	}
	test.expectVersions(id, "Anna Bedacht Nieuw", 1)
	if err := test.syncer.Restore(ctx, id, test.versions(id)[0].ID); err != nil {
		t.Fatal(err)
	}
	test.expectVersions(id, "Anna Bedacht", 2) // the restored one can be undone too
}

func (t syncTest) expectVersions(id int64, name string, count int) {
	t.Helper()
	if got := len(t.versions(id)); t.note(name, false).ID != id || got != count {
		t.Errorf("the note is not named %q, or has %d versions instead of %d", name, got, count)
	}
}

func TestSaveWithoutChangesWritesNothing(t *testing.T) {
	test := newSyncTest(t)
	id, base, form := test.editAnna()
	if err := test.syncer.Save(context.Background(), id, base, form); err != nil || test.source.written != 0 {
		t.Errorf("error %v, %d writes", err, test.source.written)
	}
}

func TestSaveNeverOverwritesANewerVersion(t *testing.T) {
	test := newSyncTest(t)
	id, base, form := test.editAnna()
	newer := vcard("Anna Bedacht", "TEL;TYPE=CELL:06 99\n")
	test.source.cards[annaHref] = newer
	form.JobTitle = "Bakker"
	if err := test.syncer.Save(context.Background(), id, base, form); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("error = %v, want ErrChanged", err)
	}
	if test.source.cards[annaHref] != newer {
		t.Error("the newer version was overwritten")
	}
	if _, _, form := test.editAnna(); form.Phones[0].Value != "06 99" {
		t.Error("the form does not show the newer version")
	}
}

func eva() Form { return Form{Given: "Eva", Family: "Verzonnen"} }

func TestCreateContact(t *testing.T) {
	test := newSyncTest(t)
	id, err := test.syncer.Create(context.Background(), "/book/", dav.NewUID(), eva())
	if err != nil || test.note("Eva Verzonnen", false).ID != id {
		t.Errorf("new contact %d, %v", id, err)
	}
	if _, err := test.syncer.Create(context.Background(), "/elders/", dav.NewUID(), eva()); !errors.Is(err, dav.ErrNoBooks) {
		t.Errorf("error = %v for an unknown address book", err)
	}
	if _, err := test.syncer.Create(context.Background(), "/book/", "../elders/x", eva()); err == nil {
		t.Error("an id that is no UUID was accepted")
	}
	test.expectOnServer(4)
}

func (t syncTest) expectOnServer(count int) {
	t.Helper()
	t.sync()
	if len(t.source.cards) != count {
		t.Errorf("%d contacts on the server, want %d", len(t.source.cards), count)
	}
}

// A server can take a moment before it shows a change. That made a copy with
// every new attempt.
func TestCreateOnASlowServer(t *testing.T) {
	for _, lag := range []int{1, 100} {
		test := newSyncTest(t)
		test.source.lag = lag
		id, err := test.syncer.Create(context.Background(), "/book/", dav.NewUID(), eva())
		if err != nil || test.note("Eva Verzonnen", false).ID != id {
			t.Errorf("lag %d: new contact %d, %v", lag, id, err)
		}
	}
}

func TestSaveOnASlowServer(t *testing.T) {
	for _, lag := range []int{1, 100} {
		test := newSyncTest(t)
		test.source.lag = lag
		id, base, form := test.editAnna()
		form.Family = "Nieuw"
		if err := test.syncer.Save(context.Background(), id, base, form); err != nil || test.note("Anna Bedacht Nieuw", false).ID != id {
			t.Errorf("lag %d: %v, or the note still has the old name", lag, err)
		}
	}
}

func TestCreateTwiceMakesOneContact(t *testing.T) {
	test, uid := newSyncTest(t), dav.NewUID()
	first, err := test.syncer.Create(context.Background(), "/book/", uid, eva())
	if err != nil {
		t.Fatal(err)
	}
	if again, err := test.syncer.Create(context.Background(), "/book/", uid, eva()); err != nil || again != first {
		t.Errorf("the same form again: contact %d, %v; want %d", again, err, first)
	}
	changed := eva()
	changed.JobTitle = "Bakker"
	if again, err := test.syncer.Create(context.Background(), "/book/", uid, changed); !errors.Is(err, ErrExists) || again != first {
		t.Errorf("the form with a change: contact %d, %v; want %d and ErrExists", again, err, first)
	}
	test.expectOnServer(4)
}

// After an answer that got lost, the contact is on the server but not here.
func TestCreateAfterALostAnswer(t *testing.T) {
	test, uid := newSyncTest(t), dav.NewUID()
	test.source.refuse = errors.New("no answer")
	if _, err := test.syncer.Create(context.Background(), "/book/", uid, eva()); err == nil {
		t.Fatal("no error without an answer")
	}
	test.source.refuse = nil
	if id, err := test.syncer.Create(context.Background(), "/book/", uid, eva()); err != nil || test.note("Eva Verzonnen", false).ID != id {
		t.Errorf("contact %d, %v", id, err)
	}
	test.expectOnServer(4)
}

func TestDeleteCanBeUndone(t *testing.T) {
	test, ctx := newSyncTest(t), context.Background()
	id, _, _ := test.editAnna()
	if err := test.syncer.Delete(ctx, id); err != nil {
		t.Fatal(err)
	}
	test.sync()
	if _, there := test.source.cards[annaHref]; there || test.note("Anna Bedacht", true).ID != id {
		t.Fatal("the contact is still on the server, or its note is not in the archive")
	}
	if err := test.syncer.Restore(ctx, id, test.versions(id)[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, there := test.source.cards[annaHref]; !there || test.note("Anna Bedacht", false).ID != id {
		t.Error("the contact is not back")
	}
}

func TestRefusedChangeLeavesTheNote(t *testing.T) {
	test := newSyncTest(t)
	id, base, form := test.editAnna()
	test.source.refuse = dav.ErrReadOnly
	form.Given = "Anders"
	if err := test.syncer.Save(context.Background(), id, base, form); !errors.Is(err, dav.ErrReadOnly) {
		t.Errorf("error = %v, want ErrReadOnly", err)
	}
	if test.note("Anna Bedacht", false).ID != id {
		t.Error("the note changed")
	}
	if versions := test.versions(id); len(versions) != 0 {
		t.Errorf("%d versions of a contact that did not change", len(versions))
	}
}

func TestDeleteAllStopsWithoutAConnection(t *testing.T) {
	test, offline := newSyncTest(t), errors.New("no route to host")
	anna, tom := test.note("Anna Bedacht", false).ID, test.note("Tom Modelman", false).ID
	test.source.refuseDelete = offline
	deleted, err := test.syncer.DeleteAll(context.Background(), []int64{anna, tom})
	if deleted != 0 || !errors.Is(err, offline) || test.source.deletes != 1 {
		t.Errorf("%d deleted after %d tries, %v", deleted, test.source.deletes, err)
	}
	test.source.refuseDelete = nil
	deleted, err = test.syncer.DeleteAll(context.Background(), []int64{999, anna, tom})
	if deleted != 2 || !errors.Is(err, store.ErrNotFound) {
		t.Errorf("%d deleted, %v", deleted, err)
	}
}

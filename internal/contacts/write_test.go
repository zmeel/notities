package contacts

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/carddav"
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
	if err := test.syncer.Save(context.Background(), id, base, form); !errors.Is(err, carddav.ErrChanged) {
		t.Errorf("error = %v, want ErrChanged", err)
	}
	if test.source.cards[annaHref] != newer {
		t.Error("the newer version was overwritten")
	}
	if _, _, form := test.editAnna(); form.Phones[0].Value != "06 99" {
		t.Error("the form does not show the newer version")
	}
}

func TestCreateContact(t *testing.T) {
	test := newSyncTest(t)
	id, err := test.syncer.Create(context.Background(), "/book/", Form{Given: "Eva", Family: "Verzonnen"})
	if err != nil || test.note("Eva Verzonnen", false).ID != id {
		t.Errorf("new contact %d, %v", id, err)
	}
	if _, err := test.syncer.Create(context.Background(), "/elders/", Form{Given: "Eva"}); !errors.Is(err, carddav.ErrNoBooks) {
		t.Errorf("error = %v for an unknown address book", err)
	}
	test.sync()
	if len(test.source.cards) != 4 {
		t.Errorf("%d contacts on the server, want 4", len(test.source.cards))
	}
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
	test.source.refuse = carddav.ErrReadOnly
	form.Given = "Anders"
	if err := test.syncer.Save(context.Background(), id, base, form); !errors.Is(err, carddav.ErrReadOnly) {
		t.Errorf("error = %v, want ErrReadOnly", err)
	}
	if test.note("Anna Bedacht", false).ID != id {
		t.Error("the note changed")
	}
}

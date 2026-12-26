package store

import (
	"context"
	"testing"
)

func TestMigrationDropsVersionsOfRefusedChanges(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	if err := s.SaveContacts(ctx, 0, []Contact{{Href: "/b/1.vcf", VCard: "now", Name: "Anna"}}); err != nil {
		t.Fatal(err)
	}
	contact, err := s.ContactByHref(ctx, "/b/1.vcf")
	if err != nil {
		t.Fatal(err)
	}
	for _, vcard := range []string{"before", "now"} {
		if err := s.KeepContactVersion(ctx, contact.NoteID, vcard); err != nil {
			t.Fatal(err)
		}
	}
	runMigrationFile(t, s, "0018_unneeded_contact_versions.sql")
	if versions, err := s.ContactVersions(ctx, contact.NoteID); err != nil || len(versions) != 1 || versions[0].VCard != "before" {
		t.Errorf("versions = %+v, %v", versions, err)
	}
}

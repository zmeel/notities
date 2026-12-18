package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestAttachmentsBelongToNote(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	noteID, _ := st.CreateNote(ctx, NoteInput{Content: "Foto's"})
	id, err := st.AddAttachment(ctx, Attachment{NoteID: noteID, Filename: "a.jpg", MimeType: "image/jpeg", SHA256: "abc"})
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := st.Attachments(ctx, noteID); len(list) != 1 || list[0].ID != id {
		t.Fatalf("attachments = %+v", list)
	}
	if hashes, _ := st.AttachmentHashes(ctx); !hashes["abc"] {
		t.Errorf("hashes = %v, want abc", hashes)
	}
	_ = st.DeleteNote(ctx, noteID)
	if _, err := st.Attachment(ctx, id); err != ErrNotFound {
		t.Errorf("attachment after deleting its note: %v", err)
	}
}

func TestImportedAttachmentOnlyOnce(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	photo := Attachment{Filename: "b.png", MimeType: "image/png", SHA256: "def", Source: "memos", SourceID: "a1"}
	other := photo
	other.SourceID = "a2"
	var added [3]bool
	err := st.Import(ctx, func(im *Importer) error {
		_, _ = im.AddNote(ctx, Note{Content: "memo", Source: "memos", SourceID: "m1"})
		added[0], _ = im.AddAttachment(ctx, photo, "m1")
		added[1], _ = im.AddAttachment(ctx, photo, "m1")
		var err error
		added[2], err = im.AddAttachment(ctx, other, "onbekend")
		return err
	})
	if err != nil || added != [3]bool{true, false, false} {
		t.Errorf("added = %v, err %v; want only the first", added, err)
	}
}

func TestAttachmentHashesInBackup(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	noteID, _ := st.CreateNote(ctx, NoteInput{Content: "x"})
	_, _ = st.AddAttachment(ctx, Attachment{NoteID: noteID, Filename: "c", MimeType: "text/plain", SHA256: "fed"})
	backup := filepath.Join(t.TempDir(), "kopie.db")
	if err := st.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	if hashes, err := AttachmentHashesIn(ctx, backup); err != nil || !hashes["fed"] {
		t.Errorf("hashes = %v, %v", hashes, err)
	}
}

func TestMoveAttachment(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	from, to := mustNote(t, st, 0, "Van"), mustNote(t, st, 0, "Naar")
	id, _ := st.AddAttachment(ctx, Attachment{NoteID: from, Filename: "bon.pdf", MimeType: "application/pdf", SHA256: "abc"})
	if err := st.MoveAttachment(ctx, id, to); err != nil {
		t.Fatal(err)
	}
	if list, _ := st.Attachments(ctx, to); len(list) != 1 || list[0].ID != id {
		t.Errorf("attachments of the new note = %+v", list)
	}
	if list, _ := st.Attachments(ctx, from); len(list) != 0 {
		t.Errorf("the old note still has %+v", list)
	}
	if err := st.MoveAttachment(ctx, id+1, to); err != ErrNotFound {
		t.Errorf("moving a missing attachment: %v", err)
	}
}

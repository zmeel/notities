package store

import (
	"context"
	"testing"
	"time"
)

func TestFilesLeaveOutImagesAndArchivedNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	active, archived := mustNote(t, s, 0, "Bonnen"), mustNote(t, s, 0, "Oud")
	addImages(t, s, active, 2)
	var ids []int64
	for i, name := range []string{"a.pdf", "b.txt"} {
		id, _ := s.AddAttachment(ctx, Attachment{NoteID: active, Filename: name, MimeType: "application/pdf",
			SHA256: name, CreatedAt: time.Unix(int64(1_700_000_100+i), 0)})
		ids = append(ids, id)
	}
	_, _ = s.AddAttachment(ctx, Attachment{NoteID: archived, Filename: "c.pdf", MimeType: "application/pdf", SHA256: "c"})
	_ = s.SetArchived(ctx, archived, true)
	if count, err := s.CountFiles(ctx); err != nil || count != 2 {
		t.Errorf("CountFiles = %d, %v; want 2", count, err)
	}
	files, err := s.Files(ctx, 10)
	if err != nil || len(files) != 2 || files[0].ID != ids[1] || files[1].ID != ids[0] {
		t.Errorf("Files = %+v, %v; want the two files, newest first", files, err)
	}
}

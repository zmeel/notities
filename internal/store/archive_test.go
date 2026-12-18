package store

import (
	"context"
	"testing"
)

func TestRestoreNotes(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	tuin := mustTopic(t, s, 0, "Tuin")
	first, second, active := mustNote(t, s, tuin, "een"), mustNote(t, s, 0, "twee"), mustNote(t, s, 0, "drie")
	_ = s.SetArchived(ctx, first, true)
	_ = s.SetArchived(ctx, second, true)
	if count, err := s.CountArchived(ctx); err != nil || count != 2 {
		t.Fatalf("CountArchived = %d, %v; want 2", count, err)
	}
	restored, err := s.RestoreNotes(ctx, []int64{first, active, 999})
	if err != nil || restored != 1 {
		t.Errorf("RestoreNotes = %d, %v; want 1 (only the archived note)", restored, err)
	}
	if note, _ := s.Note(ctx, first); note.Archived || note.TopicID != tuin {
		t.Errorf("restored note: archived %v, topic %d; want in its topic %d", note.Archived, note.TopicID, tuin)
	}
	if count, _ := s.CountArchived(ctx); count != 1 {
		t.Errorf("CountArchived after restoring = %d, want 1", count)
	}
}

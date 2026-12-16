package store

import (
	"context"
	"testing"
)

func TestCreateTopicValidation(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	tests := []struct {
		name     string
		parentID int64
		topic    string
		want     error
	}{
		{"empty name", 0, "  ", ErrEmptyName},
		{"same name, other case", 0, "huis", ErrDuplicateName},
		{"missing parent", 999, "Tuin", ErrNotFound},
	}
	for _, tt := range tests {
		_, err := s.CreateTopic(ctx, tt.parentID, tt.topic, "")
		expectError(t, err, tt.want)
	}
	mustTopic(t, s, huis, "Huis") // the same name below another parent is fine
}

func TestUpdateTopicPreventsCycles(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	tuin := mustTopic(t, s, huis, "Tuin")
	expectError(t, s.UpdateTopic(ctx, huis, huis, "Huis", ""), ErrCycle)
	expectError(t, s.UpdateTopic(ctx, huis, tuin, "Huis", ""), ErrCycle)
	if err := s.UpdateTopic(ctx, tuin, 0, "Buiten", "Alles buiten"); err != nil {
		t.Fatalf("move to top level: %v", err)
	}
	topic, _ := s.Topic(ctx, tuin)
	if topic.ParentID != 0 || topic.Name != "Buiten" || topic.Description != "Alles buiten" {
		t.Fatalf("unexpected topic after update: %+v", topic)
	}
}

func TestDeleteTopicMovesContentUp(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	verbouwing := mustTopic(t, s, huis, "Verbouwing")
	mustTopic(t, s, verbouwing, "Tuin")
	mustTopic(t, s, huis, "Tuin")
	note := mustNote(t, s, verbouwing, "Offertes")
	if err := s.DeleteTopic(ctx, verbouwing); err != nil {
		t.Fatal(err)
	}
	if moved, _ := s.Note(ctx, note); moved.TopicID != huis {
		t.Fatalf("note in topic %d, want %d", moved.TopicID, huis)
	}
	renamed, _ := siblingByName(ctx, s.db, huis, "Tuin (2)")
	if renamed == 0 {
		t.Fatal("subtopic with a clashing name was not renamed to Tuin (2)")
	}
}

func TestDeleteTopLevelTopicMakesNotesUnsorted(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	note := mustNote(t, s, huis, "Klusjes")
	notes, subtopics, _ := s.TopicContents(ctx, huis)
	if notes != 1 || subtopics != 0 {
		t.Fatalf("contents: %d notes, %d subtopics", notes, subtopics)
	}
	if err := s.DeleteTopic(ctx, huis); err != nil {
		t.Fatal(err)
	}
	if moved, _ := s.Note(ctx, note); moved.TopicID != 0 {
		t.Fatalf("note should be unsorted, is in topic %d", moved.TopicID)
	}
	expectError(t, s.DeleteTopic(ctx, huis), ErrNotFound)
}

func TestEnsureTopicPathReusesTopics(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	tuin, err := s.EnsureTopicPath(ctx, []string{"huis", "Tuin"})
	if err != nil {
		t.Fatal(err)
	}
	again, _ := s.EnsureTopicPath(ctx, []string{"Huis", "tuin"})
	tree, _ := s.Tree(ctx)
	if again != tuin || tree.Node(tuin).ParentID != huis || tree.Len() != 2 {
		t.Fatalf("path not reused: tuin=%d again=%d topics=%d", tuin, again, tree.Len())
	}
}

func TestTreePathsAndCounts(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	tuin := mustTopic(t, s, huis, "Tuin")
	mustTopic(t, s, 0, "Fiets")
	mustNote(t, s, huis, "a")
	mustNote(t, s, tuin, "b")
	tree, _ := s.Tree(ctx)
	if got := tree.PathName(tuin); got != "Huis › Tuin" {
		t.Fatalf("path %q", got)
	}
	if node := tree.Node(huis); node.NoteCount != 1 || node.TotalCount != 2 {
		t.Fatalf("counts: direct %d, total %d", node.NoteCount, node.TotalCount)
	}
	if flat := tree.Flat(); flat[0].Name != "Fiets" || flat[2].Depth != 1 {
		t.Fatalf("unexpected order: %s, depth %d", flat[0].Name, flat[2].Depth)
	}
}

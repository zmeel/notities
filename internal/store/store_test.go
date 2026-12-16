package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

// newTestStore opens a fresh database in a temporary directory.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// mustTopic creates a topic or fails the test.
func mustTopic(t *testing.T, s *Store, parentID int64, name string) int64 {
	t.Helper()
	id, err := s.CreateTopic(context.Background(), parentID, name, "")
	if err != nil {
		t.Fatalf("create topic %q: %v", name, err)
	}
	return id
}

// mustNote creates a note or fails the test.
func mustNote(t *testing.T, s *Store, topicID int64, content string, tags ...string) int64 {
	t.Helper()
	in := NoteInput{TopicID: topicID, Content: content, Tags: tags}
	id, err := s.CreateNote(context.Background(), in)
	if err != nil {
		t.Fatalf("create note: %v", err)
	}
	return id
}

// expectError fails the test unless err matches want.
func expectError(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got error %v, want %v", err, want)
	}
}

func TestOpenTwiceKeepsData(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := first.CreateTopic(ctx, 0, "Huis", ""); err != nil {
		t.Fatal(err)
	}
	_ = first.Close()
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer second.Close()
	if tree, _ := second.Tree(ctx); tree.Len() != 1 {
		t.Fatalf("got %d topics after reopening, want 1", tree.Len())
	}
}

func TestSessions(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	if err := s.CreateSession(ctx, "hash", unix(now()+60)); err != nil {
		t.Fatal(err)
	}
	if valid, _ := s.SessionValid(ctx, "hash"); !valid {
		t.Fatal("new session should be valid")
	}
	if err := s.DeleteSession(ctx, "hash"); err != nil {
		t.Fatal(err)
	}
	if valid, _ := s.SessionValid(ctx, "hash"); valid {
		t.Fatal("deleted session should be invalid")
	}
}

func TestExpiredSessionIsInvalid(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	if err := s.CreateSession(ctx, "old", unix(now()-1)); err != nil {
		t.Fatal(err)
	}
	if valid, _ := s.SessionValid(ctx, "old"); valid {
		t.Fatal("expired session should be invalid")
	}
	if err := s.DeleteExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}
}

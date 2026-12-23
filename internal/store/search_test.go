package store

import (
	"context"
	"strings"
	"testing"
)

type searchCase struct {
	query   string
	topicID int64
	want    int
}

func searchCases(huis int64) []searchCase {
	return []searchCase{
		{"verbouw", 0, 1},          // prefix match
		{"italie", 0, 1},           // accents do not matter
		{"TEGELS uitzoeken", 0, 1}, // case does not matter, all words must match
		{"tegels fiets", 0, 0},
		{"tegels", huis, 1}, // subtopics are included
		{"fiets", huis, 0},
		{`"); DROP TABLE notes; --`, 0, 0}, // odd input is harmless
		{"  ", 0, 0},
	}
}

func TestSearch(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	huis := mustTopic(t, s, 0, "Huis")
	badkamer := mustTopic(t, s, huis, "Badkamer")
	mustNote(t, s, badkamer, "Verbouwing: tegels uitzoeken")
	mustNote(t, s, 0, "Vakantie in Italië, met de fiets")
	for _, tt := range searchCases(huis) {
		results, err := s.Search(ctx, tt.query, tt.topicID)
		if err != nil || len(results) != tt.want {
			t.Errorf("Search(%q, %d): %d results (err %v), want %d", tt.query, tt.topicID, len(results), err, tt.want)
		}
	}
}

func TestSearchRanksTitlesFirstAndMarksSnippets(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	mustNote(t, s, 0, "Iets over de tuin en nog meer tekst")
	titled, _ := s.CreateNote(ctx, NoteInput{Title: "Tuin", Content: "Planten"})
	results, err := s.Search(ctx, "tuin", 0)
	if err != nil || len(results) != 2 {
		t.Fatalf("got %d results, err %v", len(results), err)
	}
	if results[0].ID != titled {
		t.Fatalf("note with matching title should rank first")
	}
	snippet := results[1].Snippet
	if !strings.Contains(snippet, SnippetStart+"tuin"+SnippetEnd) {
		t.Fatalf("snippet %q does not mark the match", snippet)
	}
}

func TestSearchFindsUpdatedContent(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	id := mustNote(t, s, 0, "oud woord")
	if err := s.UpdateNote(ctx, id, NoteInput{Content: "nieuw woord"}); err != nil {
		t.Fatal(err)
	}
	if results, _ := s.Search(ctx, "oud", 0); len(results) != 0 {
		t.Fatal("old content still found after update")
	}
	if results, _ := s.Search(ctx, "nieuw", 0); len(results) != 1 {
		t.Fatal("new content not found after update")
	}
}

func TestSearchTags(t *testing.T) {
	s, ctx := newTestStore(t), context.Background()
	mustTaggedNote(t, s, "Fiets gestolen #werk", "werk")
	mustTaggedNote(t, s, "Fiets gekocht #werk/reis", "werk/reis")
	mustTaggedNote(t, s, "Morgen naar het werk")
	cases := map[string]int{
		"#werk": 1, "#WERK": 1, "#werk/reis": 1, "#werk fiets": 1,
		"#werk morgen": 1, // no note with both, so all words count
		"#wer":         3, // still being typed
		"werk":         3,
	}
	for query, want := range cases {
		if got, err := s.Search(ctx, query, 0); err != nil || len(got) != want {
			t.Errorf("Search(%q) = %d notes, %v; want %d", query, len(got), err, want)
		}
	}
}

func mustTaggedNote(t *testing.T, s *Store, content string, tags ...string) {
	t.Helper()
	if _, err := s.CreateNote(t.Context(), NoteInput{Content: content, Tags: tags}); err != nil {
		t.Fatal(err)
	}
}

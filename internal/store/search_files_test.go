package store

import (
	"strings"
	"testing"
)

// fileStore has a note in a topic with three attachments, and one without.
func fileStore(t *testing.T) (s *Store, topic int64) {
	t.Helper()
	s = newTestStore(t)
	topic = mustTopic(t, s, 0, "Huis")
	inTopic, _ := s.CreateNote(t.Context(), NoteInput{TopicID: topic, Content: "Badkamer"})
	other, _ := s.CreateNote(t.Context(), NoteInput{Content: "Los"})
	for _, a := range []Attachment{
		{NoteID: inTopic, Filename: "Offerte_badkamer.pdf", SHA256: "a"}, {NoteID: inTopic, Filename: "kraan.xlsx", SHA256: "b"},
		{NoteID: other, Filename: "kopie.pdf", SHA256: "a"}, {NoteID: inTopic, Filename: "kraan.jpg", MimeType: "image/jpeg", SHA256: "c"},
	} {
		if _, err := s.AddAttachment(t.Context(), a); err != nil {
			t.Fatal(err)
		}
	}
	pages := []FilePage{{1, "Voorblad"}, {2, "Een inloopdouche"}, {3, "Één kraan met thermostaat"}}
	if err := s.SaveFileText(t.Context(), "a", pages); err != nil {
		t.Fatal(err)
	}
	return s, topic
}

func foundNames(matches []FileMatch, err error) (string, error) {
	names := make([]string, len(matches))
	for i, m := range matches {
		names[i] = m.Filename
	}
	return strings.Join(names, " "), err
}

func TestSearchFiles(t *testing.T) {
	s, topic := fileStore(t)
	for _, test := range []struct {
		query string
		topic int64
		want  string
	}{
		{"kraan", 0, "kraan.xlsx kopie.pdf Offerte_badkamer.pdf"}, // the name first, then the newest
		{"kraan", topic, "kraan.xlsx Offerte_badkamer.pdf"},
		{"douche thermostaat", 0, ""},                          // words match from their start
		{"inloop thermo", 0, "kopie.pdf Offerte_badkamer.pdf"}, // on two pages
		{"badkamer een", 0, "Offerte_badkamer.pdf"},            // in the name and in the text
		{"\"", 0, ""}, {"xlsx", 0, "kraan.xlsx"}, {"offerte", 0, "Offerte_badkamer.pdf"},
	} {
		if got, err := foundNames(s.SearchFiles(t.Context(), test.query, test.topic, 10)); err != nil || got != test.want {
			t.Errorf("%s in %d: %s, %v; want %s", test.query, test.topic, got, err, test.want)
		}
	}
}

func TestSearchFilesShowsWhere(t *testing.T) {
	s, _ := fileStore(t)
	matches, err := s.SearchFiles(t.Context(), "badkamer kraan", 0, 10)
	if err != nil || len(matches) != 1 {
		t.Fatalf("%+v, %v", matches, err)
	}
	m := matches[0]
	if m.Name != "Offerte_\x01badkamer\x02.pdf" || m.Page != 3 || m.Snippet != "Één \x01kraan\x02 met thermostaat" {
		t.Errorf("%q, page %d, %q", m.Name, m.Page, m.Snippet)
	}
}

func TestFileTextGoesWithTheLastAttachment(t *testing.T) {
	s, _ := fileStore(t)
	for _, id := range []int64{1, 3} {
		if matches, _ := s.SearchFiles(t.Context(), "inloopdouche", 0, 10); len(matches) == 0 {
			t.Errorf("not found before attachment %d is deleted", id)
		}
		if err := s.DeleteAttachment(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		if err := s.DropOldFileTexts(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var pages, words int
	err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM file_pages), (SELECT COUNT(*) FROM file_pages_fts WHERE file_pages_fts MATCH 'inloopdouche')`).Scan(&pages, &words)
	if err != nil || pages+words != 0 {
		t.Errorf("%d pages and %d words left, %v", pages, words, err)
	}
}

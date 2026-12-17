package linknote

import (
	"errors"
	"testing"
	"time"
)

func day(text string) time.Time {
	t, _ := time.ParseInLocation(dateFormat, text, time.Local)
	return t
}

func TestLineAndParseRoundTrip(t *testing.T) {
	links := []Link{
		{URL: "https://example.com/a_(b)", Title: "Focaccia [snel] \\ lekker", Added: day("2026-12-17")},
		{URL: "https://example.com/b", Title: "B", Comment: "voor\nzaterdag", Read: true, Added: day("2026-12-16")},
		{URL: "https://example.com/c", Added: day("2026-12-15")},
	}
	got, rest := Parse(appendAll("Intro\n", links))
	if rest != "Intro" || len(got) != 3 {
		t.Fatalf("Parse = %v, %q", got, rest)
	}
	links[1].Comment, links[2].Title = "voor zaterdag", "https://example.com/c"
	for i := range links {
		if got[i] != links[i] {
			t.Errorf("link %d = %+v, want %+v", i, got[i], links[i])
		}
	}
}

func appendAll(content string, links []Link) string {
	for _, link := range links {
		content = Append(content, link)
	}
	return content
}

func TestParseReadsHandWrittenLines(t *testing.T) {
	links, rest := Parse("- [X] 2026-01-02 · [Kort](https://example.com) · ok\n- [ ] geen link")
	if len(links) != 1 || !links[0].Read || links[0].URL != "https://example.com" || links[0].Comment != "ok" {
		t.Errorf("got %+v", links)
	}
	if rest != "- [ ] geen link" {
		t.Errorf("rest = %q", rest)
	}
}

func TestSetReadAndRemove(t *testing.T) {
	content := "Bovenaan\n" + Line(Link{URL: "https://a", Title: "A", Added: day("2026-12-17")}) + "\n"
	read, err := SetRead(content, "https://a", true)
	if link, _ := Find(read, "https://a"); err != nil || !link.Read {
		t.Fatalf("SetRead: %v, %q", err, read)
	}
	left, removed, err := Remove(read, "https://a")
	if err != nil || removed.Title != "A" || left != "Bovenaan\n" {
		t.Errorf("Remove = %q, %+v, %v", left, removed, err)
	}
	if _, err := SetRead(content, "https://b", true); !errors.Is(err, ErrNotFound) {
		t.Errorf("SetRead of an unknown link: %v", err)
	}
}

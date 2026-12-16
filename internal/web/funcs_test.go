package web

import (
	"context"
	"testing"
	"time"
)

func TestAgo(t *testing.T) {
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local)
	cases := map[time.Duration]string{
		10 * time.Second:    "zojuist",
		5 * time.Minute:     "5 min geleden",
		3 * time.Hour:       "3 uur geleden",
		30 * time.Hour:      "gisteren",
		4 * 24 * time.Hour:  "4 dagen geleden",
		20 * 24 * time.Hour: "26 nov 2026",
	}
	for elapsed, want := range cases {
		if got := agoAt(now.Add(-elapsed), now); got != want {
			t.Errorf("agoAt(-%v) = %q, want %q", elapsed, got, want)
		}
	}
}

func TestTopicMarkFollowsMainTopic(t *testing.T) {
	app := newTestApp(t)
	huis := app.topic(0, "huis")
	tuin := app.topic(huis, "Tuin")
	fiets := app.topic(0, "Fiets")
	tree, err := app.store.Tree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := newTopicMark(tree, tuin); got != (topicMark{"H", 1}) {
		t.Errorf("mark of Tuin = %+v, want H in the colour of Huis", got)
	}
	if got := newTopicMark(tree, fiets); got != (topicMark{"F", 0}) {
		t.Errorf("mark of Fiets = %+v", got)
	}
	if got := newTopicMark(tree, 0); got.Letter != "" {
		t.Errorf("unsorted has mark %+v", got)
	}
}

func TestHighlightSnippetDropsMarkdown(t *testing.T) {
	snippet := "# Verbouwing\n- [ ] \x01Tegels\x02 uitzoeken\n**vet**"
	want := "Verbouwing · <mark>Tegels</mark> uitzoeken · vet"
	if got := string(highlightSnippet(snippet)); got != want {
		t.Errorf("highlightSnippet = %q, want %q", got, want)
	}
}

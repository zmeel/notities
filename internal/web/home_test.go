package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

func TestHomeShowsPanels(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	app.topic(huis, "Tuin")
	pinned := app.note(huis, "Badkamer\nDe tegels komen in maart.")
	_ = app.store.SetPinned(t.Context(), pinned, true)
	app.oldNote("Fietsketting smeren", 200*24*time.Hour)
	app.note(0, "Boodschappen\n- [ ] melk")
	status, body := app.get("/")
	expectPage(t, status, body, http.StatusOK,
		"Uitgelicht", "De tegels komen in maart.", "(Lees verder)",
		"Huis</a>", "Tuin</a>", "met 1 subonderwerp",
		"Wist je nog …", "schreef over <a", "Fietsketting smeren</a>?",
		"Actueel", "Recent gewijzigd", `class="date-badge"`,
		"Openstaande taken", `data-task-index="0"`)
}

func TestHomeLeavesOutEmptyPanels(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Kort")
	_, body := app.get("/")
	for _, panel := range []string{"Uitgelicht", "Wist je nog", "Afbeelding", "Openstaande taken"} {
		if strings.Contains(body, panel) {
			t.Errorf("home page shows the empty panel %q", panel)
		}
	}
}

// oldNote adds a note that was last changed age ago.
func (a *testApp) oldNote(content string, age time.Duration) {
	a.t.Helper()
	when := time.Now().Add(-age)
	note := store.Note{Content: content, Source: "test", SourceID: content, CreatedAt: when, UpdatedAt: when}
	err := a.store.Import(a.t.Context(), func(im *store.Importer) error {
		_, err := im.AddNote(a.t.Context(), note)
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
}

func TestDayNumberChangesAtLocalMidnight(t *testing.T) {
	evening := time.Date(2026, 12, 16, 23, 59, 0, 0, time.Local)
	if dayNumber(evening)+1 != dayNumber(evening.Add(2*time.Minute)) {
		t.Error("the day number does not change at midnight")
	}
	if dayNumber(evening) != dayNumber(evening.Add(-23*time.Hour)) {
		t.Error("the day number changes during the day")
	}
}

func TestCountOf(t *testing.T) {
	if got := countOf(1, "taak", "taken"); got != "1 taak" {
		t.Errorf("countOf(1) = %q", got)
	}
	if got := countOf(0, "taak", "taken"); got != "0 taken" {
		t.Errorf("countOf(0) = %q", got)
	}
}

func TestByNoteCountPutsBiggestFirst(t *testing.T) {
	a := &store.TopicNode{Topic: store.Topic{Name: "A"}, TotalCount: 1}
	b := &store.TopicNode{Topic: store.Topic{Name: "B"}, TotalCount: 5}
	c := &store.TopicNode{Topic: store.Topic{Name: "C"}, TotalCount: 1}
	nodes := []*store.TopicNode{a, b, c}
	got := byNoteCount(nodes)
	if got[0] != b || got[1] != a || got[2] != c {
		t.Errorf("order = %s %s %s, want B A C", got[0].Name, got[1].Name, got[2].Name)
	}
	if nodes[0] != a {
		t.Error("byNoteCount changed the tree's own order")
	}
}

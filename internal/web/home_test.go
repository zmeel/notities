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
	app.note(huis, "Boodschappen\n- [ ] melk")
	status, body := app.get("/")
	expectPage(t, status, body, http.StatusOK,
		"Onderwerpen", "Huis <span class=\"count\">1</span>", "met 1 subonderwerp",
		"Beveiliging", "Nog geen notities met de tag <em>beveiliging</em>",
		"Vastgemaakt", "Nog niets vastgemaakt", "Recent gewijzigd", `class="date-badge"`,
		"Openstaande taken", `data-task-index="0"`)
	expectInOrder(t, body, "<h2>Onderwerpen", "<h2>Recent gewijzigd", "<h2>Over je notities",
		"<h2>Vastgemaakt", "<h2>Openstaande taken", "<h2>Beveiliging")
	if strings.Contains(body, "<h2>Uitgelicht") {
		t.Error("the featured panel is shown, but it is off by default")
	}
}

func TestHomeShowsPinnedNotes(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	pinned := app.note(huis, "# Wachtwoorden\nStaan in de kluis.")
	app.note(0, "# Niet vast\nGewone notitie.")
	if err := app.store.SetPinned(t.Context(), pinned, true); err != nil {
		t.Fatal(err)
	}
	_, body := app.get("/")
	panel := body[strings.Index(body, "<h2>Vastgemaakt"):]
	panel = panel[:strings.Index(panel, "</section>")]
	expectPage(t, http.StatusOK, panel, http.StatusOK, "Wachtwoorden</a>", "<small>Huis</small>", "Staan in de kluis.")
	if strings.Contains(panel, "Niet vast") {
		t.Error("the pinned panel shows a note that is not pinned")
	}
}

func TestHomeShowsSecurityNotes(t *testing.T) {
	app := loggedIn(t)
	huis := app.topic(0, "Huis")
	for _, in := range []store.NoteInput{
		{Title: "Fail2Ban", Content: "Bans van vandaag.\n\n## Opvallend\n\n- 1 ban", Tags: []string{store.SecurityTag}},
		{TopicID: huis, Title: "Sloten", Content: "Nieuwe cilinders.", Tags: []string{"huis", store.SecurityTag}},
		{Title: "Recept", Content: "Soep.", Tags: []string{"eten"}},
	} {
		if _, err := app.store.CreateNote(t.Context(), in); err != nil {
			t.Fatal(err)
		}
	}
	_, body := app.get("/")
	panel := body[strings.Index(body, "<h2>Beveiliging"):]
	panel = panel[:strings.Index(panel, "</section>")]
	expectPage(t, http.StatusOK, panel, http.StatusOK, "Sloten</a>", "<small>Huis</small>", "Fail2Ban</a> <span class=\"badge badge-notable\">Opvallend</span>", "<small>Ongesorteerd</small>")
	if strings.Contains(panel, "Recept") || strings.Count(panel, "badge-notable") != 1 {
		t.Error("the security panel should show the tagged notes, with one labelled Opvallend")
	}
}

func TestSavedLayoutKeepsRenamedPanels(t *testing.T) {
	if got := parseHomeLayout("topics;current,tasks;forgotten").String(); got != "topics;pinned,tasks;security" {
		t.Errorf("layout = %q, want current as pinned and forgotten as security", got)
	}
}

// expectInOrder fails the test unless the texts appear in this order.
func expectInOrder(t *testing.T, body string, texts ...string) {
	t.Helper()
	last := -1
	for _, text := range texts {
		at := strings.Index(body, text)
		if at <= last {
			t.Fatalf("%q is missing or not in order", text)
		}
		last = at
	}
}

func TestHomeLeavesOutEmptyPanels(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Kort")
	_, body := app.get("/")
	for _, panel := range []string{"Uitgelicht", "Afbeeldingen", "Openstaande taken"} {
		if strings.Contains(body, "<h2>"+panel) {
			t.Errorf("home page shows the empty panel %q", panel)
		}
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

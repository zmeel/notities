package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/markdown"
)

func TestOpenTasksOnHomeAndTasksPage(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "Boodschappen\n- [x] brood\n- [ ] melk")
	app.note(0, "Klaar\n- [x] alles")
	box := fmt.Sprintf(`data-task-url="/notes/%d/task"`, id)
	status, body := app.get("/")
	expectPage(t, status, body, http.StatusOK, `nog <a href="/tasks">1 taak</a> open`, box, `data-task-index="1"`, "melk")
	status, body = app.get("/tasks")
	expectPage(t, status, body, http.StatusOK, "Boodschappen", "melk")
	if strings.Contains(body, "alles") {
		t.Error("a note without open tasks is listed")
	}
}

// inDays is a day as a fixed one in a task.
func inDays(days int) string { return time.Now().AddDate(0, 0, days).Format("@02-01-2006") }

func TestSavingFixesTheDay(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/notes", url.Values{"title": {"Klussen"}, "content": {"- [ ] bellen @morgen\r\n- [ ] later"}})
	expectPage(t, status, body, http.StatusOK, `bellen <span class="due">morgen</span>`)
	note, err := app.store.Note(t.Context(), 1)
	if want := "- [ ] bellen " + inDays(1) + "\n- [ ] later"; err != nil || note.Content != want {
		t.Errorf("content %q, %v; want %q", note.Content, err, want)
	}
	_, body = app.post("/notes/preview", url.Values{"content": {"- [ ] bellen @vandaag"}})
	expectPage(t, status, body, http.StatusOK, `<span class="due">vandaag</span>`)
}

func TestTasksPageByDay(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Klussen\n- [ ] ooit\n- [ ] ver "+inDays(20)+"\n- [ ] nu "+inDays(0)+"\n- [ ] straks "+inDays(7)+"\n- [x] klaar "+inDays(0)+"\n- [ ] gemist "+inDays(-2))
	status, body := app.get("/tasks")
	expectPage(t, status, body, http.StatusOK, `<span class="due is-late">`, `data-task-index="5"`)
	body = body[strings.Index(body, "Openstaande taken</h1>"):]
	expectInOrder(t, body, "Te laat", "gemist", "Vandaag", "nu", "Komende week", "straks", "Later", "ver", "Zonder datum", "ooit")
	if strings.Contains(body, "klaar") {
		t.Error("a ticked task is listed")
	}
}

func TestTasksUnderToday(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Klussen\n- [ ] ooit")
	if _, body := app.get("/"); strings.Contains(body, "<h2>Vandaag") {
		t.Error("there is a panel for today without a calendar or tasks for it")
	}
	id := app.note(0, "Tuin\n- [ ] zaaien "+inDays(0)+"\n- [ ] snoeien "+inDays(-2)+"\n- [ ] maaien "+inDays(1)+"\n- [ ] planten "+inDays(2))
	status, body := app.get("/")
	expectPage(t, status, body, http.StatusOK, "2 dagen te laat")
	expectInOrder(t, body, "<h2>Vandaag", "snoeien", "zaaien", "<h3>Morgen", "maaien")
	panel := body[strings.Index(body, "<h2>Vandaag"):]
	panel = panel[:strings.Index(panel, "</section>")]
	if strings.Contains(panel, "planten") || strings.Contains(panel, "afspraak") {
		t.Errorf("the panel has too much:\n%s", panel)
	}
	app.post(fmt.Sprintf("/notes/%d/task", id), url.Values{"index": {"1"}})
	if _, body = app.get("/"); strings.Contains(body, "snoeien") {
		t.Error("a ticked task stays")
	}
}

func TestTasksInTheMonth(t *testing.T) {
	app := withCalendar(t)
	id := app.note(0, "Tuin\n- [ ] zaaien @05-03-2031\n- [ ] snoeien @05-04-2031")
	status, body := app.get("/calendar/2031-03")
	expectPage(t, status, body, http.StatusOK, `<span class="day-item is-task">zaaien</span>`, `id="dag-5"`,
		fmt.Sprintf(`data-task-url="/notes/%d/task"`, id))
	expectInOrder(t, body[strings.Index(body, `class="event-list"`):], "Tandarts", "zaaien")
	if strings.Contains(body, "snoeien") || strings.Count(body, `id="dag-5"`) != 1 {
		t.Error("the month has a task too many, or a day twice")
	}
}

func TestFirstTasksKeepsTotal(t *testing.T) {
	groups := []taskGroup{{Tasks: make([]markdown.Task, 5)}, {Tasks: make([]markdown.Task, 4)}}
	items, total := firstTasks(groups, homeTaskLimit)
	if len(items) != homeTaskLimit || total != 9 {
		t.Errorf("got %d items of %d, want %d of 9", len(items), total, homeTaskLimit)
	}
}

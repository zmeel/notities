package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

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

func TestFirstTasksKeepsTotal(t *testing.T) {
	groups := []taskGroup{{Tasks: make([]markdown.Task, 5)}, {Tasks: make([]markdown.Task, 4)}}
	items, total := firstTasks(groups, homeTaskLimit)
	if len(items) != homeTaskLimit || total != 9 {
		t.Errorf("got %d items of %d, want %d of 9", len(items), total, homeTaskLimit)
	}
}

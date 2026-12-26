package web

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/zmeel/notities/internal/due"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// homeTaskLimit is how many open tasks the home page shows.
const homeTaskLimit = 3

// taskGroup is a note with its open tasks.
type taskGroup struct {
	Note  store.Note
	Tasks []markdown.Task
}

// taskItem is one open task with the note it belongs to.
type taskItem struct {
	Note store.Note
	Task markdown.Task
}

// openTasks reads the open tasks of all active notes, grouped per note.
func (s *Server) openTasks(ctx context.Context) ([]taskGroup, error) {
	notes, err := s.store.NotesWithOpenTasks(ctx)
	if err != nil {
		return nil, err
	}
	var groups []taskGroup
	for _, note := range notes {
		if tasks := markdown.OpenTasks(note.Content); len(tasks) > 0 {
			groups = append(groups, taskGroup{Note: note, Tasks: tasks})
		}
	}
	return groups, nil
}

// firstTasks flattens the groups and keeps at most limit tasks. It also
// returns the total number of open tasks.
func firstTasks(groups []taskGroup, limit int) ([]taskItem, int) {
	var items []taskItem
	total := 0
	for _, group := range groups {
		for _, task := range group.Tasks {
			total++
			if len(items) < limit {
				items = append(items, taskItem{Note: group.Note, Task: task})
			}
		}
	}
	return items, total
}

// dueTasks returns the tasks with a day, the first day first.
func dueTasks(groups []taskGroup) []taskItem {
	var items []taskItem
	for _, group := range groups {
		for _, task := range group.Tasks {
			if !task.Due.IsZero() {
				items = append(items, taskItem{Note: group.Note, Task: task})
			}
		}
	}
	slices.SortStableFunc(items, func(a, b taskItem) int { return a.Task.Due.Compare(b.Task.Due) })
	return items
}

// withoutDay keeps the tasks without a day, per note.
func withoutDay(groups []taskGroup) []taskGroup {
	var kept []taskGroup
	for _, group := range groups {
		tasks := slices.DeleteFunc(slices.Clone(group.Tasks), func(t markdown.Task) bool { return !t.Due.IsZero() })
		if len(tasks) > 0 {
			kept = append(kept, taskGroup{Note: group.Note, Tasks: tasks})
		}
	}
	return kept
}

// tasksPage has every open task: those with a day by when that is, the
// others per note.
type tasksPage struct {
	Periods []taskPeriod
	Groups  []taskGroup
}

type taskPeriod struct {
	Name  string
	Tasks []taskItem
}

func newTasksPage(groups []taskGroup, today time.Time) tasksPage {
	view := tasksPage{Groups: withoutDay(groups)}
	for _, item := range dueTasks(groups) {
		name, last := periodOf(due.Days(item.Task.Due, today)), len(view.Periods)-1
		if last < 0 || view.Periods[last].Name != name {
			view.Periods = append(view.Periods, taskPeriod{Name: name})
			last++
		}
		view.Periods[last].Tasks = append(view.Periods[last].Tasks, item)
	}
	return view
}

func periodOf(days int) string {
	switch {
	case days < 0:
		return "Te laat"
	case days == 0:
		return "Vandaag"
	case days <= 7:
		return "Komende week"
	}
	return "Later"
}

func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	groups, err := s.openTasks(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "tasks", "Openstaande taken", newTasksPage(groups, time.Now()))
}

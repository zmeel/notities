package web

import (
	"context"
	"net/http"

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

// tasks shows every open task, per note.
func (s *Server) tasks(w http.ResponseWriter, r *http.Request) {
	groups, err := s.openTasks(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "tasks", "Openstaande taken", groups)
}

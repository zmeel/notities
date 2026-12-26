package web

import (
	"context"

	"github.com/zmeel/notities/internal/calendar"
)

// monthTasks returns the open tasks for a day in the month.
func (s *Server) monthTasks(ctx context.Context, month calendar.Month) ([]taskItem, error) {
	groups, err := s.openTasks(ctx)
	if err != nil {
		return nil, err
	}
	var tasks []taskItem
	for _, item := range dueTasks(groups) {
		if calendar.MonthOf(item.Task.Due) == month {
			tasks = append(tasks, item)
		}
	}
	return tasks, nil
}

// addTasks puts the tasks in the squares of the overview, below the
// appointments.
func (v *monthView) addTasks(tasks []taskItem) {
	for _, item := range tasks {
		for _, week := range v.Weeks {
			for i := range week {
				if !week[i].Outside && week[i].Day == item.Task.Due.Day() {
					week[i].addItem(dayItem{Title: item.Task.Text, Task: true}, dayID(item.Task.Due))
				}
			}
		}
	}
}

func newTaskRow(item taskItem) monthRow {
	day := item.Task.Due
	return monthRow{Day: dayName(day), When: "taak", Title: item.Task.Text, Task: &item, first: day, last: day}
}

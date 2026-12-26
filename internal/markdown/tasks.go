package markdown

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/due"
)

// ErrNoSuchTask is returned when a task index does not exist in the text.
var ErrNoSuchTask = errors.New("no such task")

// taskPattern matches a task list item such as "- [ ] buy milk", also inside
// a quote or a numbered list. Group 2 is the box: " ", "x" or "X". Like in
// GitHub-flavoured Markdown, the box must be followed by a space.
var taskPattern = regexp.MustCompile(`^(\s*(?:>\s*)*(?:[-*+]|\d+[.)])\s+\[)([ xX])(\]\s)`)

// ToggleTask ticks or unticks the task with the given index, counting from 0
// in the order the tasks appear. This is the same order in which the
// rendered page shows its checkboxes.
func ToggleTask(content string, index int) (string, error) {
	all, inCode := lines(content)
	count := 0
	for i, line := range all {
		if inCode[i] || !taskPattern.MatchString(line) {
			continue
		}
		if count == index {
			all[i] = taskPattern.ReplaceAllStringFunc(line, flipBox)
			return strings.Join(all, "\n"), nil
		}
		count++
	}
	return content, ErrNoSuchTask
}

// FixDueDays writes the days of the tasks in a text as fixed days: "@morgen"
// becomes "@27-12-2026".
func FixDueDays(content string, today time.Time) string {
	all, inCode := lines(content)
	for i, line := range all {
		if box := taskPattern.FindString(line); box != "" && !inCode[i] {
			all[i] = box + due.Fix(line[len(box):], today)
		}
	}
	return strings.Join(all, "\n")
}

// flipBox turns "[ ]" into "[x]" and the other way around.
func flipBox(task string) string {
	parts := taskPattern.FindStringSubmatch(task)
	box := "x"
	if parts[2] != " " {
		box = " "
	}
	return parts[1] + box + parts[3]
}

// Task is an open task in a note. Index is its number among all tasks of
// the note, as ToggleTask counts them.
type Task struct {
	Index int
	Text  string
	Due   time.Time // the day it is meant for; zero when it has none
}

// OpenTasks returns the tasks that are not ticked yet, in order.
func OpenTasks(content string) []Task {
	all, inCode := lines(content)
	var tasks []Task
	index := 0
	for i, line := range all {
		parts := taskPattern.FindStringSubmatch(line)
		if inCode[i] || parts == nil {
			continue
		}
		if parts[2] == " " {
			text, day := due.Cut(line[len(parts[0]):])
			tasks = append(tasks, Task{Index: index, Text: PlainText(text), Due: day})
		}
		index++
	}
	return tasks
}

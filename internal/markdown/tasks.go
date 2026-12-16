package markdown

import (
	"errors"
	"regexp"
	"strings"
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

// flipBox turns "[ ]" into "[x]" and the other way around.
func flipBox(task string) string {
	parts := taskPattern.FindStringSubmatch(task)
	box := "x"
	if parts[2] != " " {
		box = " "
	}
	return parts[1] + box + parts[3]
}

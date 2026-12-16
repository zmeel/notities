// Package diff compares two texts line by line, to show what changed
// between versions of a note.
package diff

import "strings"

// Kind says what happened to a line.
type Kind int

// The kinds of lines in a comparison.
const (
	Same Kind = iota
	Added
	Removed
	Skipped // a run of unchanged lines left out; Count says how many
)

// Line is one line of a comparison.
type Line struct {
	Kind  Kind
	Text  string
	Count int // for Skipped
}

// maxCells limits the work for very long texts; beyond it the comparison
// simply shows the old text as removed and the new text as added.
const maxCells = 4_000_000

// Lines compares old and new and returns every line of both, marked as
// unchanged, added or removed.
func Lines(old, new string) []Line {
	a, b := splitLines(old), splitLines(new)
	prefix := commonPrefix(a, b)
	suffix := commonSuffix(a[prefix:], b[prefix:])
	middleA, middleB := a[prefix:len(a)-suffix], b[prefix:len(b)-suffix]
	result := mark(a[:prefix], Same)
	result = append(result, compare(middleA, middleB)...)
	return append(result, mark(a[len(a)-suffix:], Same)...)
}

func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func commonPrefix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

func commonSuffix(a, b []string) int {
	n := 0
	for n < len(a) && n < len(b) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	return n
}

func mark(lines []string, kind Kind) []Line {
	result := make([]Line, len(lines))
	for i, text := range lines {
		result[i] = Line{Kind: kind, Text: text}
	}
	return result
}

// compare finds the longest common subsequence of a and b and walks it.
func compare(a, b []string) []Line {
	if len(a)*len(b) > maxCells {
		return append(mark(a, Removed), mark(b, Added)...)
	}
	return walk(a, b, lcsTable(a, b))
}

// walk goes through both texts along the longest common subsequence.
// Removed lines come before the lines that replace them.
func walk(a, b []string, lengths [][]int) []Line {
	var result []Line
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			result = append(result, Line{Kind: Same, Text: a[i]})
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || lengths[i+1][j] >= lengths[i][j+1]):
			result = append(result, Line{Kind: Removed, Text: a[i]})
			i++
		default:
			result = append(result, Line{Kind: Added, Text: b[j]})
			j++
		}
	}
	return result
}

// lcsTable holds, for every i and j, the length of the longest common
// subsequence of a[i:] and b[j:].
func lcsTable(a, b []string) [][]int {
	lengths := make([][]int, len(a)+1)
	for i := range lengths {
		lengths[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lengths[i][j] = lengths[i+1][j+1] + 1
			} else {
				lengths[i][j] = max(lengths[i+1][j], lengths[i][j+1])
			}
		}
	}
	return lengths
}

// Compact keeps changed lines with context unchanged lines around them,
// and replaces longer unchanged runs by one Skipped line.
func Compact(lines []Line, context int) []Line {
	var result []Line
	for start := 0; start < len(lines); {
		end := start
		for end < len(lines) && lines[end].Kind == Same {
			end++
		}
		if end == start {
			result = append(result, lines[start])
			start++
			continue
		}
		result = append(result, keepContext(lines[start:end], start == 0, end == len(lines), context)...)
		start = end
	}
	return result
}

// keepContext shortens a run of unchanged lines. At the start of the text
// only the lines before the first change matter, at the end only those
// after the last.
func keepContext(run []Line, atStart, atEnd bool, context int) []Line {
	head, tail := context, context
	if atStart {
		head = 0
	}
	if atEnd {
		tail = 0
	}
	if len(run) <= head+tail+1 {
		return run
	}
	result := append([]Line{}, run[:head]...)
	result = append(result, Line{Kind: Skipped, Count: len(run) - head - tail})
	return append(result, run[len(run)-tail:]...)
}

// Count returns how many lines were added and removed.
func Count(lines []Line) (added, removed int) {
	for _, line := range lines {
		switch line.Kind {
		case Added:
			added++
		case Removed:
			removed++
		}
	}
	return added, removed
}

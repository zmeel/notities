// Package due reads and shows the day a task is meant for, written in the
// text as "@15 maart". On saving that becomes a fixed day, "@15-03-2027",
// because "@morgen" would mean something else every day.
package due

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// layout is how a fixed day is written.
const layout = "02-01-2006"

// mention matches an "@" with what may be a day: numbers, a number with a
// word such as "15 maart", or one word. Group 1 is all after the "@".
var mention = regexp.MustCompile(`(?:^|[\s(])@(\d{1,4}[-/]\d{1,2}(?:[-/]\d{1,4})?|\d{1,2}\s+\p{L}+(?:\s+\d{4})?|\p{L}+)`)

var inlineCode = regexp.MustCompile("`[^`]*`")

// Fix writes the first day in the text of a task as a fixed day. A text
// that already has one, or that has none, stays as it is.
func Fix(text string, today time.Time) string {
	if _, _, _, ok := find(text, readFixed); ok {
		return text
	}
	start, end, day, ok := find(text, func(word string) (time.Time, bool) { return read(word, today) })
	if !ok {
		return text
	}
	return text[:start] + "@" + day.Format(layout) + text[end:]
}

// Cut splits the fixed day from the text of a task. Without one, the day is
// zero.
func Cut(text string) (string, time.Time) {
	start, end, day, ok := find(text, readFixed)
	if !ok {
		return text, time.Time{}
	}
	return text[:start] + text[end:], day
}

// ReadFixed reads the fixed day that the text starts with, "@" included,
// and returns how long it is; 0 when there is none.
func ReadFixed(text string) (time.Time, int) {
	start, end, day, ok := find(text, readFixed)
	if !ok || start != 0 {
		return time.Time{}, 0
	}
	return day, end
}

// find returns the first part of the text, with its "@", that read knows as
// a day. Days in code do not count.
func find(text string, read func(word string) (time.Time, bool)) (start, end int, day time.Time, ok bool) {
	visible := inlineCode.ReplaceAllStringFunc(text, func(code string) string { return strings.Repeat("`", len(code)) })
	for _, at := range mention.FindAllStringSubmatchIndex(visible, -1) {
		if !endsWord(visible[at[3]:]) {
			continue
		}
		if day, ok := read(visible[at[2]:at[3]]); ok {
			return at[2] - 1, at[3], day, true
		}
	}
	return 0, 0, time.Time{}, false
}

// endsWord reports whether a word can stop before the rest: "@morgen." is a
// day, "@morgen.nl" is not.
func endsWord(rest string) bool {
	first, size := utf8.DecodeRuneInString(rest)
	if strings.ContainsRune("-/.@", first) {
		first, _ = utf8.DecodeRuneInString(rest[size:])
	}
	return !unicode.IsLetter(first) && !unicode.IsDigit(first) && first != '_'
}

func readFixed(word string) (time.Time, bool) {
	day, err := time.ParseInLocation(layout, word, time.Local)
	return day, err == nil
}

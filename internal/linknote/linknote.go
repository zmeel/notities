// Package linknote reads and writes the lines of a link note. Each link is
// one Markdown task line, so the note stays readable as plain text:
//
//   - [ ] 2026-12-17 · [Title of the page](<https://example.com/page>) · comment #tag
//
// A ticked box means the link has been read. Tags end the line. Other lines are left alone.
package linknote

import (
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/markdown"
)

// ErrNotFound means the note has no line with that link.
var ErrNotFound = errors.New("link not found")

const (
	dateFormat = "2006-01-02"
	separator  = " · "
)

// Link is one line of a link note.
type Link struct {
	URL     string
	Title   string
	Comment string
	Tags    []string  // the tags at the end of the line, without "#"
	Added   time.Time // the day it came in
	Read    bool
}

// Line writes the link as a line of a link note.
func Line(link Link) string {
	box := "[ ]"
	if link.Read {
		box = "[x]"
	}
	title := link.Title
	if title == "" {
		title = link.URL
	}
	line := "- " + box + " " + link.Added.Format(dateFormat) + separator +
		"[" + escapeTitle(title) + "](<" + link.URL + ">)"
	if note := strings.Join(append(strings.Fields(link.Comment), hashed(link.Tags)...), " "); note != "" {
		line += separator + note
	}
	return line
}

func hashed(tags []string) []string {
	words := make([]string, len(tags))
	for i, tag := range tags {
		words[i] = "#" + tag
	}
	return words
}

// Parse returns the links in a note, in the order of the text, and the
// lines that are not links.
func Parse(content string) (links []Link, rest string) {
	pattern := linePattern()
	var others []string
	for _, line := range strings.Split(content, "\n") {
		if link, ok := parseLine(line, pattern); ok {
			links = append(links, link)
		} else {
			others = append(others, line)
		}
	}
	return links, strings.TrimSpace(strings.Join(others, "\n"))
}

// linePattern matches a line written by Line. The address may also be
// written without angle brackets, as people do when they edit by hand.
func linePattern() *regexp.Regexp {
	return regexp.MustCompile(`^- \[([ xX])\] (\d{4}-\d{2}-\d{2}) · ` +
		`\[((?:\\.|[^\]\\])*)\]\((?:<([^<>\s]+)>|([^()\s]+))\)(?: · (.*))?$`)
}

func parseLine(line string, pattern *regexp.Regexp) (Link, bool) {
	m := pattern.FindStringSubmatch(strings.TrimRight(line, "\r "))
	if m == nil {
		return Link{}, false
	}
	added, err := time.ParseInLocation(dateFormat, m[2], time.Local)
	if err != nil {
		return Link{}, false
	}
	link := Link{Read: m[1] != " ", Added: added, Title: unescapeTitle(m[3]), URL: m[4] + m[5]}
	link.Comment, link.Tags = markdown.CutTrailingTags(m[6])
	return link, true
}

func escapeTitle(title string) string {
	return strings.NewReplacer(`\`, `\\`, `[`, `\[`, `]`, `\]`).Replace(strings.Join(strings.Fields(title), " "))
}

func unescapeTitle(title string) string {
	return strings.NewReplacer(`\\`, `\`, `\[`, `[`, `\]`, `]`).Replace(title)
}

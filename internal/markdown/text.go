package markdown

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	titleLength   = 80
	summaryLength = 160
)

// DisplayTitle returns the title of a note: the title field when it is
// filled in, otherwise a title derived from the content. It returns ""
// for an empty note.
func DisplayTitle(title, content string) string {
	if title = strings.TrimSpace(title); title != "" {
		return title
	}
	first, _ := splitFirstLine(content)
	return shorten(PlainText(first), titleLength)
}

// TitleAndBody splits a note into the title shown above it and the text
// rendered below it. Without a title field, a short first line of plain
// text or a heading becomes the title and is left out of the body, so it
// is not shown twice. A list item, quote or long line stays in the body:
// removing it would lose text or change the order of task checkboxes.
func TitleAndBody(title, content string) (string, string) {
	if title = strings.TrimSpace(title); title != "" {
		return title, content
	}
	first, rest := splitFirstLine(content)
	plain := PlainText(first)
	if listOrQuote.MatchString(first) || utf8.RuneCountInString(plain) > titleLength {
		return shorten(plain, titleLength), content
	}
	return plain, rest
}

// Summary returns a short piece of plain text to show below a title in a
// list. When the title was derived from the first line, that line is skipped.
func Summary(title, content string) string {
	if strings.TrimSpace(title) == "" {
		_, content = splitFirstLine(content)
	}
	all, inCode := lines(content)
	var parts []string
	for i, line := range all {
		if text := PlainText(line); text != "" && !inCode[i] {
			parts = append(parts, text)
		}
	}
	return shorten(strings.Join(parts, " · "), summaryLength)
}

// splitFirstLine returns the first line that has text, and everything after it.
func splitFirstLine(content string) (first, rest string) {
	all, inCode := lines(content)
	for i, line := range all {
		if PlainText(line) != "" && !inCode[i] {
			return line, strings.Join(all[i+1:], "\n")
		}
	}
	return "", ""
}

var (
	blockPrefix = regexp.MustCompile(`^\s*(?:>\s*)*(?:#{1,6}\s+|(?:[-*+]|\d+[.)])\s+(?:\[[ xX]\]\s+)?)?`)
	wikiLink    = regexp.MustCompile(`\[\[([^\]|]+)(?:\|([^\]]+))?\]\]`)
	mdLink      = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	emphasis    = regexp.MustCompile("\\*\\*|__|~~|`")
	spaces      = regexp.MustCompile(`\s+`)
	listOrQuote = regexp.MustCompile(`^\s*(?:>|[-*+]\s|\d+[.)]\s)`)
)

// PlainText strips Markdown syntax and tags from one line of text.
func PlainText(line string) string {
	line = blockPrefix.ReplaceAllString(line, "")
	line = wikiLink.ReplaceAllStringFunc(line, wikiLinkText)
	line = mdLink.ReplaceAllString(line, "$1")
	line = emphasis.ReplaceAllString(line, "")
	line = tagPattern.ReplaceAllString(line, "$1")
	return strings.TrimSpace(spaces.ReplaceAllString(line, " "))
}

// wikiLinkText returns the label of [[Page|label]], or the page name.
func wikiLinkText(link string) string {
	parts := wikiLink.FindStringSubmatch(link)
	if parts[2] != "" {
		return parts[2]
	}
	return parts[1]
}

// shorten cuts text to at most max characters, ending with "…" when cut.
func shorten(text string, max int) string {
	if utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:max-1])) + "…"
}

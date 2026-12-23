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
	return shorten(FullTitle(title, content), titleLength)
}

// TitleAndBody splits a note into the title shown above it and the text
// rendered below it. Without a title field, a short first line of plain
// text or a heading becomes the title and is left out of the body, so it
// is not shown twice. A list item, quote or long line stays in the body:
// removing it would lose text or change the order of task checkboxes.
// Lines with only tags are left out too: the page shows those tags apart.
func TitleAndBody(title, content string) (string, string) {
	if title = strings.TrimSpace(title); title != "" {
		return title, WithoutTagLines(content)
	}
	first, rest := splitFirstLine(content)
	plain := PlainText(first)
	if listOrQuote.MatchString(first) || utf8.RuneCountInString(plain) > titleLength {
		return shorten(plain, titleLength), WithoutTagLines(content)
	}
	return plain, WithoutTagLines(rest)
}

// Summary returns a short piece of plain text to show below a title in a
// list. When the title was derived from the first line, that line is skipped.
func Summary(title, content string) string {
	return Excerpt(title, content, summaryLength)
}

// Excerpt is like Summary, but at most length characters long.
func Excerpt(title, content string, length int) string {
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
	return shorten(joinLines(parts), length)
}

// joinLines puts lines of text after each other. A line that ends a
// sentence is followed by a space; other lines, such as headings and list
// items, by a dot in the middle.
func joinLines(parts []string) string {
	var b strings.Builder
	for i, part := range parts {
		if i > 0 && strings.ContainsAny(parts[i-1][len(parts[i-1])-1:], ".!?:;") {
			b.WriteString(" ")
		} else if i > 0 {
			b.WriteString(" · ")
		}
		b.WriteString(part)
	}
	return b.String()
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
	// divider matches the line below a table header, such as "|---|:-:|",
	// and also a rule ("---"): neither has text to show.
	divider = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(?:\|\s*:?-+:?\s*)*\|?\s*$`)
)

// PlainText strips Markdown syntax and tags from one line of text.
func PlainText(line string) string {
	line = blockPrefix.ReplaceAllString(line, "")
	line = wikiLink.ReplaceAllStringFunc(line, wikiLinkText)
	line = mdLink.ReplaceAllString(line, "$1")
	line = tableCells(line)
	line = emphasis.ReplaceAllString(line, "")
	line = tagPattern.ReplaceAllString(line, "$1")
	return strings.TrimSpace(spaces.ReplaceAllString(line, " "))
}

// tableCells turns a table row into its cells with a dot in between, as
// "Naam · Platform", and the divider below a header into nothing. Wiki
// links are replaced before this, so their "|" is no cell border.
func tableCells(line string) string {
	if divider.MatchString(line) {
		return ""
	}
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "|") && !strings.HasSuffix(trimmed, "|") {
		return line
	}
	var cells []string
	for _, cell := range strings.Split(strings.ReplaceAll(trimmed, `\|`, "\x00"), "|") {
		if cell = strings.TrimSpace(cell); cell != "" {
			cells = append(cells, strings.ReplaceAll(cell, "\x00", "|"))
		}
	}
	return strings.Join(cells, " · ")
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

package markdown

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Ellipsis ends a title that was shortened. A link to such a title, as the
// Memos import writes them, matches any note whose title starts with the rest.
const Ellipsis = "…"

// FullTitle is the title of a note without shortening: the title field, or
// else the first line of text. It is what [[wiki links]] refer to.
func FullTitle(title, content string) string {
	if title = strings.TrimSpace(title); title != "" {
		return title
	}
	first, _ := splitFirstLine(content)
	return PlainText(first)
}

// TitleKey normalises a title for comparing: "Huis  Tuin" and "huis tuin"
// are the same page.
func TitleKey(title string) string {
	return strings.ToLower(tidySpaces(title))
}

// LinkTargets returns the keys of the titles the text links to with
// [[Title]] or [[Title|label]], without duplicates.
func LinkTargets(content string) []string {
	seen := make(map[string]bool)
	var keys []string
	forEachWikiLink(content, func(_ string, title, _ string) string {
		if key := TitleKey(title); key != "" && !seen[key] {
			seen[key] = true
			keys = append(keys, key)
		}
		return ""
	})
	return keys
}

// ResolveWikiLinks turns [[Title]] into ordinary Markdown links. Titles in
// ids link to that note; other titles link to the form for a new note with
// that title in topicID, which the page shows as a red link.
func ResolveWikiLinks(content string, ids map[string]int64, topicID int64) string {
	return forEachWikiLink(content, func(_ string, title, label string) string {
		if id, ok := ids[TitleKey(title)]; ok {
			return "[" + escapeLabel(label) + "](/notes/" + strconv.FormatInt(id, 10) + ")"
		}
		query := url.Values{"title": {title}}
		if topicID != 0 {
			query.Set("topic", strconv.FormatInt(topicID, 10))
		}
		return "[" + escapeLabel(label) + "](/notes/new?" + query.Encode() + ` "Bestaat nog niet")`
	})
}

// replaceWikiLink returns the replacement for one link, given the whole
// match, the title and the label shown.
type replaceWikiLink func(match, title, label string) string

// forEachWikiLink calls replace for every wiki link outside code and
// returns the text with the replacements.
func forEachWikiLink(content string, replace replaceWikiLink) string {
	all, inCode := lines(content)
	for i, line := range all {
		if !inCode[i] && strings.Contains(line, "[[") {
			all[i] = replaceInLine(line, replace)
		}
	}
	return strings.Join(all, "\n")
}

// replaceInLine replaces the wiki links in one line, except inside `code`.
func replaceInLine(line string, replace replaceWikiLink) string {
	var out strings.Builder
	last := 0
	for _, m := range wikiLink.FindAllStringSubmatchIndex(line, -1) {
		if insideInlineCode(line, m[0]) {
			continue
		}
		title := tidySpaces(line[m[2]:m[3]])
		label := title
		if m[4] >= 0 {
			label = tidySpaces(line[m[4]:m[5]])
		}
		out.WriteString(line[last:m[0]])
		out.WriteString(replace(line[m[0]:m[1]], title, label))
		last = m[1]
	}
	out.WriteString(line[last:])
	return out.String()
}

func tidySpaces(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// insideInlineCode reports whether position pos lies between backticks.
func insideInlineCode(line string, pos int) bool {
	return strings.Count(line[:pos], "`")%2 == 1
}

var markdownPunctuation = regexp.MustCompile("[\\\\`*_{}\\[\\]()<>#+!|~]")

// escapeLabel makes link text safe inside [...]: Markdown characters in a
// title must show as themselves.
func escapeLabel(label string) string {
	return markdownPunctuation.ReplaceAllString(label, `\$0`)
}

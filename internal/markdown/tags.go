package markdown

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// tagName is a tag without its "#".
const tagName = `[\p{L}\p{N}_][\p{L}\p{N}_/-]*`

// tagPattern matches #tag and nested #parent/child tags, as Memos writes
// them. A tag starts at the beginning of a line or after a space or bracket,
// so headings ("# Title") and links with anchors ("page#part") do not count.
var tagPattern = regexp.MustCompile(`(^|[\s(\[])#(` + tagName + `)`)

// tagLine matches a line with nothing but tags. Four spaces in front would
// make it code.
var tagLine = regexp.MustCompile(`^ {0,3}#` + tagName + `(?:,?\s+#` + tagName + `)*\s*$`)

// trailingTags matches the tags that end a text.
var trailingTags = regexp.MustCompile(`(?:^|\s)#` + tagName + `(?:,?\s+#` + tagName + `)*\s*$`)

var wholeTag = regexp.MustCompile(`^` + tagName + `$`)

var inlineCode = regexp.MustCompile("`[^`]*`")

// Tags returns the tags in the text, without "#", in order of appearance and
// without duplicates. Tags in code are ignored.
func Tags(content string) []string {
	all, inCode := lines(content)
	seen := make(map[string]bool)
	var tags []string
	for i, line := range all {
		if inCode[i] {
			continue
		}
		for _, tag := range tagsInLine(inlineCode.ReplaceAllString(line, "")) {
			if !seen[tag] {
				seen[tag] = true
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

func tagsInLine(line string) []string {
	var tags []string
	for _, match := range tagPattern.FindAllStringSubmatch(line, -1) {
		if tag := strings.Trim(match[2], "/-"); tag != "" {
			tags = append(tags, tag)
		}
	}
	return tags
}

// WithoutTagLines leaves out the lines that hold only tags, for reading a
// note. A tag in a sentence stays, because the sentence needs the word.
func WithoutTagLines(content string) string {
	all, inCode := lines(content)
	kept := make([]string, 0, len(all))
	for i, line := range all {
		if inCode[i] || !tagLine.MatchString(line) {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// CutTrailingTags splits a line of text from the tags at its end.
func CutTrailingTags(text string) (rest string, tags []string) {
	at := trailingTags.FindStringIndex(text)
	if at == nil {
		return strings.TrimSpace(text), nil
	}
	return strings.TrimSpace(text[:at[0]]), Tags(text[at[0]:])
}

// ReadTags reads tags typed in a field, with or without "#", with spaces or
// commas in between. It returns the first word that cannot be a tag as bad.
func ReadTags(input string) (tags []string, bad string) {
	words := strings.FieldsFunc(input, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	for _, word := range words {
		tag := strings.Trim(strings.TrimPrefix(word, "#"), "/-")
		if !wholeTag.MatchString(tag) {
			return nil, word
		}
		if !HasTag(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags, ""
}

// HasTag reports whether tag is one of the tags, ignoring case.
func HasTag(tags []string, tag string) bool {
	return slices.ContainsFunc(tags, func(t string) bool { return strings.EqualFold(t, tag) })
}

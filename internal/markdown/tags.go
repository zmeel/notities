package markdown

import (
	"regexp"
	"strings"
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

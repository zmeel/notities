package markdown

import (
	"regexp"
	"strings"
)

// tagPattern matches #tag and nested #parent/child tags, as Memos writes
// them. A tag starts at the beginning of a line or after a space or bracket,
// so headings ("# Title") and links with anchors ("page#part") do not count.
var tagPattern = regexp.MustCompile(`(^|[\s(\[])#([\p{L}\p{N}_][\p{L}\p{N}_/-]*)`)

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

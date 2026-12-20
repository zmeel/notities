package markdown

import "strings"

// HasHeading reports whether content has a heading, of any level, with
// exactly the given text, like "## Opvallend". It reads the lines as they
// are, so a heading inside a code block counts too.
func HasHeading(content, text string) bool {
	for line := range strings.SplitSeq(content, "\n") {
		if headingText(line) == text {
			return true
		}
	}
	return false
}

// headingText is the text of an ATX heading line, or "" for any other line.
func headingText(line string) string {
	line = strings.TrimSpace(line)
	level := len(line) - len(strings.TrimLeft(line, "#"))
	if level < 1 || level > 6 || (len(line) > level && line[level] != ' ') {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[level:]), "#"))
}

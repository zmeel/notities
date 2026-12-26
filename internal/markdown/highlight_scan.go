package markdown

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// delimiter is how a string starts and ends in a language.
type delimiter struct {
	open, close string
	multiline   bool // the string may go on past the end of a line
	escapes     bool // a backslash escapes the character after it
}

// length is the length of the string at the start of rest. A string that
// is not closed ends at the end of the line, or of the code.
func (d delimiter) length(rest string) int {
	for i := len(d.open); i < len(rest); i++ {
		switch {
		case d.escapes && rest[i] == '\\':
			i++
		case strings.HasPrefix(rest[i:], d.close):
			return i + len(d.close)
		case rest[i] == '\n' && !d.multiline:
			return i
		}
	}
	return len(rest)
}

// upTo is rest up to and with the first close after skip, or all of rest.
func upTo(rest string, skip int, close string) string {
	i := strings.Index(rest[skip:], close)
	if i < 0 {
		return rest
	}
	return rest[:skip+i+len(close)]
}

// lineEnd is the index of the end of the first line of rest.
func lineEnd(rest string) int {
	if i := strings.IndexByte(rest, '\n'); i >= 0 {
		return i
	}
	return len(rest)
}

// isWordRune reports whether r can be part of a name or number.
func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// isKeyEnd reports whether after starts with the ":" after a key.
func isKeyEnd(after string) bool {
	rest, ok := strings.CutPrefix(after, ":")
	return ok && (rest == "" || strings.ContainsAny(rest[:1], " \t\r\n"))
}

// afterSpace reports whether pos is at the start or after white space.
func (s *scanner) afterSpace() bool {
	return s.pos == 0 || strings.ContainsAny(s.src[s.pos-1:s.pos], " \t\r\n")
}

// afterWord reports whether pos is right after a letter, digit or "_".
func (s *scanner) afterWord() bool {
	r, _ := utf8.DecodeLastRuneInString(s.src[:s.pos])
	return s.pos > 0 && isWordRune(r)
}

// atLineStart reports whether only spaces and list dashes are before pos
// on its line, as before a key in YAML. It looks back no further than that:
// going back to the start of the line for every word takes very long when
// the code is one long line.
func (s *scanner) atLineStart() bool {
	before := strings.TrimRight(s.src[:s.pos], " \t-")
	return before == "" || strings.HasSuffix(before, "\n")
}

package markdown

import (
	"html"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The classes of the coloured pieces of code; app.css gives each a colour.
const (
	classComment = "hl-comment"
	classString  = "hl-string"
	classNumber  = "hl-number"
	classKeyword = "hl-keyword"
	classKey     = "hl-key" // a key in YAML or JSON
)

// Highlight returns code as HTML, with comments, strings, numbers, keywords
// and keys in <span>s with a class. It is not a parser: it reads the code
// from left to right, which is right for nearly all notes and harmless when
// not. ok is false for a language it does not know.
func Highlight(language, code string) (_ string, ok bool) {
	lang, ok := languageNamed(strings.ToLower(language))
	if !ok {
		return "", false
	}
	s := scanner{lang: lang, src: code}
	for s.pos < len(s.src) {
		s.step()
	}
	return s.out.String(), true
}

// scanner walks through code once and writes it out as HTML.
type scanner struct {
	lang language
	src  string
	pos  int
	out  strings.Builder
}

// step writes the piece of code at pos and moves past it.
func (s *scanner) step() {
	rest := s.src[s.pos:]
	if s.comment(rest) || s.quoted(rest) || s.number(rest) || s.word(rest) {
		return
	}
	_, size := utf8.DecodeRuneInString(rest)
	s.emit("", rest[:size])
}

// emit writes text, in a span with class unless class is "".
func (s *scanner) emit(class, text string) {
	if class != "" {
		s.out.WriteString(`<span class="` + class + `">`)
	}
	s.out.WriteString(html.EscapeString(text))
	if class != "" {
		s.out.WriteString("</span>")
	}
	s.pos += len(text)
}

// comment writes a comment that starts at rest.
func (s *scanner) comment(rest string) bool {
	if open := s.lang.blockComment[0]; open != "" && strings.HasPrefix(rest, open) {
		s.emit(classComment, upTo(rest, len(open), s.lang.blockComment[1]))
		return true
	}
	for _, marker := range s.lang.lineComments {
		if strings.HasPrefix(rest, marker) && (!s.lang.shellLike || s.afterSpace()) {
			s.emit(classComment, rest[:lineEnd(rest)])
			return true
		}
	}
	return false
}

// quoted writes a string that starts at rest.
func (s *scanner) quoted(rest string) bool {
	if s.lang.shellLike && s.afterWord() {
		return false // an apostrophe in a word, like "don't"
	}
	for _, d := range s.lang.strings {
		if strings.HasPrefix(rest, d.open) {
			text := rest[:d.length(rest)]
			s.emit(s.stringClass(rest[len(text):]), text)
			return true
		}
	}
	return false
}

// stringClass is classKey for a string followed by ":" in a language with
// keys, like "name": in JSON, and classString otherwise.
func (s *scanner) stringClass(after string) string {
	if s.lang.keys && strings.HasPrefix(strings.TrimLeft(after, " \t"), ":") {
		return classKey
	}
	return classString
}

// number writes a number that starts at rest, like 42, 0x1F or 1.5.
func (s *scanner) number(rest string) bool {
	if rest[0] < '0' || rest[0] > '9' || s.afterWord() {
		return false
	}
	end := strings.IndexFunc(rest, func(r rune) bool { return !isWordRune(r) && r != '.' })
	if end < 0 {
		end = len(rest)
	}
	s.emit(classNumber, rest[:end])
	return true
}

// word writes a name that starts at rest: a keyword, a key or plain.
func (s *scanner) word(rest string) bool {
	first, _ := utf8.DecodeRuneInString(rest)
	if !unicode.IsLetter(first) && first != '_' {
		return false
	}
	end := strings.IndexFunc(rest, func(r rune) bool {
		return !isWordRune(r) && !strings.ContainsRune(s.lang.wordExtras, r)
	})
	if end < 0 {
		end = len(rest)
	}
	s.emit(s.wordClass(rest[:end], rest[end:]), rest[:end])
	return true
}

// wordClass tells what a word is, given the code after it.
func (s *scanner) wordClass(word, after string) string {
	switch {
	case s.lang.keys && s.atLineStart() && isKeyEnd(after):
		return classKey // before keywords, for keys like "on:" in YAML
	case s.lang.isKeyword(word):
		return classKeyword
	}
	return ""
}

// Package contacts copies contacts from a CardDAV server into notes, and
// reads what a vCard says about someone.
package contacts

import (
	"errors"
	"slices"
	"strings"
)

// property is one line of a vCard, such as "TEL;TYPE=CELL:06 00 00 00 00".
type property struct {
	group  string   // ties lines together, such as "item1"
	name   string   // in capitals
	types  []string // the kinds of number or address, in capitals
	params []string // everything between the name and the value, as written
	value  string   // as written: with \n, \, and \;
}

var errNoCard = errors.New("this is not a vCard")

// parse splits a vCard into its properties.
func parse(data string) ([]property, error) {
	lines := unfold(data)
	if len(lines) == 0 || !strings.EqualFold(strings.TrimSpace(lines[0]), "BEGIN:VCARD") {
		return nil, errNoCard
	}
	var properties []property
	for _, line := range lines[1:] {
		if p, ok := parseLine(line); ok {
			properties = append(properties, p)
		}
	}
	return properties, nil
}

// unfold joins the lines a vCard breaks off: a line that starts with a
// space or tab continues the one above it.
func unfold(data string) []string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		switch {
		case isContinuation(line) && len(lines) > 0:
			lines[len(lines)-1] += line[1:]
		case line != "":
			lines = append(lines, line)
		}
	}
	return lines
}

func isContinuation(line string) bool {
	return strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
}

func parseLine(line string) (property, bool) {
	colon := indexOutsideQuotes(line, ':')
	if colon < 0 {
		return property{}, false
	}
	parts := strings.Split(line[:colon], ";")
	group, name, grouped := strings.Cut(parts[0], ".")
	if !grouped {
		group, name = "", parts[0]
	}
	p := property{group: group, name: strings.ToUpper(name), params: parts[1:], value: line[colon+1:]}
	for _, param := range parts[1:] {
		p.types = append(p.types, typesIn(param)...)
	}
	return p, true
}

// indexOutsideQuotes finds the first char that is not between quotes, as in
// TEL;LABEL="Werk: balie":010.
func indexOutsideQuotes(line string, char rune) int {
	quoted := false
	for i, r := range line {
		if r == '"' {
			quoted = !quoted
		}
		if r == char && !quoted {
			return i
		}
	}
	return -1
}

// typesIn reads "TYPE=HOME,VOICE" and also the bare "HOME" of old vCards.
func typesIn(param string) []string {
	key, value, named := strings.Cut(param, "=")
	if !named {
		value = key
	} else if !strings.EqualFold(key, "TYPE") {
		return nil
	}
	return strings.Split(strings.ToUpper(strings.Trim(value, `"`)), ",")
}

func (p property) is(kind string) bool {
	return slices.Contains(p.types, kind)
}

// text is the value with its escaped characters written out.
func (p property) text() string {
	return unescape(p.value)
}

// parts splits a value such as that of ADR or ORG at its semicolons.
func (p property) parts() []string {
	parts := p.rawParts()
	for i, part := range parts {
		parts[i] = unescape(part)
	}
	return parts
}

// rawParts is parts with the escaped characters as written.
func (p property) rawParts() []string {
	var parts []string
	start := 0
	for i := 0; i < len(p.value); i++ {
		switch p.value[i] {
		case '\\':
			i++ // the next character is escaped
		case ';':
			parts = append(parts, p.value[start:i])
			start = i + 1
		}
	}
	return append(parts, p.value[start:])
}

func unescape(value string) string {
	plain := strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";", `\:`, ":")
	return strings.TrimSpace(plain.Replace(value))
}

// withoutFiles leaves out photos, logos, sounds and keys. Notities does not
// show them, and they would make the database and its backups much larger.
func withoutFiles(data string) string {
	var kept strings.Builder
	skipping := false
	for _, line := range strings.SplitAfter(data, "\n") {
		if !isContinuation(line) {
			p, _ := parseLine(line)
			skipping = slices.Contains([]string{"PHOTO", "LOGO", "SOUND", "KEY"}, p.name)
		}
		if !skipping {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

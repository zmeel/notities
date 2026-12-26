package ical

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// document is a whole calendar text in lines, each unfolded. Changing one
// line keeps all others as they are, also those Notities does not know.
type document []string

// set puts a line in the appointment, in place of the ones with these names.
// Lines in a block inside it, such as a reminder, are left alone. An empty
// line only removes.
func (d document) set(line string, names ...string) document {
	var changed document
	depth := 0 // 1: directly in the appointment
	for _, old := range d {
		p := parseLine(old)
		edge := p.name == "BEGIN" || p.name == "END"
		if depth == 1 && line != "" && (edge || slices.Contains(names, p.name)) {
			changed, line = append(changed, line), "" // before a block inside, or at the end
		}
		if depth != 1 || !slices.Contains(names, p.name) {
			changed = append(changed, old)
		}
		depth += deeper(p, depth)
	}
	return changed
}

// deeper is how a line changes the depth: only a VEVENT counts from 0.
func deeper(p property, depth int) int {
	switch {
	case p.name == "BEGIN" && (depth > 0 || strings.EqualFold(p.value, "VEVENT")):
		return 1
	case p.name == "END" && depth > 0:
		return -1
	}
	return 0
}

const foldAt = 75 // bytes in a line, says the standard

// String folds long lines, never in the middle of a character.
func (d document) String() string {
	var b strings.Builder
	for _, line := range d {
		room := foldAt
		for len(line) > room {
			cut := room
			for cut > 1 && !utf8.RuneStart(line[cut]) {
				cut--
			}
			b.WriteString(line[:cut] + "\r\n ")
			line, room = line[cut:], foldAt-1
		}
		b.WriteString(line + "\r\n")
	}
	return b.String()
}

func escape(text string) string {
	plain := strings.Map(func(r rune) rune {
		if r < ' ' && r != '\n' && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, text)
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, ",", `\,`, ";", `\;`).Replace(plain)
}

package contacts

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// lineEnd is how the lines of a vCard end. XML drops the \r on the way from
// the server, so every card gets it back before it is sent.
const lineEnd = "\r\n"

// maxLine is the most bytes a line may have before it is folded.
const maxLine = 75

// card is a vCard that can be changed. Each line keeps the text it came
// with, so everything that is not changed stays exactly as it was.
type card struct {
	lines []cardLine
}

type cardLine struct {
	raw     string // with its folds; empty for a line that was removed
	prop    property
	isField bool // prop is filled in
}

func parseCard(data string) (*card, error) {
	if _, err := parse(data); err != nil {
		return nil, err
	}
	c := &card{}
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		switch {
		case isContinuation(line) && len(c.lines) > 0:
			c.lines[len(c.lines)-1].raw += lineEnd + line
		case line != "":
			c.lines = append(c.lines, cardLine{raw: line})
		}
	}
	for i := range c.lines {
		line := &c.lines[i]
		line.prop, line.isField = parseLine(strings.Join(unfold(line.raw), ""))
	}
	return c, nil
}

func (c *card) String() string {
	var b strings.Builder
	for _, line := range c.lines {
		if line.raw != "" {
			b.WriteString(line.raw + lineEnd)
		}
	}
	return b.String()
}

// find returns the places of all lines with this name.
func (c *card) find(name string) []int {
	var places []int
	for i, line := range c.lines {
		if line.isField && line.raw != "" && line.prop.name == name {
			places = append(places, i)
		}
	}
	return places
}

func (c *card) set(place int, p property) {
	c.lines[place] = cardLine{raw: fold(p.line()), prop: p, isField: true}
}

// add puts a new line at the end, before END:VCARD.
func (c *card) add(p property) {
	place := len(c.lines)
	if ends := c.find("END"); len(ends) > 0 {
		place = ends[len(ends)-1]
	}
	c.lines = slices.Insert(c.lines, place, cardLine{})
	c.set(place, p)
}

// remove takes a line out, with the lines that only say something about it,
// such as "item1.X-ABLabel" next to "item1.TEL". The other lines keep their
// place.
func (c *card) remove(place int) {
	group := c.lines[place].prop.group
	c.lines[place].raw = ""
	c.removeFromGroup(group, "X-AB")
}

// removeFromGroup removes the lines of a group whose name starts with prefix.
func (c *card) removeFromGroup(group, prefix string) {
	for i, line := range c.lines {
		if group != "" && line.prop.group == group && strings.HasPrefix(line.prop.name, prefix) {
			c.lines[i].raw = ""
		}
	}
}

// line writes a property the way a vCard does, without folds.
func (p property) line() string {
	start := p.name
	if p.group != "" {
		start = p.group + "." + p.name
	}
	return strings.Join(append([]string{start}, p.params...), ";") + ":" + p.value
}

// fold breaks a long line, never in the middle of a character.
func fold(line string) string {
	var b strings.Builder
	width := 0
	for _, r := range line {
		size := utf8.RuneLen(r)
		if width+size > maxLine {
			b.WriteString(lineEnd + " ")
			width = 1
		}
		b.WriteRune(r)
		width += size
	}
	return b.String()
}

func escape(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	return strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", "", ",", `\,`, ";", `\;`).Replace(value)
}

// withValue returns the property with another text. An encoding such as
// quoted-printable goes, because the new text is written plainly.
func (p property) withValue(raw string) property {
	p.value = raw
	p.params = slices.DeleteFunc(slices.Clone(p.params), func(param string) bool {
		name, _, _ := strings.Cut(strings.ToUpper(param), "=")
		return name == "ENCODING" || name == "CHARSET" || name == "QUOTED-PRINTABLE"
	})
	return p
}

// withPart returns the property with one part changed, such as the town in
// an address. The other parts stay as written.
func (p property) withPart(index int, value string) property {
	parts := p.rawParts()
	for len(parts) <= index {
		parts = append(parts, "")
	}
	parts[index] = escape(value)
	return p.withValue(strings.Join(parts, ";"))
}

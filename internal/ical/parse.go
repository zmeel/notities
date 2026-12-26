// Package ical reads appointments in the iCalendar format (RFC 5545) and
// works out on which days a repeating one takes place.
package ical

import (
	"errors"
	"strings"
	"time"
)

var errNoCalendar = errors.New("this is not an iCalendar text")

// property is one line, such as "DTSTART;TZID=Europe/Amsterdam:20261228T100000".
type property struct {
	name   string            // in capitals
	params map[string]string // the names in capitals
	value  string            // as written
}

// component is a VEVENT: the lines between its BEGIN and END.
type component []property

func (c component) all(name string) []property {
	var found []property
	for _, p := range c {
		if p.name == name {
			found = append(found, p)
		}
	}
	return found
}

// first returns the first property with this name, or an empty one.
func (c component) first(name string) property {
	for _, p := range c {
		if p.name == name {
			return p
		}
	}
	return property{}
}

func (c component) text(name string) string { return unescape(c.first(name).value) }

// parse returns the appointments in a text. What is inside them, such as a
// reminder, and other blocks, such as time zones, are left out.
func parse(data string) ([]component, error) {
	if data = strings.TrimSpace(data); !strings.HasPrefix(strings.ToUpper(data), "BEGIN:VCALENDAR") {
		return nil, errNoCalendar
	}
	events, inside := []component(nil), 0 // inside: how deep the line is in an appointment
	for _, line := range unfold(data) {
		p := parseLine(line)
		switch {
		case p.name == "BEGIN" && inside > 0:
			inside++
		case p.name == "BEGIN" && strings.EqualFold(p.value, "VEVENT"):
			events, inside = append(events, nil), 1
		case p.name == "END" && inside > 0:
			inside--
		case inside == 1:
			events[len(events)-1] = append(events[len(events)-1], p)
		}
	}
	return events, nil
}

// unfold joins the lines that were broken off: a line that starts with a
// space or tab continues the one above it.
func unfold(data string) []string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(data, "\r\n", "\n"), "\n") {
		if len(lines) > 0 && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) {
			lines[len(lines)-1] += line[1:]
		} else if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func parseLine(line string) property {
	start, value := cutOutsideQuotes(line, ':')
	name, rest := cutOutsideQuotes(start, ';')
	p := property{name: strings.ToUpper(name), params: map[string]string{}, value: value}
	for rest != "" {
		var param string
		param, rest = cutOutsideQuotes(rest, ';')
		key, value, _ := strings.Cut(param, "=")
		p.params[strings.ToUpper(key)] = strings.Trim(value, `"`)
	}
	return p
}

// cutOutsideQuotes cuts a line at the first char that is not between quotes.
func cutOutsideQuotes(line string, char rune) (before, after string) {
	quoted := false
	for i, r := range line {
		if r == '"' {
			quoted = !quoted
		}
		if r == char && !quoted {
			return line[:i], line[i+1:]
		}
	}
	return line, ""
}

func unescape(value string) string {
	plain := strings.NewReplacer(`\\`, `\`, `\n`, "\n", `\N`, "\n", `\,`, ",", `\;`, ";")
	return strings.TrimSpace(plain.Replace(value))
}

// WithoutFiles leaves out attachments, which can be written into the text
// and would make the database much larger.
func WithoutFiles(data string) string {
	var kept strings.Builder
	skipping := false
	for _, line := range strings.SplitAfter(data, "\n") {
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			skipping = parseLine(line).name == "ATTACH"
		}
		if !skipping {
			kept.WriteString(line)
		}
	}
	return kept.String()
}

// moment is a time as written: the clock in some zone, or only a day.
type moment struct {
	clock  time.Time // the date and time on the clock, always in UTC
	zone   *time.Location
	allDay bool
}

// at is the moment as a real time. A day starts at midnight in its zone.
func (m moment) at() time.Time { return inZone(m.clock, m.zone) }

func inZone(clock time.Time, zone *time.Location) time.Time {
	return time.Date(clock.Year(), clock.Month(), clock.Day(), clock.Hour(), clock.Minute(), clock.Second(), 0, zone)
}

const (
	dayLayout  = "20060102"
	timeLayout = "20060102T150405"
)

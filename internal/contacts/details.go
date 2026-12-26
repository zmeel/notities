package contacts

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Kind says what the value of a Field is, so a page can link it.
type Kind int

// The kinds of values a contact can have.
const (
	Text Kind = iota
	Phone
	Email
	Website
)

// Field is one thing known about a contact, such as the label "Mobiel" with
// a number.
type Field struct {
	Label string
	Value string // can have several lines, such as an address
	Kind  Kind

	mobile bool
}

// Details is what a vCard says about someone, ready to show.
type Details struct {
	Name     string
	Org      string
	JobTitle string
	Fields   []Field
}

// unnamed is the name of a contact without a name, company or number.
const unnamed = "Naamloos contact"

// Read reads a vCard. The age of someone with a birthday is that on now.
func Read(data string, now time.Time) (Details, error) {
	properties, err := parse(data)
	if err != nil {
		return Details{}, err
	}
	var d Details
	for _, name := range fieldOrder() {
		for _, p := range properties {
			if p.name == name && p.text() != "" {
				d.add(p, customLabel(properties, p.group), now)
			}
		}
	}
	d.Name = nameOf(properties, d)
	return d, nil
}

// fieldOrder is the order in which the page shows what it knows.
func fieldOrder() []string {
	return []string{"ORG", "TITLE", "NICKNAME", "TEL", "EMAIL", "ADR", "BDAY", "URL", "NOTE"}
}

// add puts one property of the vCard in the details.
func (d *Details) add(p property, custom string, now time.Time) {
	switch p.name {
	case "ORG":
		d.Org = joinFilled(p.parts(), ", ")
	case "TITLE":
		d.JobTitle = p.text()
	default:
		if f := fieldOf(p, custom, now); f.Value != "" {
			d.Fields = append(d.Fields, f)
		}
	}
}

func fieldOf(p property, custom string, now time.Time) Field {
	switch p.name {
	case "TEL":
		value := strings.TrimPrefix(p.text(), "tel:")
		return Field{Label: phoneLabel(p, custom), Value: value, Kind: Phone, mobile: p.isMobile()}
	case "EMAIL":
		return Field{Label: placeLabel("E-mail", p, custom), Value: p.text(), Kind: Email}
	case "ADR":
		return Field{Label: placeLabel("Adres", p, custom), Value: address(p.parts())}
	case "BDAY":
		return Field{Label: "Verjaardag", Value: birthday(p.text(), now)}
	case "URL":
		return Field{Label: "Website", Value: p.text(), Kind: Website}
	case "NICKNAME":
		return Field{Label: "Bijnaam", Value: p.text()}
	}
	return Field{Label: "In Synology", Value: p.text()} // NOTE
}

func (p property) isMobile() bool {
	return p.is("CELL") || p.is("IPHONE")
}

// nameOf is the name to show: that of the person, or else the company, or
// else a number or address, so a contact always has a title.
func nameOf(properties []property, d Details) string {
	var full, parts string
	for _, p := range properties {
		switch p.name {
		case "FN":
			full = cmp.Or(full, p.text())
		case "N":
			parts = joinName(p.padded())
		}
	}
	first := ""
	if len(d.Fields) > 0 {
		first = d.Fields[0].Value
	}
	name := cmp.Or(full, parts, d.Org, first, unnamed)
	return strings.Join(strings.Fields(name), " ")
}

// joinName writes the parts of a name in the order people say them. In a
// vCard they are: family, given, additional, prefix, suffix. The additional
// ones are a list with commas.
func joinName(n []string) string {
	return joinFilled([]string{n[3], n[1], strings.ReplaceAll(n[2], ",", " "), n[0], n[4]}, " ")
}

// customLabel is the label someone typed themselves. Apple writes it as
// "item1.X-ABLabel:Balie" next to "item1.TEL:...", and wraps its own names,
// as in "_$!<Work>!$_".
func customLabel(properties []property, group string) string {
	if group == "" {
		return ""
	}
	for _, p := range properties {
		if p.name == "X-ABLABEL" && p.group == group {
			return strings.TrimSuffix(strings.TrimPrefix(p.text(), "_$!<"), ">!$_")
		}
	}
	return ""
}

func phoneLabel(p property, custom string) string {
	switch {
	case p.is("FAX"):
		return "Fax"
	case p.isMobile(), strings.EqualFold(custom, "mobile"):
		return "Mobiel"
	case p.is("WORK"), strings.EqualFold(custom, "work"):
		return "Werk"
	case p.is("HOME"), strings.EqualFold(custom, "home"):
		return "Thuis"
	}
	return cmp.Or(custom, "Telefoon")
}

func placeLabel(what string, p property, custom string) string {
	switch {
	case p.is("WORK"), strings.EqualFold(custom, "work"):
		return what + " werk"
	case p.is("HOME"), strings.EqualFold(custom, "home"):
		return what + " privé"
	case custom != "" && !strings.EqualFold(custom, "other"):
		return what + " (" + custom + ")"
	}
	return what
}

// address writes an address the Dutch way: the street, then the postal code
// with the town. The parts come in the order of the vCard: box, extra,
// street, town, region, postal code, country.
func address(parts []string) string {
	p := append(slices.Clone(parts), "", "", "", "", "", "", "")
	town := joinFilled([]string{p[5], p[3]}, " ")
	return joinFilled([]string{p[2], p[1], p[0], town, p[4], p[6]}, "\n")
}

func joinFilled(parts []string, separator string) string {
	filled := slices.DeleteFunc(slices.Clone(parts), func(part string) bool { return part == "" })
	return strings.Join(filled, separator)
}

var monthNames = [...]string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// noYear is the year Apple writes for a birthday without a year.
const noYear = 1604

// birthday writes a date such as 1986-03-14 as "14 maart 1986 (40 jaar)".
// Without a year only the day shows; anything else stays as it is.
func birthday(value string, now time.Time) string {
	born, hasYear, ok := parseBirthday(value)
	if !ok {
		return value
	}
	day := fmt.Sprintf("%d %s", born.Day(), monthNames[born.Month()-1])
	if !hasYear {
		return day
	}
	return fmt.Sprintf("%s %d (%d jaar)", day, born.Year(), age(born, now))
}

// parseBirthday reads a date such as 1986-03-14, or --03-14 without a year.
func parseBirthday(value string) (born time.Time, hasYear, ok bool) {
	date, _, _ := strings.Cut(value, "T")
	date = strings.ReplaceAll(date, "-", "")
	if len(date) == len("0314") {
		date = strconv.Itoa(noYear) + date
	}
	born, err := time.Parse("20060102", date)
	return born, born.Year() != noYear, err == nil
}

func age(born, now time.Time) int {
	years := now.Year() - born.Year()
	if now.Month() < born.Month() || (now.Month() == born.Month() && now.Day() < born.Day()) {
		years--
	}
	return years
}

// MainPhone is the number to show in a list: a mobile one when there is one.
func (d Details) MainPhone() string {
	first := ""
	for _, f := range d.Fields {
		if f.Kind == Phone && f.mobile {
			return f.Value
		}
		if f.Kind == Phone {
			first = cmp.Or(first, f.Value)
		}
	}
	return first
}

// Markdown writes the details as a list, for the export.
func (d Details) Markdown() string {
	var b strings.Builder
	if about := joinFilled([]string{d.JobTitle, d.Org}, ", "); about != "" {
		b.WriteString("- Werk: " + about + "\n")
	}
	for _, f := range d.Fields {
		b.WriteString("- " + f.Label + ": " + strings.ReplaceAll(f.Value, "\n", ", ") + "\n")
	}
	return b.String()
}

// searchText is everything known about a contact, a line per value.
func (d Details) searchText() string {
	lines := []string{d.Name, d.JobTitle, d.Org}
	for _, f := range d.Fields {
		lines = append(lines, f.Value)
	}
	return joinFilled(lines, "\n")
}

// countryCode is the start of a Dutch number written for abroad; without it
// the number starts with a 0.
const countryCode = "31"

// numbers lists the phone numbers as digits only, both as 0612... and as
// 31612..., so a number is found however it is typed.
func (d Details) numbers() string {
	var all []string
	for _, f := range d.Fields {
		if f.Kind != Phone {
			continue
		}
		digits := strings.TrimPrefix(onlyDigits(f.Value), "00")
		if national, ok := strings.CutPrefix(digits, "0"); ok {
			digits = countryCode + national
		}
		all = append(all, digits)
		if national, ok := strings.CutPrefix(digits, countryCode); ok {
			all = append(all, "0"+strings.TrimPrefix(national, "0"))
		}
	}
	return strings.Join(all, " ")
}

func onlyDigits(value string) string {
	return strings.Map(func(r rune) rune {
		if r < '0' || r > '9' {
			return -1
		}
		return r
	}, value)
}

package contacts

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"time"
)

// Form is what can be edited of a contact, as text for a form.
type Form struct {
	Given     string
	Family    string
	Org       string
	JobTitle  string
	Nickname  string
	Birthday  string // as 14-03-1986, or 14-03 without a year
	Note      string
	Phones    []Entry
	Emails    []Entry
	Addresses []Entry
	Websites  []Entry
}

// Entry is one of possibly several numbers or addresses. An address uses
// the fields after Value instead of Value.
type Entry struct {
	Place int    // which one it is in the vCard, from 0; NewEntry for a new one
	Label string // one of the Label constants
	Own   string // the label someone typed, with LabelOwn

	Value                             string
	Street, PostalCode, Town, Country string
}

// NewEntry is the Place of an entry that is not in the vCard yet.
const NewEntry = -1

// The labels an entry can have. LabelOwn is a label typed on another device;
// it can be kept, not made.
const (
	LabelMobile = "mobile"
	LabelHome   = "home"
	LabelWork   = "work"
	LabelFax    = "fax"
	LabelOther  = "other"
	LabelOwn    = "own"
)

// IsEmpty reports whether nothing is filled in; saving removes the entry.
func (e Entry) IsEmpty() bool {
	return e.Value+e.Street+e.PostalCode+e.Town+e.Country == ""
}

// Fingerprint identifies the contents of a vCard as Notities keeps it. A
// form carries it along, to notice that a contact changed in the meantime.
func Fingerprint(data string) string {
	plain := strings.TrimSpace(strings.ReplaceAll(withoutFiles(data), "\r\n", "\n"))
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// FormOf reads what can be edited from a vCard.
func FormOf(data string) (Form, error) {
	properties, err := parse(data)
	if err != nil {
		return Form{}, err
	}
	line := func(name string) string { return oneLine(firstNamed(properties, name).text()) }
	name, org := firstNamed(properties, "N").padded(), firstNamed(properties, "ORG").padded()
	f := Form{
		Given: oneLine(name[1]), Family: oneLine(name[0]), Org: oneLine(org[0]),
		JobTitle: line("TITLE"), Nickname: line("NICKNAME"),
		Birthday: birthdayField(line("BDAY")), Note: firstNamed(properties, "NOTE").text(),
		Phones: entriesOf(properties, "TEL"), Emails: entriesOf(properties, "EMAIL"),
		Addresses: entriesOf(properties, "ADR"), Websites: entriesOf(properties, "URL"),
	}
	if full := line("FN"); f.Given+f.Family == "" && full != f.Org {
		f.Given = full // some apps only write the full name
	}
	return f, nil
}

// firstNamed returns the first property with this name, or an empty one.
func firstNamed(properties []property, name string) property {
	i := slices.IndexFunc(properties, func(p property) bool { return p.name == name })
	if i < 0 {
		return property{name: name}
	}
	return properties[i]
}

// padded returns the parts of a value, with empty ones for those missing.
func (p property) padded() []string {
	return append(p.parts(), "", "", "", "", "", "", "")
}

// oneLine fits a text in a form field of one line, as the browser would.
func oneLine(value string) string {
	var lines []string
	for _, line := range strings.FieldsFunc(value, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, ", ")
}

// entriesOf lists the properties with this name. Empty ones are left out,
// but do count for the place of the others.
func entriesOf(properties []property, name string) []Entry {
	var entries []Entry
	place := 0
	for _, p := range properties {
		if p.name != name {
			continue
		}
		if e := entryOf(p, customLabel(properties, p.group)); !e.IsEmpty() {
			e.Place = place
			entries = append(entries, e)
		}
		place++
	}
	return entries
}

func entryOf(p property, custom string) Entry {
	e := Entry{Label: labelOf(p, custom)}
	if e.Label == LabelOwn {
		e.Own = custom
	}
	switch p.name {
	case "ADR":
		parts := p.padded()
		e.Street, e.PostalCode = oneLine(parts[2]), oneLine(parts[5])
		e.Town, e.Country = oneLine(parts[3]), oneLine(parts[6])
	case "TEL":
		e.Value = oneLine(strings.TrimPrefix(p.text(), "tel:"))
	default:
		e.Value = oneLine(p.text())
	}
	return e
}

// labelOf returns which of the known labels a property has.
func labelOf(p property, custom string) string {
	switch {
	case p.is("FAX"):
		return LabelFax
	case p.isMobile(), strings.EqualFold(custom, "mobile"):
		return LabelMobile
	case p.is("WORK"), strings.EqualFold(custom, "work"):
		return LabelWork
	case p.is("HOME"), strings.EqualFold(custom, "home"):
		return LabelHome
	case custom != "" && !strings.EqualFold(custom, "other"):
		return LabelOwn
	}
	return LabelOther
}

// birthdayField writes a birthday for the form. A text that is not a date
// stays as it is.
func birthdayField(value string) string {
	born, hasYear, ok := parseBirthday(value)
	switch {
	case !ok:
		return value
	case !hasYear:
		return born.Format("02-01")
	}
	return born.Format("02-01-2006")
}

// readBirthday reads a birthday typed in the form.
func readBirthday(value string) (born time.Time, hasYear, ok bool) {
	value = strings.NewReplacer("/", "-", ".", "-", " ", "").Replace(value)
	if born, err := time.Parse("2-1-2006", value); err == nil {
		return born, true, born.Year() > noYear
	}
	born, err := time.Parse("2-1-2006", value+"-1604")
	return born, false, err == nil
}

// Fields lists what is filled in, to show next to a newer version.
func (f Form) Fields() []Field {
	fields := []Field{
		{Label: "Naam", Value: joinFilled([]string{f.Given, f.Family}, " ")}, {Label: "Bedrijf", Value: f.Org},
		{Label: "Functie", Value: f.JobTitle}, {Label: "Bijnaam", Value: f.Nickname},
		{Label: "Verjaardag", Value: f.Birthday}, {Label: "In Synology", Value: f.Note},
	}
	lists := []struct {
		label   string
		entries []Entry
	}{{"Telefoon", f.Phones}, {"E-mail", f.Emails}, {"Adres", f.Addresses}, {"Website", f.Websites}}
	for _, list := range lists {
		for _, e := range list.entries {
			value := joinFilled([]string{e.Value, e.Street, e.PostalCode, e.Town, e.Country}, " ")
			fields = append(fields, Field{Label: list.label, Value: value})
		}
	}
	return slices.DeleteFunc(fields, func(field Field) bool { return field.Value == "" })
}

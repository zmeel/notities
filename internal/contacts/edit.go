package contacts

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"
)

// Problems with what was filled in.
var (
	ErrNoName   = errors.New("a contact needs a name, a company or a number")
	ErrBirthday = errors.New("the birthday is not a date")
	errPlace    = errors.New("the form has an entry the contact does not have")
)

// Edit returns the vCard with the form filled in. Only what differs from
// the vCard changes; all other lines stay exactly as they are.
func Edit(data string, form Form) (string, error) {
	old, err := FormOf(data)
	if err != nil {
		return "", err
	}
	c, err := parseCard(data)
	if err != nil {
		return "", err
	}
	form = form.tidy()
	c.setText("TITLE", old.JobTitle, form.JobTitle)
	c.setText("NICKNAME", old.Nickname, form.Nickname)
	c.setText("NOTE", old.Note, form.Note)
	err = errors.Join(c.setBirthday(old.Birthday, form.Birthday), c.setLists(old, form), c.setName(old, form))
	return c.String(), err
}

// setLists changes everything a contact can have more than one of.
func (c *card) setLists(old, form Form) error {
	return errors.Join(
		c.setEntries("TEL", old.Phones, form.Phones), c.setEntries("EMAIL", old.Emails, form.Emails),
		c.setEntries("ADR", old.Addresses, form.Addresses), c.setEntries("URL", old.Websites, form.Websites),
	)
}

// tidy trims what was typed, so only real changes count.
func (f Form) tidy() Form {
	for _, field := range []*string{&f.Given, &f.Family, &f.Org, &f.JobTitle, &f.Nickname, &f.Birthday} {
		*field = oneLine(*field)
	}
	f.Note = strings.TrimSpace(strings.ReplaceAll(f.Note, "\r\n", "\n"))
	f.Phones, f.Emails = tidyEntries(f.Phones), tidyEntries(f.Emails)
	f.Addresses, f.Websites = tidyEntries(f.Addresses), tidyEntries(f.Websites)
	return f
}

func tidyEntries(entries []Entry) []Entry {
	tidied := slices.Clone(entries)
	for i := range tidied {
		e := &tidied[i]
		for _, field := range []*string{&e.Value, &e.Street, &e.PostalCode, &e.Town, &e.Country} {
			*field = oneLine(*field)
		}
	}
	return tidied
}

// setText changes the first property with this name, adds it or removes it.
func (c *card) setText(name, old, value string) {
	if old == value {
		return
	}
	places := c.find(name)
	switch {
	case len(places) == 0:
		c.add(property{name: name, value: escape(value)})
	case value == "":
		c.remove(places[0])
	default:
		c.set(places[0], c.lines[places[0]].prop.withValue(escape(value)))
	}
}

// setBirthday replaces the birthday when it changed.
func (c *card) setBirthday(old, value string) error {
	if old == value {
		return nil
	}
	written := ""
	if places := c.find("BDAY"); len(places) > 0 {
		written = c.lines[places[0]].prop.value
		c.remove(places[0])
	}
	if value == "" {
		return nil
	}
	born, hasYear, ok := readBirthday(value)
	if !ok {
		return ErrBirthday
	}
	c.add(birthdayProperty(born, hasYear, written))
	return nil
}

// birthdayProperty writes a date like 1986-03-14. Without a year it follows
// the way the card already did that, and else that of Apple: the year 1604,
// marked as not known.
func birthdayProperty(born time.Time, hasYear bool, before string) property {
	p := property{name: "BDAY", value: born.Format("2006-01-02")}
	if !hasYear && strings.HasPrefix(before, "--") {
		p.value = born.Format("--01-02")
	} else if !hasYear {
		p.params = []string{"X-APPLE-OMIT-YEAR=1604"}
	}
	return p
}

// setName writes the name and the company. The full name, which other apps
// show, follows when one of its parts changed.
func (c *card) setName(old, form Form) error {
	full := firstNamed(c.properties(), "FN").text()
	moved := old.Org != form.Org
	if moved {
		c.setPart("ORG", 0, form.Org)
	}
	renamed := old.Given != form.Given || old.Family != form.Family
	if renamed {
		c.setPart("N", 0, form.Family)
		c.setPart("N", 1, form.Given)
	}
	if full != "" && !renamed && (!moved || oneLine(full) != old.Org) {
		return nil
	}
	return c.setFullName(full, form)
}

func (c *card) setFullName(old string, form Form) error {
	name := c.fullName(form)
	if name == "" {
		return ErrNoName
	}
	c.setText("FN", old, name)
	return nil
}

// fullName is the name of a person, or else the company, or else a number.
func (c *card) fullName(form Form) string {
	parts := firstNamed(c.properties(), "N").padded()
	return oneLine(cmp.Or(joinName(parts), form.Org, firstValue(form.Phones), firstValue(form.Emails)))
}

// firstValue is the first entry that is filled in, for a contact that has
// no other name.
func firstValue(entries []Entry) string {
	for _, e := range entries {
		if e.Value != "" {
			return e.Value
		}
	}
	return ""
}

// setPart changes one part of the first property with this name.
func (c *card) setPart(name string, index int, value string) {
	if places := c.find(name); len(places) > 0 {
		c.set(places[0], c.lines[places[0]].prop.withPart(index, value))
		return
	}
	c.add(property{name: name}.withPart(index, value))
}

// properties lists what the card has now.
func (c *card) properties() []property {
	var properties []property
	for _, line := range c.lines {
		if line.isField && line.raw != "" {
			properties = append(properties, line.prop)
		}
	}
	return properties
}

// setEntries changes, removes and adds the properties with this name. An
// entry that is missing from the form stays: only an empty one is removed.
func (c *card) setEntries(name string, old, entries []Entry) error {
	places := c.find(name)
	for _, e := range entries {
		if e.Place == NewEntry {
			continue
		}
		i := slices.IndexFunc(old, func(o Entry) bool { return o.Place == e.Place })
		if i < 0 {
			return errPlace
		}
		c.setEntry(places[e.Place], old[i], e)
	}
	c.addEntries(name, entries)
	return nil
}

func (c *card) addEntries(name string, entries []Entry) {
	for _, e := range entries {
		if e.Place == NewEntry && !e.IsEmpty() {
			c.add(property{name: name}.withEntry(Entry{}, e).withLabel(e.Label))
		}
	}
}

func (c *card) setEntry(place int, old, e Entry) {
	if e.IsEmpty() {
		c.remove(place)
		return
	}
	p := c.lines[place].prop
	changed := p.withEntry(old, e)
	if e.Label != old.Label && e.Label != LabelOwn {
		c.removeFromGroup(p.group, "X-ABLABEL")
		changed = changed.withLabel(e.Label)
	}
	if changed.line() != p.line() {
		c.set(place, changed)
	}
}

// withEntry returns the property with the values that changed.
func (p property) withEntry(old, e Entry) property {
	if p.name == "ADR" {
		return p.withAddress(old, e)
	}
	if old.Value == e.Value {
		return p
	}
	if p.name == "URL" { // an address, in which a comma needs no backslash
		return p.withValue(e.Value)
	}
	if strings.HasPrefix(p.value, "tel:") {
		return p.withValue("tel:" + strings.ReplaceAll(e.Value, " ", "-"))
	}
	return p.withValue(escape(e.Value))
}

// withAddress changes the parts of an address that differ. The parts that
// the form does not show, such as a postal box, stay.
func (p property) withAddress(old, e Entry) property {
	const parts = 7
	if p.value == "" {
		p.value = strings.Repeat(";", parts-1)
	}
	for index, values := range map[int][2]string{
		2: {old.Street, e.Street}, 3: {old.Town, e.Town},
		5: {old.PostalCode, e.PostalCode}, 6: {old.Country, e.Country},
	} {
		if values[0] != values[1] {
			p = p.withPart(index, values[1])
		}
	}
	return p
}

// withLabel returns the property with another label. Types that say
// something else, such as PREF for the preferred number, stay.
func (p property) withLabel(label string) property {
	labels := map[string]string{LabelMobile: "CELL", LabelHome: "HOME", LabelWork: "WORK", LabelFax: "FAX"}
	var params []string
	for _, param := range p.params {
		if param = withoutLabels(param); param != "" {
			params = append(params, param)
		}
	}
	if kind := labels[label]; kind != "" {
		params = append(params, "TYPE="+kind)
	}
	p.params = params
	return p
}

// withoutLabels takes the types that name a label out of a parameter, and
// returns "" when nothing is left.
func withoutLabels(param string) string {
	if typesIn(param) == nil {
		return param
	}
	key, value, named := strings.Cut(param, "=")
	if !named {
		key, value = "", param
	}
	kept := slices.DeleteFunc(strings.Split(strings.Trim(value, `"`), ","), func(kind string) bool {
		return slices.Contains([]string{"CELL", "IPHONE", "HOME", "WORK", "FAX", "MAIN", "PAGER", "OTHER"}, strings.ToUpper(kind))
	})
	if len(kept) == 0 {
		return ""
	}
	if !named {
		return strings.Join(kept, ",")
	}
	return key + "=" + strings.Join(kept, ",")
}

// newCard is the start of a new contact; the form fills in the rest.
func newCard(uid string) string {
	return strings.Join([]string{"BEGIN:VCARD", "VERSION:3.0", "UID:" + uid, "END:VCARD", ""}, lineEnd)
}

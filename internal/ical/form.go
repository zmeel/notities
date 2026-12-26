package ical

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Why an appointment cannot be changed here, or a form is not complete.
var (
	ErrRepeats = errors.New("an appointment that repeats cannot be changed here")
	ErrGuests  = errors.New("an appointment with guests cannot be changed here")
	ErrNoTitle = errors.New("the appointment has no name")
	ErrTime    = errors.New("the start or end is not a date and time")
	ErrOrder   = errors.New("the appointment ends before it starts")
)

// Form is what can be changed about an appointment, as typed: days such as
// "2026-12-28" and times such as "10:00", on the clock here.
type Form struct {
	Title       string
	Place       string
	Description string
	AllDay      bool // then the times are empty
	StartDay    string
	StartTime   string
	EndDay      string // the last day itself, also for whole days
	EndTime     string
}

const (
	formDay  = "2006-01-02"
	formTime = "15:04"
)

// clean makes two forms with the same meaning equal.
func (f Form) clean() Form {
	line := func(text string) string { return strings.Join(strings.Fields(text), " ") }
	f.Title, f.Place = line(f.Title), line(f.Place)
	f.Description = strings.TrimSpace(strings.ReplaceAll(f.Description, "\r\n", "\n"))
	f.EndDay = cmp.Or(f.EndDay, f.StartDay)
	if f.AllDay {
		f.StartTime, f.EndTime = "", ""
	} else {
		f.EndTime = cmp.Or(f.EndTime, f.StartTime)
	}
	return f
}

// times reads the start and end; for whole days the end is the last day.
func (f Form) times(local *time.Location) (start, end time.Time, err error) {
	read := func(day, clock string) time.Time {
		t, wrong := time.ParseInLocation(formDay+" "+formTime, day+" "+clock, local)
		if wrong != nil || t.Year() < 1900 {
			err = ErrTime
		}
		return t
	}
	if f.AllDay {
		start, end = read(f.StartDay, "00:00"), read(f.EndDay, "00:00")
	} else {
		start, end = read(f.StartDay, f.StartTime), read(f.EndDay, f.EndTime)
	}
	if err == nil && end.Before(start) {
		err = ErrOrder
	}
	return start, end, err
}

// Start returns the day a form starts on; false when it is not a date.
func (f Form) Start(local *time.Location) (time.Time, bool) {
	day, err := time.ParseInLocation(formDay, f.StartDay, local)
	return day, err == nil
}

func (e event) repeats() bool {
	return e.rule != nil || e.isChange || len(e.all("RDATE")) > 0
}

func (e event) hasGuests() bool { return len(e.all("ATTENDEE")) > 0 }

// FormOf reads what can be changed about an appointment. The error is
// ErrRepeats or ErrGuests when it cannot be changed here.
func (r *Reader) FormOf(data string) (Form, error) {
	events, err := r.events(data)
	if err == nil {
		err = canChange(events)
	}
	if err != nil {
		return Form{}, err
	}
	o := events[0].occurrence(events[0].start.at(), r.local)
	form := Form{Title: o.Title, Place: strings.ReplaceAll(o.Place, "\n", ", "), Description: o.Description, AllDay: o.AllDay,
		StartDay: o.Start.Format(formDay), StartTime: o.Start.Format(formTime), EndTime: o.End.Format(formTime)}
	form.EndDay = o.End.Format(formDay)
	if o.AllDay {
		form.EndDay = o.End.AddDate(0, 0, -1).Format(formDay)
	}
	return form.clean(), nil
}

func canChange(events []event) error {
	switch {
	case len(events) == 0:
		return errNoCalendar
	case len(events) > 1 || events[0].repeats():
		return ErrRepeats
	case events[0].hasGuests():
		return ErrGuests
	}
	return nil
}

// New writes the text of a new appointment.
func (r *Reader) New(uid string, form Form, now time.Time) (string, error) {
	empty := document{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Notities//NL",
		"BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:" + utc(now), "CREATED:" + utc(now), "END:VEVENT", "END:VCALENDAR"}
	changed, err := r.fill(empty, Form{}, form.clean())
	return changed.String(), err
}

// Edit writes the changes of a form into the text of an appointment. What
// did not change stays exactly as it was, and without any change the text
// that comes back is data.
func (r *Reader) Edit(data string, form Form, now time.Time) (string, error) {
	old, err := r.FormOf(data)
	if err != nil {
		return "", err
	}
	if form = form.clean(); form == old {
		return data, nil
	}
	changed, err := r.fill(unfold(strings.TrimSpace(data)), old, form)
	return changed.renew(data, now).String(), err
}

// fill writes the parts of a form that are different from the old one.
func (r *Reader) fill(d document, old, form Form) (document, error) {
	start, end, err := form.times(r.local)
	if form.Title == "" {
		err = ErrNoTitle
	}
	if err != nil {
		return nil, err
	}
	d = d.setTexts(old, form)
	old.Title, old.Place, old.Description = form.Title, form.Place, form.Description
	if form != old {
		d = r.setTimes(d, start, end, form.AllDay)
	}
	return d, nil
}

// setTexts also removes the lines that say the same in another way, and that
// would be out of date.
func (d document) setTexts(old, form Form) document {
	if form.Title != old.Title {
		d = d.set("SUMMARY:"+escape(form.Title), "SUMMARY")
	}
	if form.Place != old.Place {
		d = d.set("", "GEO", "X-APPLE-STRUCTURED-LOCATION").set(orNothing("LOCATION:", form.Place), "LOCATION")
	}
	if form.Description != old.Description {
		d = d.set("", "X-ALT-DESC").set(orNothing("DESCRIPTION:", form.Description), "DESCRIPTION")
	}
	return d
}

func orNothing(name, text string) string {
	if text == "" {
		return ""
	}
	return name + escape(text)
}

// renew marks an appointment as newer than it is in data.
func (d document) renew(data string, now time.Time) document {
	number := 0
	if events, err := parse(data); err == nil && len(events) > 0 {
		number, _ = strconv.Atoi(events[0].first("SEQUENCE").value) // none is 0
	}
	return d.set("DTSTAMP:"+utc(now), "DTSTAMP").set("LAST-MODIFIED:"+utc(now), "LAST-MODIFIED").
		set("SEQUENCE:"+strconv.Itoa(number+1), "SEQUENCE")
}

// Renew returns the text of an appointment as it was before, marked as newer
// than current, which can be empty.
func Renew(data, current string, now time.Time) string {
	return document(unfold(strings.TrimSpace(data))).renew(cmp.Or(current, data), now).String()
}

func utc(t time.Time) string { return t.UTC().Format(timeLayout) + "Z" }

// setTimes writes when an appointment is. An existing time keeps its zone.
func (r *Reader) setTimes(d document, start, end time.Time, allDay bool) document {
	if allDay {
		return d.set("DTSTART;VALUE=DATE:"+start.Format(dayLayout), "DTSTART").
			set("DTEND;VALUE=DATE:"+end.AddDate(0, 0, 1).Format(dayLayout), "DTEND", "DURATION")
	}
	params, zone := r.zoneOf(d)
	if zone == nil {
		params, zone = r.newZone(start, end)
	}
	if params == zoneHereParam {
		d = d.withZoneHere()
	}
	write := func(t time.Time) string {
		if zone == time.UTC {
			return ":" + utc(t)
		}
		return params + ":" + t.In(zone).Format(timeLayout)
	}
	return d.set("DTSTART"+write(start), "DTSTART").set("DTEND"+write(end), "DTEND", "DURATION")
}

func (d document) withZoneHere() document {
	if slices.Contains(d, zoneHereRules[1]) {
		return d
	}
	at := slices.Index(d, "BEGIN:VEVENT")
	return slices.Insert(slices.Clone(d), max(at, 1), zoneHereRules...)
}

// zoneOf returns how the start is written now: the zone, and its name as a
// parameter. The zone is nil when there is no start with a time yet.
func (r *Reader) zoneOf(d document) (string, *time.Location) {
	events, _ := parse(d.String())
	if len(events) == 0 {
		return "", nil
	}
	start, ok := r.one(events[0], "DTSTART")
	if !ok || start.allDay {
		return "", nil
	}
	name := events[0].first("DTSTART").params["TZID"]
	if name == "" || start.zone == time.UTC {
		return "", start.zone
	}
	if strings.ContainsAny(name, ":;,") {
		name = `"` + name + `"`
	}
	return ";TZID=" + name, start.zone
}

const (
	zoneHere      = "Europe/Amsterdam"
	zoneHereParam = ";TZID=" + zoneHere
)

// zoneHereRules describe the time zone, for programs that do not know it by
// name.
var zoneHereRules = []string{"BEGIN:VTIMEZONE", "TZID:" + zoneHere,
	"BEGIN:DAYLIGHT", "TZOFFSETFROM:+0100", "TZOFFSETTO:+0200", "TZNAME:CEST", "DTSTART:19700329T020000",
	"RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3", "END:DAYLIGHT",
	"BEGIN:STANDARD", "TZOFFSETFROM:+0200", "TZOFFSETTO:+0100", "TZNAME:CET", "DTSTART:19701025T030000",
	"RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10", "END:STANDARD", "END:VTIMEZONE"}

// newZone picks the zone for a new time: that of Amsterdam where the clock
// here is the same, and otherwise UTC, which every program knows.
func (r *Reader) newZone(start, end time.Time) (string, *time.Location) {
	zone := r.zone(zoneHere)
	for _, t := range []time.Time{start, end} {
		if t.In(zone).Format(timeLayout) != t.In(r.local).Format(timeLayout) {
			return "", time.UTC
		}
	}
	return zoneHereParam, zone
}

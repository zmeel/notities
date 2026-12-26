package ical

import (
	"slices"
	"strings"
	"time"
)

// Occurrence is one time that an appointment takes place.
type Occurrence struct {
	UID         string    // of the appointment; all times of a series have the same
	Planned     time.Time // when it would start if this one time had not been moved
	Title       string
	Place       string
	Description string
	Start       time.Time
	End         time.Time // for whole days: midnight after the last day
	AllDay      bool
	Repeats     bool
	Unknown     bool // it repeats in a way that cannot be worked out: this is only the first time
	Guests      bool // other people were invited
}

// event is an appointment, or a changed time of a repeating one.
type event struct {
	component
	start    moment
	length   length
	rule     *rule
	unknown  bool
	replaces moment // the time this one takes the place of
	isChange bool
}

func (r *Reader) events(data string) ([]event, error) {
	components, err := parse(data)
	var events []event
	for _, c := range components {
		start, ok := r.one(c, "DTSTART")
		if !ok {
			continue
		}
		e := event{component: c, start: start, length: r.length(c, start)}
		e.replaces, e.isChange = r.one(c, "RECURRENCE-ID")
		if value := c.first("RRULE").value; value != "" && !e.isChange {
			parsed, err := r.rule(value)
			e.rule, e.unknown = &parsed, err != nil
		}
		events = append(events, e)
	}
	return events, err
}

func (e event) cancelled() bool { return strings.EqualFold(e.text("STATUS"), "CANCELLED") }

func (e event) occurrence(start time.Time, local *time.Location) Occurrence {
	o := Occurrence{
		Title: e.text("SUMMARY"), Place: e.text("LOCATION"), Description: e.text("DESCRIPTION"),
		Start: start.In(local), End: e.length.after(e.start, start).In(local), AllDay: e.start.allDay,
		Repeats: e.repeats(), Unknown: e.unknown, Guests: e.hasGuests(), UID: e.text("UID"), Planned: start.In(local),
	}
	if e.isChange {
		o.Planned = e.replaces.at().In(local)
	}
	return o
}

// touches reports whether something takes place between from and to.
func (o Occurrence) touches(from, to time.Time) bool {
	return o.Start.Before(to) && (o.End.After(from) || !o.Start.Before(from))
}

// Occurrences returns when the appointment in data takes place between from
// and to, in order.
func (r *Reader) Occurrences(data string, from, to time.Time) ([]Occurrence, error) {
	events, err := r.events(data)
	if err != nil {
		return nil, err
	}
	events = slices.DeleteFunc(events, func(e event) bool { return e.cancelled() && !e.isChange })
	var found []Occurrence
	for _, e := range events {
		for _, start := range r.starts(e, events, from, to) {
			if o := e.occurrence(start, r.local); o.touches(from, to) && !e.cancelled() {
				found = append(found, o)
			}
		}
	}
	slices.SortStableFunc(found, func(a, b Occurrence) int { return a.Start.Compare(b.Start) })
	return found, nil
}

// PlannedOn returns the time of a series that was planned on a day, also when
// that one was moved. An appointment that does not repeat is the same one on
// any day. The bool is false when there is none, or no longer.
func (r *Reader) PlannedOn(data, uid string, day time.Time) (Occurrence, bool, error) {
	events, err := r.events(data)
	for _, e := range events {
		if e.text("UID") != uid || e.cancelled() {
			continue
		}
		for _, start := range r.starts(e, events, day, day.AddDate(0, 0, 1)) {
			o := e.occurrence(start, r.local)
			if !o.Repeats || o.Planned.Format(dayLayout) == day.Format(dayLayout) {
				return o, true, err
			}
		}
	}
	return Occurrence{}, false, err
}

// starts lists when an event begins, without the times that were removed or
// changed. A few can be outside from and to.
func (r *Reader) starts(e event, all []event, from, to time.Time) []time.Time {
	first := e.start.at()
	if e.isChange {
		return []time.Time{first}
	}
	starts := []time.Time{first}
	if e.rule != nil && !e.unknown {
		starts = e.rule.starts(e.start, from.Add(first.Sub(e.length.after(e.start, first))), to)
	}
	for _, extra := range r.moments(e.component, "RDATE") {
		starts = append(starts, extra.at())
	}
	slices.SortFunc(starts, time.Time.Compare)
	skip := r.skipped(e, all)
	return slices.DeleteFunc(slices.CompactFunc(starts, time.Time.Equal), func(start time.Time) bool {
		return e.isSkipped(start, skip)
	})
}

// skipped lists the times of an event that were removed, or that have a
// change of their own.
func (r *Reader) skipped(e event, all []event) []moment {
	skip := r.moments(e.component, "EXDATE")
	for _, other := range all {
		if other.isChange && other.text("UID") == e.text("UID") {
			skip = append(skip, other.replaces)
		}
	}
	return skip
}

// isSkipped reports whether this time was removed. A day without a time
// removes whatever starts on that day.
func (e event) isSkipped(start time.Time, skip []moment) bool {
	return slices.ContainsFunc(skip, func(m moment) bool {
		if m.allDay || e.start.allDay {
			return m.clock.Format(dayLayout) == start.In(e.start.zone).Format(dayLayout)
		}
		return m.at().Equal(start)
	})
}

// maxPeriods stops a rule that never matches, such as 30 February.
const maxPeriods = 50_000

// starts lists the times of a rule up to to. Those before from can be
// missing. The first time always counts, also when it does not fit the rule.
func (r rule) starts(first moment, from, to time.Time) []time.Time {
	starts := []time.Time{first.at()}
	skip := r.skip(first.clock, from)
	for n := skip; n < skip+maxPeriods && !inZone(r.period(first.clock, n), first.zone).After(to); n++ {
		for _, day := range r.daysIn(r.period(first.clock, n), first.clock) {
			next := moment{day.Add(first.sinceMidnight()), first.zone, first.allDay}
			if !next.clock.After(first.clock) {
				continue
			}
			if r.isOver(next, len(starts)) {
				return starts
			}
			starts = append(starts, next.at())
		}
	}
	return starts
}

func (m moment) sinceMidnight() time.Duration {
	return m.clock.Sub(date(m.clock.Year(), m.clock.Month(), m.clock.Day()))
}

// isOver reports whether the rule ends before this time.
func (r rule) isOver(next moment, before int) bool {
	switch {
	case r.count > 0:
		return before >= r.count
	case !r.hasUntil:
		return false
	case r.until.allDay || next.allDay:
		return next.clock.Format(dayLayout) > inZone(r.until.clock, r.until.zone).In(next.zone).Format(dayLayout)
	case r.until.zone == time.UTC:
		return next.at().After(r.until.at())
	}
	return next.clock.After(r.until.clock)
}

// endless stands for the end of an appointment that goes on.
func endless() time.Time { return date(9999, 1, 1) }

// Summary is what a list or search needs to know about an appointment.
type Summary struct {
	Title  string
	Place  string
	Search string    // everything there is to search in
	First  time.Time // when it starts for the first time
	Last   time.Time // when it ends for the last time; zero when it has no end yet
}

// Summary reads an appointment. The bool is false when there is none in data.
func (r *Reader) Summary(data string) (Summary, bool, error) {
	events, err := r.events(data)
	if err != nil || len(events) == 0 {
		return Summary{}, false, err
	}
	main := events[max(0, slices.IndexFunc(events, func(e event) bool { return !e.isChange }))]
	s := Summary{Title: main.text("SUMMARY"), Place: main.text("LOCATION"), Search: searchText(events)}
	starts, ends := make([]time.Time, len(events)), make([]time.Time, len(events))
	for i, e := range events {
		starts[i], ends[i] = e.start.at(), e.lastEnd()
	}
	s.First, s.Last = slices.MinFunc(starts, time.Time.Compare), slices.MaxFunc(ends, time.Time.Compare)
	if !s.Last.Before(endless()) {
		s.Last = time.Time{}
	}
	return s, true, nil
}

func searchText(events []event) string {
	var words []string
	for _, e := range events {
		words = append(words, e.text("SUMMARY"), e.text("LOCATION"), e.text("DESCRIPTION"))
	}
	slices.Sort(words)
	return strings.TrimSpace(strings.Join(slices.Compact(words), "\n"))
}

// lastEnd is when the event is over for good, or somewhat later. It is
// endless when that is not known.
func (e event) lastEnd() time.Time {
	start := e.start.at()
	switch {
	case len(e.all("RDATE")) > 0:
		return endless()
	case e.rule == nil || e.unknown:
	case e.rule.hasUntil:
		start = e.rule.until.at().AddDate(0, 0, 2) // whatever the time zones
	default:
		return endless()
	}
	return e.length.after(e.start, start)
}

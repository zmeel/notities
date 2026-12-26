package ical

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Reader reads appointments and shows them on the clock of one place. It
// remembers time zones, because loading one is slow. Not for use by several
// goroutines at once.
type Reader struct {
	local *time.Location
	zones map[string]*time.Location
}

// NewReader makes a reader for the clock of local.
func NewReader(local *time.Location) *Reader {
	return &Reader{local: local, zones: map[string]*time.Location{}}
}

// zone finds a time zone by name. Some programs write more around the name,
// such as "/citadel.org/20210210_1/Europe/Amsterdam". A name that nobody
// knows, such as the one of a zone in Outlook, becomes the local zone.
func (r *Reader) zone(name string) *time.Location {
	if name == "" {
		return r.local
	}
	if zone, ok := r.zones[name]; ok {
		return zone
	}
	r.zones[name] = r.local
	parts := strings.Split(strings.Trim(name, "/"), "/")
	for from := range parts {
		place := strings.Join(parts[from:], "/")
		if zone, err := time.LoadLocation(place); err == nil && place != "" && place != "Local" {
			r.zones[name] = zone
			break
		}
	}
	return r.zones[name]
}

// moment reads a value such as 20261228T100000Z or 20261228.
func (r *Reader) moment(value, zone string) (moment, bool) {
	value = strings.TrimSpace(value)
	if day, err := time.Parse(dayLayout, value); err == nil {
		return moment{day, r.local, true}, true
	}
	plain, utc := strings.CutSuffix(value, "Z")
	clock, err := time.Parse(timeLayout, plain)
	if err != nil {
		return moment{}, false
	}
	if utc {
		return moment{clock, time.UTC, false}, true
	}
	return moment{clock, r.zone(zone), false}, true
}

// moments reads all values of the properties with this name.
func (r *Reader) moments(c component, name string) []moment {
	var moments []moment
	for _, p := range c.all(name) {
		for _, value := range strings.Split(p.value, ",") {
			value, _, _ = strings.Cut(value, "/") // a period: only its start counts
			if m, ok := r.moment(value, p.params["TZID"]); ok {
				moments = append(moments, m)
			}
		}
	}
	return moments
}

func (r *Reader) one(c component, name string) (moment, bool) {
	p := c.first(name)
	return r.moment(p.value, p.params["TZID"])
}

// length is how long an appointment takes: whole days for one without a
// time, because a day does not always have 24 hours.
type length struct {
	days  int
	clock time.Duration
}

func (l length) after(m moment, start time.Time) time.Time {
	if m.allDay {
		return start.AddDate(0, 0, l.days)
	}
	return start.AddDate(0, 0, l.days).Add(l.clock)
}

func (r *Reader) length(c component, start moment) length {
	if end, ok := r.one(c, "DTEND"); ok {
		if start.allDay {
			return length{days: max(1, int(end.clock.Sub(start.clock).Hours()/24))}
		}
		return length{clock: max(0, end.at().Sub(start.at()))}
	}
	if l, ok := parseDuration(c.first("DURATION").value); ok {
		return l
	}
	if start.allDay {
		return length{days: 1}
	}
	return length{}
}

var durationShape = regexp.MustCompile(`^\+?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration reads a duration such as P1D or PT1H30M.
func parseDuration(value string) (length, bool) {
	m := durationShape.FindStringSubmatch(strings.TrimSpace(value))
	if m == nil {
		return length{}, false
	}
	n := func(i int) int {
		number, _ := strconv.Atoi(m[i]) // empty is 0
		return number
	}
	clock := time.Duration(n(3))*time.Hour + time.Duration(n(4))*time.Minute + time.Duration(n(5))*time.Second
	return length{days: 7*n(1) + n(2), clock: clock}, true
}

package web

import (
	"cmp"
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

// monthView is what the page of a month shows above the user's own text.
type monthView struct {
	Title     string
	Write     string // the address of the editor, for a month without a note
	Previous  monthLink
	Next      monthLink
	Weeks     [][]monthDay
	Earlier   []monthRow // before today, only in the current month
	Rows      []monthRow
	Calendars []calendarName // empty when there is only one
	New       string         // the address of the form for a new appointment; empty: no server

	path trail
}

func (v *monthView) crumbs() trail { return v.path }

type monthLink struct{ Label, URL string }

// calendarName is a calendar with its colour: a class of the style sheet.
type calendarName struct{ Name, Color string }

// monthDay is one square of the overview.
type monthDay struct {
	Day     int
	Outside bool // of another month
	Today   bool
	ID      string // of its first line in the list; empty when there is none
	Items   []dayItem
	More    int    // how many do not fit
	Name    string // such as "28 december"
	New     string // the address of the form for a new appointment
}

type dayItem struct{ Time, Title, Color string }

// monthRow is one line of the list.
type monthRow struct {
	ID          string // on the first line of a day
	New         string // the address of the form for one more on this day, on its first line
	Day         string // such as "ma 28" or "ma 28 – wo 30"
	When        string // such as "10:00–10:30"
	Title       string
	Place       string
	Description string
	Color       string
	Calendar    string // empty when there is only one
	Edit        string // the address of the form to change it; empty when that is not possible here
	Repeats     bool
	Unknown     bool // it repeats, but Notities cannot tell when
	Today       bool
}

const maxDayItems = 3 // appointments in one square

// monthViewOf returns the view for the note of a month.
func (s *Server) monthViewOf(ctx context.Context, noteID int64) (*monthView, error) {
	name, err := s.store.MonthOf(ctx, noteID)
	if err != nil {
		return nil, err
	}
	month, err := calendar.ParseMonth(name)
	if err != nil {
		return nil, err
	}
	return s.monthView(ctx, month)
}

func (s *Server) monthView(ctx context.Context, month calendar.Month) (*monthView, error) {
	start, end := month.Start(), month.Add(1).Start()
	entries, err := calendar.Between(ctx, s.store, start, end)
	if err != nil {
		return nil, err
	}
	calendars, err := s.store.Calendars(ctx)
	names := calendarNames(calendars)
	before, after, today := month.Add(-1), month.Add(1), startOfDay(time.Now())
	view := &monthView{Title: month.Title(), Write: monthURL(month) + "/write",
		Previous: monthLink{before.Name(), monthURL(before)}, Next: monthLink{after.Name(), monthURL(after)}}
	view.Weeks = monthWeeks(month, entries, names, today)
	view.addNew(month, today, s.cfg.Calendar != nil)
	view.addRows(entries, month, names, today)
	view.Calendars = legendOf(calendars, names)
	return view, err
}

// legendOf lists which colour is of which calendar; empty when there is only
// one.
func legendOf(calendars []store.Calendar, names map[int64]calendarName) []calendarName {
	if len(calendars) < 2 {
		return nil
	}
	legend := make([]calendarName, len(calendars))
	for i, c := range calendars {
		legend[i] = names[c.ID]
	}
	return legend
}

// addNew adds the links to make an appointment: on every day, and one
// above the list for today or the first of the month.
func (v *monthView) addNew(month calendar.Month, today time.Time, canWrite bool) {
	if !canWrite {
		return
	}
	v.New = newEventURL(month.Start())
	if calendar.MonthOf(today) == month {
		v.New = newEventURL(today)
	}
	for _, week := range v.Weeks {
		for i, day := range week {
			if !day.Outside {
				week[i].New = newEventURL(month.Start().AddDate(0, 0, day.Day-1))
				week[i].Name = fmt.Sprintf("%d %s", day.Day, month.Name())
			}
		}
	}
}

func newEventURL(day time.Time) string { return "/events/new?day=" + day.Format("2006-01-02") }

func startOfDay(t time.Time) time.Time {
	t = t.Local()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
}

// addRows fills the list. In the current month, what is over by today goes
// in a list of its own.
func (v *monthView) addRows(entries []calendar.Entry, month calendar.Month, names map[int64]calendarName, today time.Time) {
	current := calendar.MonthOf(today) == month
	shown := map[int]bool{}
	for _, e := range entries {
		first := shownFrom(e, month)
		row := newMonthRow(e, first, names)
		row.Today = first.Equal(today)
		if !shown[first.Day()] {
			row.startDay(first, v.New != "")
		}
		shown[first.Day()] = true
		if current && lastDayOf(e).Before(today) {
			v.Earlier = append(v.Earlier, row)
		} else {
			v.Rows = append(v.Rows, row)
		}
	}
}

// startDay marks the first line of a day: links lead to it, and it has the
// one to make another appointment.
func (row *monthRow) startDay(day time.Time, canWrite bool) {
	row.ID = dayID(day)
	if canWrite {
		row.New = newEventURL(day)
	}
}

func dayID(day time.Time) string { return fmt.Sprintf("dag-%d", day.Day()) }

// shownFrom is the day an entry is listed at: its first day in the month.
func shownFrom(e calendar.Entry, month calendar.Month) time.Time {
	if start := month.Start(); e.Start.Before(start) {
		return start
	}
	return startOfDay(e.Start)
}

// lastDayOf is the last day an entry takes up.
func lastDayOf(e calendar.Entry) time.Time {
	if e.Short() || !e.End.After(e.Start) {
		return startOfDay(e.Start)
	}
	return startOfDay(e.End.Add(-time.Second))
}

func newMonthRow(e calendar.Entry, first time.Time, names map[int64]calendarName) monthRow {
	row := monthRow{Day: dayName(first), When: "hele dag", Title: cmp.Or(e.Title, "Afspraak zonder naam"), Place: strings.ReplaceAll(e.Place, "\n", ", "),
		Description: e.Description, Color: names[e.Calendar.ID].Color, Calendar: names[e.Calendar.ID].Name,
		Repeats: e.Repeats, Unknown: e.Unknown}
	if len(names) == 1 {
		row.Calendar = ""
	}
	if !e.Repeats && !e.Guests {
		row.Edit = eventURL(e.EventID)
	}
	if last := lastDayOf(e); last.After(first) {
		row.Day += " – " + lastDayName(last, first)
	}
	if !e.AllDay {
		row.When = clockTimes(e)
	}
	return row
}

// lastDayName leaves out the month when it is that of the first day.
func lastDayName(last, first time.Time) string {
	if last.Month() == first.Month() {
		return dayName(last)
	}
	return dayName(last) + " " + shortMonths[last.Month()-1]
}

func clockTimes(e calendar.Entry) string {
	const clock = "15:04"
	if !e.End.After(e.Start) {
		return e.Start.Format(clock)
	}
	return e.Start.Format(clock) + "–" + e.End.Format(clock)
}

// shortDays starts with Sunday, like time.Weekday.
var shortDays = []string{"zo", "ma", "di", "wo", "do", "vr", "za"}

func dayName(day time.Time) string {
	return fmt.Sprintf("%s %d", shortDays[day.Weekday()], day.Day())
}

// monthWeeks lays the days of a month out in weeks from Monday to Sunday.
func monthWeeks(month calendar.Month, entries []calendar.Entry, names map[int64]calendarName, today time.Time) [][]monthDay {
	start := month.Start()
	day := start.AddDate(0, 0, -(int(start.Weekday())+6)%7)
	var weeks [][]monthDay
	for day.Before(month.Add(1).Start()) {
		week := make([]monthDay, 7)
		for i := range week {
			week[i] = monthDay{Day: day.Day(), Outside: day.Month() != month.Month, Today: day.Equal(today)}
			if !week[i].Outside {
				week[i].add(day, entries, month, names)
			}
			day = day.AddDate(0, 0, 1)
		}
		weeks = append(weeks, week)
	}
	return weeks
}

// add puts the entries of this day in its square.
func (d *monthDay) add(day time.Time, entries []calendar.Entry, month calendar.Month, names map[int64]calendarName) {
	for _, e := range entries {
		first := shownFrom(e, month)
		if day.Before(first) || day.After(lastDayOf(e)) {
			continue
		}
		if d.ID == "" {
			d.ID = dayID(first)
		}
		if len(d.Items) == maxDayItems {
			d.More++
			continue
		}
		item := dayItem{Title: newMonthRow(e, first, names).Title, Color: names[e.Calendar.ID].Color}
		if !e.AllDay && day.Equal(startOfDay(e.Start)) {
			item.Time = e.Start.Format("15:04")
		}
		d.Items = append(d.Items, item)
	}
}

// markdown is the list as text, for an export.
func (v *monthView) markdown() string {
	var b strings.Builder
	for _, rows := range [][]monthRow{v.Earlier, v.Rows} {
		for _, row := range rows {
			fmt.Fprintf(&b, "- %s, %s: %s", row.Day, row.When, strings.ReplaceAll(row.Title, "\n", " "))
			if row.Place != "" {
				b.WriteString(" · " + row.Place)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// calendarNames gives every calendar a colour that looks most like the one it
// has on the server, and that no other calendar has, as long as there are
// enough.
func calendarNames(calendars []store.Calendar) map[int64]calendarName {
	names := make(map[int64]calendarName, len(calendars))
	used := map[int]bool{}
	for _, c := range calendars {
		if len(used) == len(calendarHues) {
			clear(used)
		}
		color := nearestColor(c.Color, used)
		used[color] = true
		names[c.ID] = calendarName{c.Name, fmt.Sprintf("calendar-%d", color)}
		if c.Name == "" {
			names[c.ID] = calendarName{"Kalender", fmt.Sprintf("calendar-%d", color)}
		}
	}
	return names
}

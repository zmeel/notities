package web

import (
	"context"
	"fmt"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

const tomorrowOnHome = 3 // appointments under "Morgen"

// todayPanel is the panel of the home page with the appointments of today
// and the first ones of tomorrow.
type todayPanel struct {
	Date     string // such as "za 26 december"
	Today    []todayRow
	Tomorrow []todayRow
	More     int    // how many of tomorrow are left out
	New      string // the address of the form for a new appointment
}

// todayRow is one appointment. Its When is about this day alone.
type todayRow struct {
	monthRow
	URL  string // the form to change it, or else its day in the month
	Over bool
}

// todayOnHome returns the panel, or nil when there is no calendar.
func (s *Server) todayOnHome(ctx context.Context, now time.Time) (*todayPanel, error) {
	if s.cfg.Calendar == nil {
		return nil, nil
	}
	return newTodayPanel(ctx, s.store, now)
}

func newTodayPanel(ctx context.Context, st *store.Store, now time.Time) (*todayPanel, error) {
	today := startOfDay(now)
	entries, err := calendar.Between(ctx, st, today, today.AddDate(0, 0, 2))
	if err != nil {
		return nil, err
	}
	calendars, err := st.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	names := calendarNames(calendars)
	p := &todayPanel{Date: fmt.Sprintf("%s %s", dayName(today), longMonths[today.Month()-1]), New: newEventURL(today)}
	p.Today = todayRows(entries, today, now, names)
	p.Tomorrow = todayRows(entries, today.AddDate(0, 0, 1), now, names)
	p.More = max(0, len(p.Tomorrow)-tomorrowOnHome)
	p.Tomorrow = p.Tomorrow[:len(p.Tomorrow)-p.More]
	return p, nil
}

// todayRows returns the entries that take up some of this day.
func todayRows(entries []calendar.Entry, day, now time.Time, names map[int64]calendarName) []todayRow {
	var rows []todayRow
	for _, e := range entries {
		if day.Before(startOfDay(e.Start)) || day.After(lastDayOf(e)) {
			continue
		}
		month := calendar.MonthOf(day)
		first := shownFrom(e, month)
		row := todayRow{monthRow: newMonthRow(e, first, names), Over: isOver(e, now)}
		row.When = timesOn(e, day)
		row.URL = row.Edit
		if row.URL == "" {
			row.URL = monthURL(month) + "#" + dayID(first)
		}
		rows = append(rows, row)
	}
	return rows
}

func isOver(e calendar.Entry, now time.Time) bool {
	if e.End.After(e.Start) {
		return !e.End.After(now)
	}
	return !e.AllDay && e.Start.Before(now)
}

// timesOn says when an entry is on a day: one of several days only has a
// time on its first and last day.
func timesOn(e calendar.Entry, day time.Time) string {
	const clock = "15:04"
	first, last := startOfDay(e.Start), lastDayOf(e)
	switch {
	case e.AllDay:
		return "hele dag"
	case first.Equal(last):
		return clockTimes(e)
	case day.Equal(first):
		return "vanaf " + e.Start.Format(clock)
	case day.Equal(last) && e.End.Before(last.AddDate(0, 0, 1)):
		return "tot " + e.End.Format(clock)
	}
	return "hele dag"
}

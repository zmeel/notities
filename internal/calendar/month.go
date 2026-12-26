package calendar

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

// Month is a month of a year.
type Month struct {
	Year  int
	Month time.Month
}

var errMonth = errors.New("not a month such as 2026-12")

const monthLayout = "2006-01"

// MonthOf returns the month a time is in, on the clock here.
func MonthOf(t time.Time) Month {
	t = t.Local()
	return Month{t.Year(), t.Month()}
}

// ParseMonth reads a month such as "2026-12".
func ParseMonth(value string) (Month, error) {
	t, err := time.Parse(monthLayout, value)
	if err != nil || t.Year() < 1900 {
		return Month{}, errMonth
	}
	return Month{t.Year(), t.Month()}, nil
}

func (m Month) String() string { return m.Start().Format(monthLayout) }

// Title is the month in words, such as "December 2026".
func (m Month) Title() string {
	return strings.ToUpper(m.Name()[:1]) + m.Name()[1:] + fmt.Sprintf(" %d", m.Year)
}

// Name is the name of the month, such as "december".
func (m Month) Name() string { return monthNames[m.Month-1] }

var monthNames = [...]string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// Start is the first moment of the month.
func (m Month) Start() time.Time { return time.Date(m.Year, m.Month, 1, 0, 0, 0, 0, time.Local) }

// Add returns the month a number of months later.
func (m Month) Add(months int) Month { return MonthOf(m.Start().AddDate(0, months, 0)) }

// Entry is one time that an appointment takes place, and in which calendar.
type Entry struct {
	ical.Occurrence
	Calendar store.Calendar
	EventID  int64
}

// night is how long an appointment with a time can take and still belong to
// the day it starts on, such as a party that ends at two.
const night = 24 * time.Hour

// Short reports whether the entry belongs to the day it starts on.
func (e Entry) Short() bool { return !e.AllDay && e.End.Sub(e.Start) < night }

// Between lists what there is to do between two times, in order; on a day,
// what takes the whole day comes first.
func Between(ctx context.Context, st *store.Store, from, to time.Time) ([]Entry, error) {
	events, err := st.EventsBetween(ctx, from, to)
	if err != nil {
		return nil, err
	}
	reader := ical.NewReader(time.Local)
	var entries []Entry
	for _, event := range events {
		for _, entry := range times(reader, event, from, to) {
			if !entry.Short() || !entry.Start.Before(from) {
				entries = append(entries, entry)
			}
		}
	}
	slices.SortStableFunc(entries, compare)
	return entries, nil
}

func times(reader *ical.Reader, event store.CalendarEvent, from, to time.Time) []Entry {
	occurrences, err := reader.Occurrences(event.ICS, from, to)
	if err != nil {
		slog.Warn("skip an appointment that cannot be read", "error", err)
	}
	entries := make([]Entry, len(occurrences))
	for i, o := range occurrences {
		entries[i] = Entry{o, event.Calendar, event.ID}
	}
	return entries
}

func compare(a, b Entry) int {
	if order := a.Start.Compare(b.Start); order != 0 {
		return order
	}
	if a.AllDay != b.AllDay {
		if a.AllDay {
			return -1
		}
		return 1
	}
	return strings.Compare(a.Title, b.Title)
}

// Search limits: how many appointments to look at, and how far ahead one
// that repeats is followed.
const (
	searchLimit = 100
	searchYears = 2
)

// Search finds appointments with every word of the query. Of one that
// repeats it returns the next time, or else the last one. What is still to
// come is first.
func Search(ctx context.Context, st *store.Store, query string, now time.Time) ([]Entry, error) {
	events, err := st.SearchEvents(ctx, query, searchLimit)
	reader := ical.NewReader(time.Local)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	var coming, past []Entry
	for _, event := range events {
		if next := times(reader, event, today, today.AddDate(searchYears, 0, 0)); len(next) > 0 {
			coming = append(coming, next[0])
		} else if before := times(reader, event, event.First, today); len(before) > 0 {
			past = append(past, before[len(before)-1])
		} else if later := times(reader, event, event.First, event.First.Add(time.Second)); len(later) > 0 {
			coming = append(coming, later[0])
		}
	}
	slices.SortStableFunc(coming, compare)
	slices.SortStableFunc(past, func(a, b Entry) int { return compare(b, a) })
	return append(coming, past...), err
}

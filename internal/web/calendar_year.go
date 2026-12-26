package web

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

// calendarYear feeds the "calendar-year" template: the months of a year, in
// the topic of the calendar.
type calendarYear struct {
	Year      int
	Months    []yearMonth
	Calendars []calendarName // empty when there is only one
	Last      time.Time      // when the last sync was
	Problem   string
}

func (y *calendarYear) PreviousYear() int { return y.Year - 1 }
func (y *calendarYear) NextYear() int     { return y.Year + 1 }

// Past counts the months that are over in the current year; a phone folds
// them.
func (y *calendarYear) Past() int {
	count := 0
	for _, m := range y.Months {
		if m.Past {
			count++
		}
	}
	return count
}

type yearMonth struct {
	Name    string
	URL     string
	Count   int
	Written bool // the user wrote something
	Current bool
	Past    bool // over, in the current year
	Days    []yearDay
}

// yearDay is a day in the overview of a year. The first days of a month
// without a number fill the week up from Monday.
type yearDay struct {
	Day   int
	Today bool
	Dots  []string // the colours of the calendars with an appointment
}

const maxYearDots = 3 // below one day

// yearEntries is what the months of a year are made from.
type yearEntries struct {
	entries   []calendar.Entry
	written   map[string]bool
	calendars []store.Calendar
	names     map[int64]calendarName
	today     time.Time
}

// calendarYear returns the months of a year, or nil when this is not the
// topic of the calendar.
func (s *Server) calendarYear(ctx context.Context, topicID int64, year string) (*calendarYear, error) {
	if !s.isCalendarTopic(topicID) {
		return nil, nil
	}
	status := s.cfg.Calendar.Status()
	view := &calendarYear{Year: time.Now().Year(), Last: status.Last, Problem: syncProblem(status.Err, "NOTITIES_CALENDAR")}
	if number, err := strconv.Atoi(year); err == nil && number >= 1900 && number < 9999 {
		view.Year = number
	}
	january := calendar.Month{Year: view.Year, Month: time.January}
	data, err := s.yearEntries(ctx, january)
	if err != nil {
		return nil, err
	}
	view.Calendars = legendOf(data.calendars, data.names)
	for i := range 12 {
		view.Months = append(view.Months, data.month(january.Add(i)))
	}
	return view, nil
}

func (s *Server) yearEntries(ctx context.Context, january calendar.Month) (*yearEntries, error) {
	entries, err := calendar.Between(ctx, s.store, january.Start(), january.Add(12).Start())
	if err != nil {
		return nil, err
	}
	written, err := s.writtenMonths(ctx)
	if err != nil {
		return nil, err
	}
	calendars, err := s.store.Calendars(ctx)
	return &yearEntries{entries, written, calendars, calendarNames(calendars), startOfDay(time.Now())}, err
}

func (s *Server) isCalendarTopic(id int64) bool {
	return s.cfg.Calendar != nil && s.cfg.Calendar.Status().TopicID == id
}

func (y *yearEntries) month(month calendar.Month) yearMonth {
	current := calendar.MonthOf(y.today)
	m := yearMonth{Name: month.Name(), URL: monthURL(month), Written: y.written[month.String()],
		Current: month == current, Past: month.Year == current.Year && month.Month < current.Month, Days: y.days(month)}
	for _, e := range y.entries {
		if e.Start.Before(month.Add(1).Start()) && !lastDayOf(e).Before(month.Start()) {
			m.Count++
		}
	}
	return m
}

func (y *yearEntries) days(month calendar.Month) []yearDay {
	start, end := month.Start(), month.Add(1).Start()
	busy := y.busyDays(month)
	days := make([]yearDay, (int(start.Weekday())+6)%7)
	for day := start; day.Before(end); day = day.AddDate(0, 0, 1) {
		days = append(days, yearDay{Day: day.Day(), Today: day.Equal(y.today), Dots: y.dots(busy[day.Day()])})
	}
	return days
}

// busyDays tells which calendars have an appointment on which day.
func (y *yearEntries) busyDays(month calendar.Month) map[int]map[int64]bool {
	busy, end := map[int]map[int64]bool{}, month.Add(1).Start()
	for _, e := range y.entries {
		last := lastDayOf(e)
		for day := shownFrom(e, month); day.Before(end) && !day.After(last); day = day.AddDate(0, 0, 1) {
			if busy[day.Day()] == nil {
				busy[day.Day()] = map[int64]bool{}
			}
			busy[day.Day()][e.Calendar.ID] = true
		}
	}
	return busy
}

// dots returns the colours in the order of the legend.
func (y *yearEntries) dots(busy map[int64]bool) []string {
	var colors []string
	for _, c := range y.calendars {
		if busy[c.ID] && len(colors) < maxYearDots {
			colors = append(colors, y.names[c.ID].Color)
		}
	}
	return colors
}

// writtenMonths returns the months with a text of the user.
func (s *Server) writtenMonths(ctx context.Context) (map[string]bool, error) {
	ids, err := s.store.MonthNotes(ctx)
	if err != nil {
		return nil, err
	}
	written := map[string]bool{}
	for month, id := range ids {
		note, err := s.store.Note(ctx, id)
		if err != nil {
			return nil, err
		}
		written[month] = strings.TrimSpace(note.Content) != ""
	}
	return written, nil
}

// eventMatch is an appointment in the search results.
type eventMatch struct {
	monthRow
	Date string // such as "ma 28 december 2026"
	URL  string
}

// matchingEvents returns the appointments that match a search. They are in
// no topic, so a search in one topic does not show them.
func (s *Server) matchingEvents(ctx context.Context, query string, topicID int64) ([]eventMatch, error) {
	if s.cfg.Calendar == nil || topicID != 0 {
		return nil, nil
	}
	entries, err := calendar.Search(ctx, s.store, query, time.Now())
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	calendars, err := s.store.Calendars(ctx)
	names := calendarNames(calendars)
	var matches []eventMatch
	for _, e := range entries[:min(maxEventMatches, len(entries))] {
		month, first := calendar.MonthOf(e.Start), startOfDay(e.Start)
		matches = append(matches, eventMatch{monthRow: newMonthRow(e, first, names), URL: monthURL(month) + "#" + dayID(first),
			Date: fmt.Sprintf("%s %s %d", dayName(first), month.Name(), month.Year)})
	}
	return matches, err
}

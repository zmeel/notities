package web

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
)

// calendarYear feeds the "calendar-year" template: the months of a year, in
// the topic of the calendar.
type calendarYear struct {
	Year    int
	Months  []yearMonth
	Last    time.Time // when the last sync was
	Problem string
}

func (y *calendarYear) PreviousYear() int { return y.Year - 1 }
func (y *calendarYear) NextYear() int     { return y.Year + 1 }

type yearMonth struct {
	Name    string
	URL     string
	Count   int
	Written bool // the user wrote something
	Current bool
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
	entries, err := calendar.Between(ctx, s.store, january.Start(), january.Add(12).Start())
	if err != nil {
		return nil, err
	}
	written, err := s.writtenMonths(ctx)
	for i := range 12 {
		view.Months = append(view.Months, newYearMonth(january.Add(i), entries, written))
	}
	return view, err
}

func (s *Server) isCalendarTopic(id int64) bool {
	return s.cfg.Calendar != nil && s.cfg.Calendar.Status().TopicID == id
}

func newYearMonth(month calendar.Month, entries []calendar.Entry, written map[string]bool) yearMonth {
	m := yearMonth{Name: month.Name(), URL: monthURL(month), Written: written[month.String()],
		Current: month == calendar.MonthOf(time.Now())}
	for _, e := range entries {
		if e.Start.Before(month.Add(1).Start()) && !lastDayOf(e).Before(month.Start()) {
			m.Count++
		}
	}
	return m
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

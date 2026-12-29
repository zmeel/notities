package web

import (
	"context"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/store"
)

// calendarPage feeds the "calendar-page" template, in the topic of the
// calendar: this month, or a whole year when the address asks for one.
type calendarPage struct {
	Last    time.Time // when the last sync was
	Problem string
	Month   *monthView
	Year    *calendarYear
}

// otherMonths are the months around the one that is shown, drawn small.
type otherMonths struct {
	Months  []yearMonth
	Year    int
	YearURL string
	Written bool // the user wrote something in the month that is shown
}

const monthsAhead = 11 // small months after the one that is shown; one comes before it

// calendarPage returns nil when this is not the topic of the calendar.
func (s *Server) calendarPage(ctx context.Context, topicID int64, year string) (*calendarPage, error) {
	if !s.isCalendarTopic(topicID) {
		return nil, nil
	}
	status := s.cfg.Calendar.Status()
	page := &calendarPage{Last: status.Last, Problem: syncProblem(status.Err, "NOTITIES_CALENDAR")}
	var err error
	if year != "" {
		page.Year, err = s.calendarYear(ctx, year)
	} else {
		page.Month, err = s.monthPage(ctx, calendar.MonthOf(time.Now()))
	}
	return page, err
}

func (s *Server) isCalendarTopic(id int64) bool {
	return s.cfg.Calendar != nil && s.cfg.Calendar.Status().TopicID == id
}

// monthOfNote returns the page of the month that a note is about.
func (s *Server) monthOfNote(ctx context.Context, note store.Note) (*monthView, error) {
	name, err := s.store.MonthOf(ctx, note.ID)
	if err != nil {
		return nil, err
	}
	month, err := calendar.ParseMonth(name)
	if err != nil {
		return nil, err
	}
	return s.monthPage(ctx, month)
}

// monthPage is a month with the small ones around it. Those lead nowhere
// without a calendar, so then they are left out.
func (s *Server) monthPage(ctx context.Context, month calendar.Month) (*monthView, error) {
	view, err := s.monthView(ctx, month)
	if err != nil || s.cfg.Calendar == nil {
		return view, err
	}
	before := month.Add(-1)
	data, err := s.yearEntries(ctx, before, monthsAhead+2)
	if err != nil {
		return nil, err
	}
	view.Others = &otherMonths{Months: data.around(month), Year: month.Year, Written: data.written[month.String()],
		YearURL: yearURL(s.cfg.Calendar.Status().TopicID, month.Year)}
	return view, nil
}

// around returns the small months. One in another year than the month before
// it says which year that is.
func (y *yearEntries) around(shown calendar.Month) []yearMonth {
	var months []yearMonth
	year := shown.Year
	for i := -1; i <= monthsAhead; i++ {
		month := shown.Add(i)
		if i != 0 {
			m := y.month(month)
			m.NewYear = month.Year != year
			months = append(months, m)
		}
		year = month.Year
	}
	return months
}

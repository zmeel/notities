package web

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

func localTime(month time.Month, day, hour int) time.Time {
	return time.Date(2031, month, day, hour, 0, 0, 0, time.Local)
}

func newYearEntries(today time.Time, entries ...calendar.Entry) *yearEntries {
	calendars := []store.Calendar{{ID: 1, Name: "Werk", Color: "#2f5bd3"}, {ID: 2, Name: "Thuis", Color: "#2b8a3e"},
		{ID: 3, Name: "School", Color: "#cf3438"}, {ID: 4, Name: "Club", Color: "#c2560c"}}
	return &yearEntries{entries: entries, calendars: calendars, names: calendarNames(calendars), today: today}
}

func entryIn(id int64, start, end time.Time, allDay bool) calendar.Entry {
	return calendar.Entry{Occurrence: ical.Occurrence{Start: start, End: end, AllDay: allDay}, Calendar: store.Calendar{ID: id}}
}

// dotsOn returns the dots below a day of a month.
func dotsOn(t *testing.T, y *yearEntries, month time.Month, day int) []string {
	t.Helper()
	days := y.month(calendar.Month{Year: 2031, Month: month}).Days
	i := slices.IndexFunc(days, func(d yearDay) bool { return d.Day == day })
	if i < 0 {
		t.Fatalf("%v has no day %d", month, day)
	}
	return days[i].Dots
}

type dotsTest struct {
	month time.Month
	day   int
	want  []string
}

func checkDots(t *testing.T, y *yearEntries, tests []dotsTest) {
	t.Helper()
	for _, test := range tests {
		if got := dotsOn(t, y, test.month, test.day); !slices.Equal(got, test.want) {
			t.Errorf("%v %d: %v, want %v", test.month, test.day, got, test.want)
		}
	}
}

func TestYearDotsPerCalendar(t *testing.T) {
	y := newYearEntries(localTime(time.March, 12, 0),
		entryIn(2, localTime(time.March, 4, 9), localTime(time.March, 4, 10), false),
		entryIn(1, localTime(time.March, 4, 11), localTime(time.March, 4, 12), false),
		entryIn(1, localTime(time.March, 4, 13), localTime(time.March, 4, 14), false))
	checkDots(t, y, []dotsTest{
		{time.March, 4, []string{"calendar-0", "calendar-2"}}, // each once, in the order of the legend
		{time.March, 5, nil},
	})
}

func TestYearDotsOnEveryDayOfAnEntry(t *testing.T) {
	y := newYearEntries(localTime(time.March, 12, 0),
		entryIn(3, localTime(time.March, 30, 0), localTime(time.April, 2, 0), true),
		entryIn(4, localTime(time.May, 31, 22), localTime(time.June, 1, 2), false))
	checkDots(t, y, []dotsTest{
		{time.March, 31, []string{"calendar-1"}},
		{time.April, 1, []string{"calendar-1"}},
		{time.April, 2, nil},
		{time.May, 31, []string{"calendar-3"}},
		{time.June, 1, nil}, // it only ends there, at night
	})
}

func TestYearShowsAtMostThreeDots(t *testing.T) {
	day := localTime(time.July, 7, 9)
	y := newYearEntries(day)
	for id := range int64(4) {
		y.entries = append(y.entries, entryIn(id+1, day, day.Add(time.Hour), false))
	}
	if got := dotsOn(t, y, time.July, 7); len(got) != maxYearDots {
		t.Errorf("dots: %v", got)
	}
}

func TestYearMonths(t *testing.T) {
	y := newYearEntries(localTime(time.March, 12, 0))
	march := y.month(calendar.Month{Year: 2031, Month: time.March})
	if len(march.Days) != 5+31 || march.Days[4].Day != 0 || march.Days[5].Day != 1 { // the first is a Saturday
		t.Errorf("days of March: %+v", march.Days)
	}
	if !march.Current || march.Past || !march.Days[5+11].Today {
		t.Errorf("March: %+v", march)
	}
	for month, past := range map[calendar.Month]bool{{Year: 2031, Month: time.February}: true,
		{Year: 2031, Month: time.April}: false, {Year: 2030, Month: time.January}: false} {
		if got := y.month(month).Past; got != past {
			t.Errorf("%v: past %v", month, got)
		}
	}
}

func TestYearPage(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/topics/1?year=2031")
	expectPage(t, status, body, http.StatusOK, `class="year-day is-busy"`, `<span class="year-number">31</span>`, `class="year-dots"`)
}

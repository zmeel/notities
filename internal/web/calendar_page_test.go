package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/calendar"
)

func TestSmallMonthsAroundAMonth(t *testing.T) {
	y := newYearEntries(localTime(time.March, 12, 0))
	for shown, want := range map[calendar.Month]string{
		{Year: 2030, Month: time.December}: "november, januari 2031, februari",
		{Year: 2031, Month: time.January}:  "december 2030, februari, maart",
		{Year: 2031, Month: time.June}:     "mei, juli, augustus",
	} {
		months := y.around(shown)
		var names []string
		for _, m := range months[:3] {
			if m.NewYear {
				m.Name += time.Date(m.Year, 1, 1, 0, 0, 0, 0, time.Local).Format(" 2006")
			}
			names = append(names, m.Name)
		}
		if got := strings.Join(names, ", "); got != want || len(months) != 12 {
			t.Errorf("around %v: %s and so on, %d months; want %s", shown, got, len(months), want)
		}
	}
}

func TestCalendarStartsWithThisMonth(t *testing.T) {
	app := withCalendar(t)
	this := calendar.MonthOf(time.Now())
	status, body := app.get("/topics/1")
	expectPage(t, status, body, http.StatusOK, "<h2>"+this.Title()+"</h2>", `class="month-grid"`, "Andere maanden",
		`href="/topics/1?year=`+this.Start().Format("2006")+`"`, `href="`+monthURL(this.Add(monthsAhead))+`"`, "Nog geen eigen tekst", "Nu bijwerken")
	if strings.Contains(body, `class="year-months"`) {
		t.Error("the whole year belongs behind its link")
	}
}

func TestEveryMonthHasTheOthersAroundIt(t *testing.T) {
	app := withCalendar(t)
	for _, address := range []string{"/calendar", "/calendar/2031-03"} { // one with a note, one without
		status, body := app.get(address)
		expectPage(t, status, body, http.StatusOK, `class="month-grid"`, "Andere maanden", `class="small-months"`)
	}
	status, body := app.get("/calendar/2031-02")
	expectPage(t, status, body, http.StatusOK, `href="/calendar/2031-03"`, `class="year-day is-busy"`, "Heel jaar 2031")
}

func TestYearLeadsBackToThisMonth(t *testing.T) {
	app := withCalendar(t)
	status, body := app.get("/topics/1?year=2031")
	expectPage(t, status, body, http.StatusOK, `<a href="/topics/1">Naar deze maand</a>`, `class="year-months"`)
	if strings.Contains(body, "small-months") {
		t.Error("a year needs no small months")
	}
}

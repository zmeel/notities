package ical

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

var changedAt = time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)

func dentist() Form {
	return Form{Title: "Tandarts", Place: "Dorpsstraat 1, Voorbeeld", Description: "Pas mee;\nen op tijd",
		StartDay: "2026-12-28", StartTime: "10:00", EndDay: "2026-12-28", EndTime: "10:30"}
}

func TestNewAppointment(t *testing.T) {
	for name, change := range map[string]func(*Form){
		"time":           func(*Form) {},
		"summer":         func(f *Form) { f.StartDay, f.EndDay = "2027-07-01", "2027-07-02" },
		"whole days":     func(f *Form) { f.AllDay, f.EndDay, f.StartTime, f.EndTime = true, "2027-01-02", "", "" },
		"long and wild":  func(f *Form) { f.Title = strings.Repeat("ééń 😀 \\n, ;", 30) },
		"only the needs": func(f *Form) { f.Place, f.Description = "", "" },
	} {
		form := dentist()
		change(&form)
		t.Run(name, func(t *testing.T) { checkNew(t, form) })
	}
}

// checkNew makes an appointment and reads the same form back from it.
func checkNew(t *testing.T, form Form) {
	t.Helper()
	reader := NewReader(amsterdam(t))
	data, err := reader.New("uid-1", form, changedAt)
	if err != nil {
		t.Fatal(err)
	}
	if back, err := reader.FormOf(data); err != nil || back != form.clean() {
		t.Errorf("%+v, %v\n%s", back, err, data)
	}
	if slices.ContainsFunc(strings.Split(data, "\r\n"), func(line string) bool { return len(line) > foldAt }) {
		t.Errorf("a line is too long:\n%s", data)
	}
}

func TestNewAppointmentHasItsZone(t *testing.T) {
	data, err := NewReader(amsterdam(t)).New("uid-1", dentist(), changedAt)
	if err != nil || !strings.Contains(data, "TZID:Europe/Amsterdam\r\n") || !strings.Contains(data, "DTSTART;TZID=Europe/Amsterdam:20261228T100000") {
		t.Errorf("%v\n%s", err, data)
	}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	data, err = NewReader(tokyo).New("uid-1", dentist(), changedAt)
	if err != nil || !strings.Contains(data, "DTSTART:20261228T010000Z") || strings.Contains(data, "VTIMEZONE") {
		t.Errorf("%v\n%s", err, data)
	}
}

func TestIncompleteForms(t *testing.T) {
	for want, change := range map[error]func(*Form){
		ErrNoTitle: func(f *Form) { f.Title = " " },
		ErrTime:    func(f *Form) { f.StartTime = "25:00" },
		ErrOrder:   func(f *Form) { f.EndTime = "09:59" },
	} {
		form := dentist()
		change(&form)
		if _, err := NewReader(amsterdam(t)).New("uid-1", form, changedAt); !errors.Is(err, want) {
			t.Errorf("error = %v, want %v", err, want)
		}
	}
}

// edited changes an appointment with these lines and returns its new lines.
func edited(t *testing.T, lines string, change func(*Form)) string {
	t.Helper()
	reader, data := NewReader(amsterdam(t)), calendar(lines)
	form, err := reader.FormOf(data)
	if err != nil {
		t.Fatal(err)
	}
	change(&form)
	changed, err := reader.Edit(data, form, changedAt)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(changed, "\r\n", "\n")
}

const withReminder = "DTSTART;TZID=America/New_York:20261228T100000\nDURATION:PT1H\nDESCRIPTION:Oud\nX-ALT-DESC:<b>Oud</b>\nSEQUENCE:4\nX-EIGEN:blijft\n" +
	"BEGIN:VALARM\nTRIGGER:-PT15M\nDESCRIPTION:Herinnering\nEND:VALARM"

func TestEditChangesOnlyWhatChanged(t *testing.T) {
	got := edited(t, withReminder, func(f *Form) { f.Description = "Nieuw" })
	want := "DTSTART;TZID=America/New_York:20261228T100000\nDURATION:PT1H\nDESCRIPTION:Nieuw\nSEQUENCE:5\nX-EIGEN:blijft\n" +
		"DTSTAMP:20261227T120000Z\nLAST-MODIFIED:20261227T120000Z\nBEGIN:VALARM\nTRIGGER:-PT15M\nDESCRIPTION:Herinnering\nEND:VALARM\nEND:VEVENT"
	if !strings.Contains(got, want) {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	same := edited(t, withReminder, func(*Form) {})
	if same != strings.ReplaceAll(calendar(withReminder), "\r\n", "\n") {
		t.Errorf("changed without a change:\n%s", same)
	}
}

func TestEditTimes(t *testing.T) {
	later := func(f *Form) { f.StartTime, f.EndTime, f.AllDay = "17:00", "18:30", false }
	day := func(f *Form) { f.AllDay = true }
	for _, test := range []struct {
		lines  string
		change func(*Form)
		want   string
	}{
		{withReminder, later, "DTSTART;TZID=America/New_York:20261228T110000\nDTEND;TZID=America/New_York:20261228T123000\n"},
		{"DTSTART:20261228T090000Z\nDTEND:20261228T100000Z", later, "DTSTART:20261228T160000Z\nDTEND:20261228T173000Z\n"},
		{"DTSTART:20261228T090000\nDTEND:20261228T100000", later, "DTSTART:20261228T170000\nDTEND:20261228T183000\n"},
		{"DTSTART;TZID=W. Europe Standard Time:20261228T100000", later, "DTSTART;TZID=W. Europe Standard Time:20261228T170000\n"},
		{"DTSTART:20261228T090000Z\nDTEND:20261228T100000Z", day, "DTSTART;VALUE=DATE:20261228\nDTEND;VALUE=DATE:20261229\n"},
		{"DTSTART;VALUE=DATE:20261228", later, "END:VTIMEZONE\nBEGIN:VEVENT\nUID:1\nSUMMARY:Test\nDTSTART;TZID=Europe/Amsterdam:20261228T170000\n"},
	} {
		if got := edited(t, test.lines, test.change); !strings.Contains(got, test.want) || strings.Contains(got, "DURATION") {
			t.Errorf("got\n%s\nwant\n%s", got, test.want)
		}
	}
}

func TestWhatCannotBeChanged(t *testing.T) {
	const start = "DTSTART:20261228T100000\n"
	for lines, want := range map[string]error{start + "RRULE:FREQ=WEEKLY": ErrRepeats, start + "RECURRENCE-ID:20261228T100000": ErrRepeats,
		start + "ATTENDEE:mailto:sanne@example.nl": ErrGuests} {
		if _, err := NewReader(amsterdam(t)).Edit(calendar(lines), dentist(), changedAt); !errors.Is(err, want) {
			t.Errorf("%s: error = %v", lines, err)
		}
	}
}

func TestRenew(t *testing.T) {
	old, current := calendar("DTSTART:20261228T100000\nSEQUENCE:2"), calendar("DTSTART:20261229T100000\nSEQUENCE:7")
	if got := Renew(old, current, changedAt); !strings.Contains(got, "SEQUENCE:8") || !strings.Contains(got, "20261228T100000") {
		t.Error(got)
	}
	if got := Renew(old, "", changedAt); !strings.Contains(got, "SEQUENCE:3") {
		t.Error(got)
	}
}

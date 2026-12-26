package ical

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

func amsterdam(t *testing.T) *time.Location {
	t.Helper()
	zone, err := time.LoadLocation("Europe/Amsterdam")
	if err != nil {
		t.Fatal(err)
	}
	return zone
}

func calendar(events ...string) string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n")
	for _, event := range events {
		b.WriteString("BEGIN:VEVENT\r\nUID:1\r\nSUMMARY:Test\r\n" + event + "\r\nEND:VEVENT\r\n")
	}
	return b.String() + "END:VCALENDAR\r\n"
}

// in2026 lists the times between two days of 2026, as "0102T1504".
func in2026(t *testing.T, data, from, to string) string {
	t.Helper()
	zone := amsterdam(t)
	start, _ := time.ParseInLocation("0102 2006", from+" 2026", zone)
	end, _ := time.ParseInLocation("0102 2006", to+" 2026", zone)
	found, err := NewReader(zone).Occurrences(data, start, end)
	if err != nil {
		t.Fatal(err)
	}
	var times []string
	for _, o := range found {
		times = append(times, o.Start.Format("0102T1504")+"-"+o.End.Format("0102T1504"))
	}
	return strings.Join(times, " ")
}

func TestSingleAppointments(t *testing.T) {
	tests := map[string][2]string{
		"zone":           {"DTSTART;TZID=Europe/Amsterdam:20261228T100000\nDTEND;TZID=Europe/Amsterdam:20261228T103000", "1228T1000-1228T1030"},
		"utc":            {"DTSTART:20261228T090000Z\nDURATION:PT1H30M", "1228T1000-1228T1130"},
		"elsewhere":      {"DTSTART;TZID=America/New_York:20261228T100000\nDTEND;TZID=America/New_York:20261228T110000", "1228T1600-1228T1700"},
		"long zone name": {"DTSTART;TZID=\"/citadel.org/20210210_1/Europe/London\":20261228T100000", "1228T1100-1228T1100"},
		"outlook zone":   {"DTSTART;TZID=W. Europe Standard Time:20261228T100000", "1228T1000-1228T1000"},
		"no zone":        {"DTSTART:20261228T100000", "1228T1000-1228T1000"},
		"day":            {"DTSTART;VALUE=DATE:20261225\nDTEND;VALUE=DATE:20261227", "1225T0000-1227T0000"},
		"one day":        {"DTSTART;VALUE=DATE:20261225", "1225T0000-1226T0000"},
		"other month":    {"DTSTART:20261028T100000", ""},
		"cancelled":      {"DTSTART:20261228T100000\nSTATUS:CANCELLED", ""},
		"from before":    {"DTSTART;VALUE=DATE:20261128\nDTEND;VALUE=DATE:20261203", "1128T0000-1203T0000"},
	}
	for name, test := range tests {
		if got := in2026(t, calendar(test[0]), "1201", "1231"); got != test[1] {
			t.Errorf("%s: %s, want %s", name, got, test[1])
		}
	}
}

const at10 = "DTSTART;TZID=Europe/Amsterdam:20260106T100000\n"

func TestRepeatingAppointments(t *testing.T) {
	checkStarts(t, map[string][2]string{
		"summer time":    {at10 + "RRULE:FREQ=WEEKLY", "0324T1000 0331T1000 0407T1000 0414T1000"},
		"every 2 weeks":  {at10 + "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TH", "0331T1000 0402T1000 0414T1000"},
		"second tuesday": {at10 + "RRULE:FREQ=MONTHLY;BYDAY=2TU", "0414T1000"},
		"last workday":   {at10 + "RRULE:FREQ=MONTHLY;BYDAY=MO,TU,WE,TH,FR;BYSETPOS=-1", "0331T1000"},
		"count":          {at10 + "RRULE:FREQ=WEEKLY;COUNT=12", "0324T1000"},
	})
}

func TestEndAndExceptions(t *testing.T) {
	checkStarts(t, map[string][2]string{
		"until":       {at10 + "RRULE:FREQ=WEEKLY;UNTIL=20260331T080000Z", "0324T1000 0331T1000"},
		"until a day": {at10 + "RRULE:FREQ=WEEKLY;UNTIL=20260330", "0324T1000"},
		"not then":    {at10 + "RRULE:FREQ=WEEKLY\nEXDATE;TZID=Europe/Amsterdam:20260324T100000,20260407T100000", "0331T1000 0414T1000"},
		"extra":       {at10 + "RDATE;TZID=Europe/Amsterdam:20260401T100000", "0401T1000"},
		"unknown":     {at10 + "RRULE:FREQ=YEARLY;BYWEEKNO=14", ""},
		"birthday":    {"DTSTART;VALUE=DATE:19840402\nRRULE:FREQ=YEARLY", "0402T0000"},
	})
}

// checkStarts compares when the appointments start between 20 March and 15
// April 2026.
func checkStarts(t *testing.T, tests map[string][2]string) {
	t.Helper()
	for name, test := range tests {
		var starts []string
		for _, both := range strings.Fields(in2026(t, calendar(test[0]), "0320", "0415")) {
			starts = append(starts, both[:9])
		}
		if got := strings.Join(starts, " "); got != test[1] {
			t.Errorf("%s: %s, want %s", name, got, test[1])
		}
	}
}

func TestChangedTimes(t *testing.T) {
	const weekly = "DTSTART;TZID=Europe/Amsterdam:20261201T100000\nRRULE:FREQ=WEEKLY"
	moved := "RECURRENCE-ID;TZID=Europe/Amsterdam:20261208T100000\nDTSTART;TZID=Europe/Amsterdam:20261209T140000"
	gone := "RECURRENCE-ID:20261215T090000Z\nDTSTART;TZID=Europe/Amsterdam:20261215T100000\nSTATUS:CANCELLED"
	got := in2026(t, calendar(weekly, moved, gone), "1201", "1224")
	if want := "1201T1000-1201T1000 1209T1400-1209T1400 1222T1000-1222T1000"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestTexts(t *testing.T) {
	data := calendar("DTSTART:20261228T100000\nLOCATION:Dorpsstraat 1\\, Voorbeeld\nDESCRIPTION:Lange\n  regel\\nen nog een\n" +
		"BEGIN:VALARM\nDESCRIPTION:Herinnering\nEND:VALARM\nATTACH;ENCODING=BASE64:AAAA\n BBBB")
	summary, ok, err := NewReader(amsterdam(t)).Summary(data)
	if err != nil || !ok || summary.Title != "Test" || summary.Place != "Dorpsstraat 1, Voorbeeld" {
		t.Errorf("summary = %+v, %t, %v", summary, ok, err)
	}
	if !strings.Contains(summary.Search, "Lange regel\nen nog een") || strings.Contains(summary.Search, "Herinnering") {
		t.Errorf("search text = %q", summary.Search)
	}
	if kept := WithoutFiles(data); strings.Contains(kept, "BBBB") || !strings.Contains(kept, "VALARM") {
		t.Errorf("without files:\n%s", kept)
	}
	if _, _, err := NewReader(time.UTC).Summary("BEGIN:VCARD"); err == nil {
		t.Error("a vCard was accepted")
	}
}

func TestSummaryKnowsTheEnd(t *testing.T) {
	const start = "DTSTART:20261228T100000\n"
	for rule, ends := range map[string]bool{"": true, "RRULE:FREQ=DAILY;UNTIL=20270101": true, "RRULE:FREQ=DAILY": false, "RRULE:FREQ=DAILY;COUNT=3": false} {
		summary, _, err := NewReader(time.UTC).Summary(calendar(start + rule))
		if err != nil || summary.Last.IsZero() == ends {
			t.Errorf("%q: last = %v, %v", rule, summary.Last, err)
		}
	}
}

func TestPlannedOn(t *testing.T) {
	const weekly = "DTSTART;TZID=Europe/Amsterdam:20261201T100000\nRRULE:FREQ=WEEKLY"
	moved := "RECURRENCE-ID;TZID=Europe/Amsterdam:20261208T100000\nDTSTART;TZID=Europe/Amsterdam:20270109T140000"
	gone := "RECURRENCE-ID:20261215T090000Z\nDTSTART;TZID=Europe/Amsterdam:20261215T100000\nSTATUS:CANCELLED"
	series, single := calendar(weekly, moved, gone), calendar("DTSTART:20261228T100000")
	zone := amsterdam(t)
	for _, test := range []struct{ data, day, want string }{
		{series, "1201", "20261201T1000"}, {series, "1208", "20270109T1400"}, {series, "1215", ""}, {series, "1223", ""},
		{single, "1228", "20261228T1000"}, {single, "0101", "20261228T1000"},
	} {
		day, _ := time.ParseInLocation("0102 2006", test.day+" 2026", zone)
		o, ok, err := NewReader(zone).PlannedOn(test.data, "1", day)
		if got := o.Start.Format("20060102T1504"); err != nil || ok != (test.want != "") || ok && got != test.want {
			t.Errorf("%s: %s %v %v, want %q", test.day, got, ok, err, test.want)
		}
	}
	if _, ok, _ := NewReader(zone).PlannedOn(single, "2", time.Time{}); ok {
		t.Error("found an appointment with another UID")
	}
}

package due

import (
	"strconv"
	"strings"
	"time"
)

var months = [...]string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// weekdays starts with Sunday, like time.Weekday.
var weekdays = [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}

// read reads a day as people write it. Without a year it is the first one to
// come, today included; a day of the week is always after today.
func read(word string, today time.Time) (time.Time, bool) {
	fields := strings.Fields(strings.ToLower(word))
	if len(fields) > 1 {
		return readNamed(fields, today)
	}
	if fields[0][0] >= '0' && fields[0][0] <= '9' {
		return readNumbers(fields[0], today)
	}
	return readWord(fields[0], today)
}

func readWord(word string, today time.Time) (time.Time, bool) {
	for days, name := range []string{"vandaag", "morgen", "overmorgen"} {
		if word == name {
			return after(today, days), true
		}
	}
	for i, name := range weekdays {
		if word == name || word == name[:2] {
			return after(today, (i-int(today.Weekday())+6)%7+1), true
		}
	}
	return time.Time{}, false
}

// readNamed reads "15 maart", "15 mrt" and "15 maart 2027".
func readNamed(fields []string, today time.Time) (time.Time, bool) {
	month := 0
	for i, name := range months {
		if fields[1] == name || fields[1] == name[:3] || fields[1] == "mrt" && name == "maart" {
			month = i + 1
		}
	}
	if month == 0 {
		return time.Time{}, false
	}
	year := 0
	if len(fields) > 2 {
		year, _ = strconv.Atoi(fields[2])
	}
	day, _ := strconv.Atoi(fields[0])
	return date(year, month, day, today)
}

// readNumbers reads "15-3", "15/3", "15-3-27", "15-3-2027" and "2027-03-15".
func readNumbers(word string, today time.Time) (time.Time, bool) {
	parts := strings.FieldsFunc(word, func(r rune) bool { return r == '-' || r == '/' })
	var numbers [3]int
	for i, part := range parts {
		numbers[i], _ = strconv.Atoi(part)
	}
	day, month, year := numbers[0], numbers[1], numbers[2]
	switch {
	case len(parts[0]) == 4 && len(parts) == 3:
		return date(day, month, year, today)
	case len(parts) == 3 && len(parts[2]) == 2:
		year += 2000
	case len(parts) == 3 && len(parts[2]) != 4:
		return time.Time{}, false
	}
	return date(year, month, day, today)
}

// date returns a day that exists. Year 0 means the first one to come; that
// can take eight years, for 29 February.
func date(year, month, day int, today time.Time) (time.Time, bool) {
	first, last := year, year
	if year == 0 {
		first, last = today.Year(), today.Year()+8
	}
	for y := first; y <= last; y++ {
		t := time.Date(y, time.Month(month), day, 0, 0, 0, 0, time.Local)
		if t.Day() == day && int(t.Month()) == month && (year != 0 || !t.Before(after(today, 0))) {
			return t, true
		}
	}
	return time.Time{}, false
}

// after returns the start of the day a number of days after another.
func after(day time.Time, days int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day()+days, 0, 0, 0, 0, time.Local)
}

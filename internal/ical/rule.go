package ical

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// errRule says that an appointment repeats in a way that is not supported.
var errRule = errors.New("unsupported way of repeating")

// rule is a way of repeating, such as "every second Tuesday of the month".
type rule struct {
	freq      string
	interval  int
	count     int // 0: no limit
	until     moment
	hasUntil  bool
	weekStart time.Weekday
	days      []weekday
	monthDays []int // negative: from the end of the month
	months    []int
	positions []int // which of the days in a period; negative: from the end
}

// weekday is a day of the week, or with nth only the first (1), second (2)
// or last (-1) one in the month or year.
type weekday struct {
	nth int
	day time.Weekday
}

// weekdayNames are the names in a rule, with Sunday as number 0.
const weekdayNames = "SUMOTUWETHFRSA"

func (r *Reader) rule(value string) (rule, error) {
	parsed := rule{interval: 1, weekStart: time.Monday}
	for _, part := range strings.Split(strings.ToUpper(strings.TrimSpace(value)), ";") {
		if part == "" {
			continue
		}
		name, value, _ := strings.Cut(part, "=")
		if err := r.rulePart(&parsed, name, value); err != nil {
			return rule{}, err
		}
	}
	if !slices.Contains([]string{"DAILY", "WEEKLY", "MONTHLY", "YEARLY"}, parsed.freq) || parsed.interval < 1 {
		return rule{}, errRule
	}
	return parsed, nil
}

func (r *Reader) rulePart(to *rule, name, value string) (err error) {
	switch name {
	case "FREQ":
		to.freq = value
	case "INTERVAL":
		to.interval, err = strconv.Atoi(value)
	case "COUNT":
		to.count, err = strconv.Atoi(value)
	case "UNTIL":
		to.until, to.hasUntil = r.moment(value, "")
	case "WKST":
		to.weekStart, err = parseWeekday(value)
	default:
		return to.byPart(name, value)
	}
	return err
}

// byPart reads the parts that say on which days it is. BYWEEKNO, BYYEARDAY
// and parts of a day are rare, and not supported.
func (r *rule) byPart(name, value string) (err error) {
	switch name {
	case "BYDAY":
		r.days, err = parseList(value, parseNthWeekday)
	case "BYMONTHDAY":
		r.monthDays, err = parseList(value, strconv.Atoi)
	case "BYMONTH":
		r.months, err = parseList(value, strconv.Atoi)
	case "BYSETPOS":
		r.positions, err = parseList(value, strconv.Atoi)
	default:
		return errRule
	}
	return err
}

func parseList[T any](value string, parse func(string) (T, error)) ([]T, error) {
	var list []T
	for _, part := range strings.Split(value, ",") {
		item, err := parse(strings.TrimSpace(part))
		if err != nil {
			return nil, errRule
		}
		list = append(list, item)
	}
	return list, nil
}

func parseWeekday(name string) (time.Weekday, error) {
	i := strings.Index(weekdayNames, name)
	if len(name) != 2 || i < 0 || i%2 != 0 {
		return 0, errRule
	}
	return time.Weekday(i / 2), nil
}

// parseNthWeekday reads TU, 2TU or -1TU.
func parseNthWeekday(value string) (weekday, error) {
	if len(value) < 2 {
		return weekday{}, errRule
	}
	day, err := parseWeekday(value[len(value)-2:])
	nth := 0
	if number := value[:len(value)-2]; err == nil && number != "" {
		nth, err = strconv.Atoi(number)
	}
	return weekday{nth, day}, err
}

// period returns the first day of the nth period, such as a month, counted
// from the one that start is in.
func (r rule) period(start time.Time, n int) time.Time {
	n *= r.interval
	switch r.freq {
	case "DAILY":
		return date(start.Year(), start.Month(), start.Day()+n)
	case "WEEKLY":
		back := (int(start.Weekday()) - int(r.weekStart) + 7) % 7
		return date(start.Year(), start.Month(), start.Day()-back+7*n)
	case "MONTHLY":
		return date(start.Year(), start.Month()+time.Month(n), 1)
	}
	return date(start.Year()+n, 1, 1)
}

// skip returns the first period that matters when nothing before from does.
func (r rule) skip(start, from time.Time) int {
	if r.count > 0 || !from.After(start) {
		return 0 // with a count, every time has to be counted
	}
	days := int(from.Sub(start).Hours() / 24)
	length := map[string]int{"DAILY": 1, "WEEKLY": 7, "MONTHLY": 31, "YEARLY": 366}[r.freq]
	return max(0, days/(length*r.interval)-1)
}

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// daysIn returns the days in a period on which the appointment takes place.
func (r rule) daysIn(period, start time.Time) []time.Time {
	var days []time.Time
	switch r.freq {
	case "DAILY":
		days = r.filter([]time.Time{period})
	case "WEEKLY":
		days = r.inWeek(period, start)
	case "MONTHLY":
		days = r.inMonth(period, start)
	default:
		days = r.inYear(period, start)
	}
	slices.SortFunc(days, time.Time.Compare)
	return r.pick(slices.Compact(days))
}

// filter keeps the days that fit every part of the rule.
func (r rule) filter(days []time.Time) []time.Time {
	return slices.DeleteFunc(days, func(day time.Time) bool {
		return !r.inMonths(day) || !r.onMonthDay(day) || !r.onWeekday(day)
	})
}

func (r rule) inMonths(day time.Time) bool {
	return len(r.months) == 0 || slices.Contains(r.months, int(day.Month()))
}

func (r rule) onMonthDay(day time.Time) bool {
	fromEnd := day.Day() - lastDay(day) - 1
	return len(r.monthDays) == 0 || slices.Contains(r.monthDays, day.Day()) || slices.Contains(r.monthDays, fromEnd)
}

func (r rule) onWeekday(day time.Time) bool {
	return len(r.days) == 0 || slices.ContainsFunc(r.days, func(w weekday) bool { return w.day == day.Weekday() })
}

func lastDay(day time.Time) int { return date(day.Year(), day.Month()+1, 0).Day() }

func (r rule) inWeek(period, start time.Time) []time.Time {
	var days []time.Time
	for i := range 7 {
		day := period.AddDate(0, 0, i)
		if len(r.days) > 0 || day.Weekday() == start.Weekday() {
			days = append(days, day)
		}
	}
	return r.filter(days)
}

func (r rule) inMonth(period, start time.Time) []time.Time {
	if !r.inMonths(period) {
		return nil
	}
	if len(r.days) == 0 && len(r.monthDays) == 0 {
		return sameDay(period, start.Day())
	}
	return r.nthOnly(span(period, date(period.Year(), period.Month()+1, 1)))
}

// sameDay is that day of the month, or nothing in a month that is too short.
func sameDay(month time.Time, day int) []time.Time {
	if day > lastDay(month) {
		return nil
	}
	return []time.Time{date(month.Year(), month.Month(), day)}
}

func (r rule) inYear(period, start time.Time) []time.Time {
	if len(r.months) == 0 && len(r.days) > 0 { // the second Tuesday is then that of the year
		return r.nthOnly(span(period, date(period.Year()+1, 1, 1)))
	}
	var days []time.Time
	for month := time.January; month <= time.December; month++ {
		fixed := len(r.months) == 0 && len(r.monthDays) == 0
		if !fixed || month == start.Month() {
			days = append(days, r.inMonth(date(period.Year(), month, 1), start)...)
		}
	}
	return days
}

// span lists the days from first up to end.
func span(first, end time.Time) []time.Time {
	var days []time.Time
	for day := first; day.Before(end); day = day.AddDate(0, 0, 1) {
		days = append(days, day)
	}
	return days
}

// nthOnly filters the days of a whole month or year; of a weekday with a
// number, such as the second Tuesday, only that one stays.
func (r rule) nthOnly(days []time.Time) []time.Time {
	first, count := days[0], len(days)
	return slices.DeleteFunc(r.filter(days), func(day time.Time) bool {
		if len(r.days) == 0 {
			return false
		}
		index := int(day.Sub(first).Hours() / 24)
		nth, fromEnd := index/7+1, -((count-1-index)/7 + 1)
		return !slices.ContainsFunc(r.days, func(w weekday) bool {
			return w.day == day.Weekday() && (w.nth == 0 || w.nth == nth || w.nth == fromEnd)
		})
	})
}

// pick keeps only some of the days in a period, such as the last one.
func (r rule) pick(days []time.Time) []time.Time {
	if len(r.positions) == 0 {
		return days
	}
	var picked []time.Time
	for i, day := range days {
		if slices.Contains(r.positions, i+1) || slices.Contains(r.positions, i-len(days)) {
			picked = append(picked, day)
		}
	}
	return picked
}

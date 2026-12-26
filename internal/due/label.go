package due

import (
	"fmt"
	"time"
)

// farAway is from how many days a label needs the year.
const farAway = 300

// Days counts the days from today until the day; it is negative for a day
// that is over.
func Days(day, today time.Time) int {
	return int(number(day) - number(today))
}

// number counts calendar days, so a day of 23 hours counts too.
func number(t time.Time) int64 {
	t = t.Local()
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60)
}

// Label is a short name for the day, such as "morgen", "wo 30 december" or
// "15 maart".
func Label(day, today time.Time) string {
	days := Days(day, today)
	name := fmt.Sprintf("%d %s", day.Day(), months[day.Month()-1])
	switch {
	case days == -1:
		return "gisteren"
	case days == 0:
		return "vandaag"
	case days == 1:
		return "morgen"
	case days > 1 && days <= 7:
		return weekdays[day.Weekday()][:2] + " " + name
	case days > farAway || days < -farAway:
		return fmt.Sprintf("%s %d", name, day.Year())
	}
	return name
}

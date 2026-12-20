package fail2ban

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	maxAddresses = 10 // the most active addresses listed in the note
	trendDays    = 7  // the days in the trend line, today included
	surgeFactor  = 3  // a day with this many times the average bans is unusual
	surgeMinimum = 10 // but only from this many bans, so quiet weeks stay quiet
	surgeHistory = 3  // and only with at least this many earlier days to compare with
)

// JailCount is one row of the table per jail.
type JailCount struct {
	Jail   string
	Bans   int // new bans in the period
	Banned int // addresses banned right now
}

// Address is one row of the table of the most active addresses.
type Address struct {
	IP    string
	Jail  string
	Bans  int // bans in the period
	Total int // the highest bancount of Fail2Ban in the period
	Last  time.Time
}

// DayCount is the number of bans of one summary, by its day.
type DayCount struct {
	Day  string // 2006-01-02
	Bans int
}

// Summary is the content of one day's note.
type Summary struct {
	From, To  time.Time
	Jails     []JailCount
	Addresses []Address
	Others    int        // addresses with bans that are not listed
	Days      []DayCount // the trend, oldest first, this summary last
	Alerts    []string   // what stands out, under "Opvallend"; empty when nothing does
}

// Summarize makes the summary of the period from..to. history holds the
// counts of earlier days; watch names the jails where a single ban stands out.
func Summarize(snap Snapshot, from, to time.Time, history []DayCount, watch []string) Summary {
	s := Summary{From: from, To: to, Jails: jailCounts(snap)}
	s.Addresses, s.Others = addresses(snap.Bans)
	earlier := lastDays(history, to, trendDays-1)
	s.Days = append(earlier, DayCount{Day: to.Format(time.DateOnly), Bans: len(snap.Bans)})
	s.Alerts = append(watchAlerts(s.Jails, watch), surgeAlert(len(snap.Bans), earlier)...)
	return s
}

// jailCounts counts per jail, including jails without bans.
func jailCounts(snap Snapshot) []JailCount {
	counts := map[string]*JailCount{}
	row := func(jail string) *JailCount {
		if counts[jail] == nil {
			counts[jail] = &JailCount{Jail: jail}
		}
		return counts[jail]
	}
	for _, jail := range snap.Jails {
		row(jail)
	}
	for _, b := range snap.Bans {
		row(b.Jail).Bans++
	}
	for jail, n := range snap.Banned {
		row(jail).Banned = n
	}
	return sortedJails(counts)
}

func sortedJails(counts map[string]*JailCount) []JailCount {
	rows := make([]JailCount, 0, len(counts))
	for _, c := range counts {
		rows = append(rows, *c)
	}
	slices.SortFunc(rows, func(a, b JailCount) int { return strings.Compare(a.Jail, b.Jail) })
	return rows
}

// addresses groups the bans by address and jail, most bans first, and
// counts the ones that do not fit in the list.
func addresses(bans []Ban) ([]Address, int) {
	byKey := map[string]*Address{}
	var rows []*Address
	for _, b := range bans {
		key := b.IP + "|" + b.Jail
		a := byKey[key]
		if a == nil {
			a = &Address{IP: b.IP, Jail: b.Jail}
			byKey[key] = a
			rows = append(rows, a)
		}
		a.Bans++
		a.Total = max(a.Total, b.Count)
		a.Last = b.At // the bans come oldest first
	}
	list := mostActive(rows)
	return list, len(rows) - len(list)
}

func mostActive(rows []*Address) []Address {
	slices.SortStableFunc(rows, func(a, b *Address) int {
		return cmp.Or(b.Bans-a.Bans, b.Last.Compare(a.Last))
	})
	list := make([]Address, 0, min(len(rows), maxAddresses))
	for _, a := range rows[:min(len(rows), maxAddresses)] {
		list = append(list, *a)
	}
	return list
}

// lastDays keeps the counts of the n days before the day of to.
func lastDays(history []DayCount, to time.Time, n int) []DayCount {
	today := to.Format(time.DateOnly)
	first := to.AddDate(0, 0, -n).Format(time.DateOnly)
	var days []DayCount
	for _, d := range history {
		if d.Day >= first && d.Day < today {
			days = append(days, d)
		}
	}
	return days
}

// watchAlerts names the watched jails that had a ban.
func watchAlerts(jails []JailCount, watch []string) []string {
	var alerts []string
	for _, j := range jails {
		if j.Bans > 0 && slices.Contains(watch, j.Jail) {
			alerts = append(alerts, fmt.Sprintf("%s in %s: die jail wordt extra in de gaten gehouden.",
				countBans(j.Bans), j.Jail))
		}
	}
	return alerts
}

// surgeAlert says when today has many times the bans of the days before.
func surgeAlert(bans int, earlier []DayCount) []string {
	if len(earlier) < surgeHistory || bans < surgeMinimum {
		return nil
	}
	total := 0
	for _, d := range earlier {
		total += d.Bans
	}
	average := float64(total) / float64(len(earlier))
	if float64(bans) <= surgeFactor*average {
		return nil
	}
	return []string{fmt.Sprintf("Ongewoon veel: %s, tegen gemiddeld %.0f per dag in de %d dagen ervoor.",
		countBans(bans), average, len(earlier))}
}

func countBans(n int) string {
	if n == 1 {
		return "1 ban"
	}
	return fmt.Sprintf("%d bans", n)
}

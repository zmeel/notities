package fail2ban

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func ban(jail, ip string, ago time.Duration, count int) Ban {
	return Ban{Jail: jail, IP: ip, At: testNow.Add(-ago), Count: count}
}

func TestSummarizeCountsPerJail(t *testing.T) {
	snap := Snapshot{
		Jails:  []string{"sasl", "dovecot", "vaulwarden-auth"},
		Bans:   []Ban{ban("sasl", "203.0.113.7", 3*time.Hour, 1), ban("sasl", "203.0.113.8", time.Hour, 1)},
		Banned: map[string]int{"sasl": 1},
	}
	s := Summarize(snap, testNow.Add(-period), testNow, nil, nil)
	want := []JailCount{{"dovecot", 0, 0}, {"sasl", 2, 1}, {"vaulwarden-auth", 0, 0}}
	if fmt.Sprint(s.Jails) != fmt.Sprint(want) {
		t.Errorf("jails = %v, want %v", s.Jails, want)
	}
	if len(s.Alerts) != 0 {
		t.Errorf("alerts = %v, want none", s.Alerts)
	}
}

func TestSummarizeListsTheMostActiveAddresses(t *testing.T) {
	bans := []Ban{ban("sasl", "203.0.113.7", 5*time.Hour, 4), ban("sasl", "203.0.113.7", 2*time.Hour, 5)}
	for i := range maxAddresses {
		bans = append(bans, ban("dovecot", fmt.Sprintf("198.51.100.%d", i), time.Duration(i)*time.Minute, 1))
	}
	s := Summarize(Snapshot{Bans: bans}, testNow.Add(-period), testNow, nil, nil)
	first := s.Addresses[0]
	if first.IP != "203.0.113.7" || first.Bans != 2 || first.Total != 5 || !first.Last.Equal(testNow.Add(-2*time.Hour)) {
		t.Errorf("first address = %+v, want the one with two bans", first)
	}
	if len(s.Addresses) != maxAddresses || s.Others != 1 {
		t.Errorf("%d addresses listed and %d others, want %d and 1", len(s.Addresses), s.Others, maxAddresses)
	}
	if s.Addresses[1].IP != "198.51.100.0" {
		t.Errorf("second address = %s, want the newest of the single bans", s.Addresses[1].IP)
	}
}

func TestSummarizeAlertsOnAWatchedJail(t *testing.T) {
	snap := Snapshot{Bans: []Ban{ban("vaulwarden-auth", "203.0.113.7", time.Hour, 1)}}
	s := Summarize(snap, testNow.Add(-period), testNow, nil, []string{"vaulwarden-auth"})
	if len(s.Alerts) != 1 || !strings.Contains(s.Alerts[0], "1 ban in vaulwarden-auth") {
		t.Errorf("alerts = %v", s.Alerts)
	}
}

// surgeCase is a day with bans after the days of history.
type surgeCase struct {
	name    string
	bans    int
	history []DayCount
	alert   bool
}

func TestSummarizeAlertsOnASurge(t *testing.T) {
	tests := []surgeCase{
		{"many more than usual", 40, days(5, 5, 5), true},
		{"three times is not more", 15, days(5, 5, 5), false},
		{"too few bans", 9, days(0, 0, 0), false},
		{"too little history", 40, days(5, 5), false},
		{"from nothing", 10, days(0, 0, 0, 0), true},
	}
	for _, tt := range tests {
		snap := Snapshot{Bans: make([]Ban, tt.bans)}
		s := Summarize(snap, testNow.Add(-period), testNow, tt.history, nil)
		if got := len(s.Alerts) == 1; got != tt.alert {
			t.Errorf("%s: alerts = %v, want alert %v", tt.name, s.Alerts, tt.alert)
		}
	}
}

// days makes the counts of the days before testNow, the last one yesterday.
func days(counts ...int) []DayCount {
	var list []DayCount
	for i, n := range counts {
		day := testNow.AddDate(0, 0, i-len(counts)).Format(time.DateOnly)
		list = append(list, DayCount{Day: day, Bans: n})
	}
	return list
}

func TestTheTrendShowsAWeek(t *testing.T) {
	history := append(days(1, 2, 3, 4, 5, 6, 7, 8), DayCount{Day: testNow.Format(time.DateOnly), Bans: 99})
	s := Summarize(Snapshot{Bans: make([]Ban, 9)}, testNow.Add(-period), testNow, history, nil)
	got := fmt.Sprint(s.Days)
	want := "[{2026-12-14 3} {2026-12-15 4} {2026-12-16 5} {2026-12-17 6} {2026-12-18 7} {2026-12-19 8} {2026-12-20 9}]"
	if got != want {
		t.Errorf("days = %s, want %s", got, want)
	}
}

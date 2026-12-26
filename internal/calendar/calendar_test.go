package calendar

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

// fakeSource is a server with one calendar, in memory.
type fakeSource struct {
	events  map[string]string
	fetched int
	err     error
	late    int   // how many times a change is not visible yet
	refuse  error // what a change gets as an answer
}

func (f *fakeSource) Calendars(context.Context) ([]dav.Calendar, error) {
	return []dav.Calendar{{Href: "/home/", Name: "Thuis", Color: "#ff0000"}}, f.err
}

func (f *fakeSource) ETags(context.Context, string) (map[string]string, error) {
	tags := map[string]string{}
	for href, data := range f.events {
		tags[href] = data // any change is a new tag
	}
	return tags, nil
}

func (f *fakeSource) Events(_ context.Context, _ string, hrefs []string) ([]dav.Item, error) {
	if f.late > 0 {
		f.late--
		return nil, nil
	}
	var items []dav.Item
	for _, href := range hrefs {
		if data, ok := f.events[href]; ok {
			f.fetched++
			items = append(items, dav.Item{Href: href, ETag: data, Data: data})
		}
	}
	return items, nil
}

func (f *fakeSource) Create(_ context.Context, href, data string) error {
	if _, there := f.events[href]; there {
		return dav.ErrChanged
	}
	return f.write(href, data)
}

func (f *fakeSource) Replace(_ context.Context, href, etag, data string) error {
	if f.events[href] != etag {
		return dav.ErrChanged
	}
	return f.write(href, data)
}

func (f *fakeSource) write(href, data string) error {
	if f.refuse == nil {
		f.events[href] = data
	}
	return f.refuse
}

func (f *fakeSource) Delete(_ context.Context, href, etag string) error {
	if f.events[href] != etag {
		return dav.ErrChanged
	}
	if f.refuse == nil {
		delete(f.events, href)
	}
	return f.refuse
}

func event(title, lines string) string {
	return "BEGIN:VCALENDAR\nBEGIN:VEVENT\nUID:" + title + "\nSUMMARY:" + title + "\n" + lines + "\nEND:VEVENT\nEND:VCALENDAR\n"
}

type syncTest struct {
	*testing.T
	source *fakeSource
	syncer *Syncer
	store  *store.Store
}

// newSyncTest syncs three appointments on 28 December 2026.
func newSyncTest(t *testing.T) syncTest {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	source := &fakeSource{events: map[string]string{
		"/home/1.ics": event("Tandarts", "DTSTART:20261230T100000\nDTEND:20261230T103000\nLOCATION:Dorpsstraat 1"),
		"/home/2.ics": event("Sporten", "DTSTART:20261201T190000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY"),
		"/home/3.ics": event("Vakantie", "DTSTART;VALUE=DATE:20261230\nDTEND;VALUE=DATE:20270103"),
	}}
	test := syncTest{T: t, source: source, syncer: NewSyncer(st, source), store: st}
	test.syncer.pause = 0
	test.syncer.now = func() time.Time { return time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local) }
	test.sync()
	return test
}

func (t syncTest) sync() {
	t.Helper()
	if err := t.syncer.Sync(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// month lists the days and titles in a month.
func (t syncTest) month(name string) string {
	t.Helper()
	month, err := ParseMonth(name)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := Between(context.Background(), t.store, month.Start(), month.Add(1).Start())
	if err != nil {
		t.Fatal(err)
	}
	return list(entries)
}

func list(entries []Entry) string {
	var items []string
	for _, e := range entries {
		items = append(items, e.Start.Format("2 ")+e.Title)
	}
	return strings.Join(items, ", ")
}

func TestSyncCopiesAppointments(t *testing.T) {
	test := newSyncTest(t)
	if got := test.month("2026-12"); got != "1 Sporten, 8 Sporten, 15 Sporten, 22 Sporten, 29 Sporten, 30 Vakantie, 30 Tandarts" {
		t.Errorf("December: %s", got)
	}
	if got := test.month("2027-01"); got != "30 Vakantie, 5 Sporten, 12 Sporten, 19 Sporten, 26 Sporten" {
		t.Errorf("January: %s", got)
	}
	notes, err := test.store.MonthNotes(context.Background())
	if err != nil || len(notes) != 2 || notes["2026-12"] == 0 || notes["2027-01"] == 0 {
		t.Errorf("notes of months: %v, %v", notes, err)
	}
	if recent, err := test.store.RecentNotes(context.Background(), 10); err != nil || len(recent) != 0 {
		t.Errorf("empty months are among the recent notes: %v, %v", recent, err)
	}
}

func TestSyncFetchesOnlyChanges(t *testing.T) {
	test := newSyncTest(t)
	test.source.fetched = 0
	test.source.events["/home/1.ics"] = event("Mondhygiënist", "DTSTART:20261231T100000")
	delete(test.source.events, "/home/2.ics")
	test.sync()
	test.sync()
	if test.source.fetched != 1 {
		t.Errorf("fetched %d appointments, want 1", test.source.fetched)
	}
	if got := test.month("2026-12"); got != "30 Vakantie, 31 Mondhygiënist" {
		t.Errorf("December: %s", got)
	}
}

func TestSyncSkipsWhatItCannotRead(t *testing.T) {
	test := newSyncTest(t)
	test.source.events = map[string]string{"/home/9.ics": "geen agenda", "/home/8.ics": "BEGIN:VCALENDAR\nBEGIN:VTODO\nEND:VTODO\nEND:VCALENDAR"}
	test.source.fetched = 0
	test.sync()
	test.sync()
	if got := test.month("2026-12"); got != "" || test.source.fetched != 2 {
		t.Errorf("got %q after fetching %d", got, test.source.fetched)
	}
}

func TestMonthsWithoutServer(t *testing.T) {
	test := newSyncTest(t)
	test.source.err = dav.ErrLogin
	test.syncer.now = func() time.Time { return time.Date(2027, 1, 1, 0, 0, 0, 0, time.Local) }
	if err := test.syncer.Sync(context.Background()); !errors.Is(err, dav.ErrLogin) || !errors.Is(test.syncer.Status().Err, dav.ErrLogin) {
		t.Errorf("error = %v", err)
	}
	notes, err := test.store.MonthNotes(context.Background())
	if err != nil || notes["2027-02"] == 0 {
		t.Errorf("no note for February: %v, %v", notes, err)
	}
	if got := test.month("2026-12"); !strings.Contains(got, "Tandarts") {
		t.Errorf("the appointments are gone: %s", got)
	}
}

func TestSearch(t *testing.T) {
	test := newSyncTest(t)
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local)
	for query, want := range map[string]string{"dorps tand": "30 Tandarts", "sporten": "29 Sporten", "xyz": "", "": ""} {
		if entries, err := Search(context.Background(), test.store, query, now); err != nil || list(entries) != want {
			t.Errorf("%q: %s, %v; want %s", query, list(entries), err, want)
		}
	}
	entries, err := Search(context.Background(), test.store, "tandarts", now.AddDate(1, 0, 0))
	if err != nil || list(entries) != "30 Tandarts" {
		t.Errorf("an appointment in the past: %s, %v", list(entries), err)
	}
}

func TestParseMonth(t *testing.T) {
	month, err := ParseMonth("2026-12")
	if err != nil || month.Title() != "December 2026" || month.Add(1).String() != "2027-01" {
		t.Errorf("month = %v, %v", month, err)
	}
	for _, wrong := range []string{"", "2026-13", "0001-01", "2026-12-01"} {
		if _, err := ParseMonth(wrong); err == nil {
			t.Errorf("%q was accepted", wrong)
		}
	}
}

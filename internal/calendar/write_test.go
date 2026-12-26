package calendar

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

func party() ical.Form {
	return ical.Form{Title: "Feest", StartDay: "2026-12-31", StartTime: "20:30", EndDay: "2027-01-01", EndTime: "01:00"}
}

// event finds an appointment by its address.
func (t syncTest) event(href string) store.CalendarEvent {
	t.Helper()
	event, err := t.store.EventByHref(context.Background(), href)
	if err != nil {
		t.Fatal(err)
	}
	return event
}

// change saves an appointment with another title.
func (t syncTest) change(event store.CalendarEvent, title string) error {
	t.Helper()
	form, err := ical.NewReader(time.Local).FormOf(event.ICS)
	if err != nil {
		t.Fatal(err)
	}
	form.Title = title
	return t.syncer.Save(context.Background(), event.ID, Fingerprint(event.ICS), form)
}

func (t syncTest) delete(href string) error {
	t.Helper()
	event := t.event(href)
	return t.syncer.Delete(context.Background(), event.ID, Fingerprint(event.ICS))
}

func (t syncTest) versions() []store.EventVersion {
	t.Helper()
	versions, err := t.store.EventVersions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return versions
}

func TestSave(t *testing.T) {
	test := newSyncTest(t)
	if err := test.change(test.event("/home/1.ics"), "Mondhygiënist"); err != nil {
		t.Fatal(err)
	}
	if got := test.month("2026-12"); !strings.Contains(got, "30 Mondhygiënist") || strings.Contains(got, "Tandarts") || len(test.source.events) != 3 {
		t.Errorf("December: %s", got)
	}
	if versions := test.versions(); len(versions) != 1 || versions[0].Deleted || !strings.Contains(versions[0].ICS, "Tandarts") {
		t.Errorf("versions = %+v", versions)
	}
}

func TestSaveNeverOverwritesANewerVersion(t *testing.T) {
	test := newSyncTest(t)
	event := test.event("/home/1.ics")
	newer := strings.Replace(event.ICS, "SUMMARY:Tandarts", "SUMMARY:Tandarts verzet", 1)
	test.source.events["/home/1.ics"] = newer
	if err := test.change(event, "Mondhygiënist"); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("error = %v", err)
	}
	if err := test.syncer.Delete(context.Background(), event.ID, Fingerprint(event.ICS)); !errors.Is(err, dav.ErrChanged) {
		t.Errorf("error of deleting = %v", err)
	}
	if test.source.events["/home/1.ics"] != newer || !strings.Contains(test.month("2026-12"), "Tandarts verzet") || len(test.versions()) != 0 {
		t.Error("the newer version is not on the server and here")
	}
}

func TestSaveOfSomethingGone(t *testing.T) {
	test := newSyncTest(t)
	event := test.event("/home/1.ics")
	delete(test.source.events, "/home/1.ics")
	if err := test.change(event, "Anders"); !errors.Is(err, dav.ErrGone) {
		t.Errorf("error = %v", err)
	}
	if got := test.month("2026-12"); strings.Contains(got, "Tandarts") {
		t.Errorf("it is still here: %s", got)
	}
}

func TestRefusedChangeLeavesNoVersion(t *testing.T) {
	test := newSyncTest(t)
	test.source.refuse = dav.ErrReadOnly
	if err := test.change(test.event("/home/1.ics"), "Anders"); !errors.Is(err, dav.ErrReadOnly) {
		t.Errorf("error = %v", err)
	}
	if err := test.delete("/home/1.ics"); !errors.Is(err, dav.ErrReadOnly) {
		t.Errorf("error = %v", err)
	}
	if len(test.versions()) != 0 || !strings.Contains(test.month("2026-12"), "Tandarts") {
		t.Error("something changed here, but not on the server")
	}
}

func TestCreateOnlyOnce(t *testing.T) {
	for _, late := range []int{0, 2, 9} {
		createTwice(t, late)
	}
}

// createTwice sends a form again while the server does not show it yet, and
// then with something else in it.
func createTwice(t *testing.T, late int) {
	t.Helper()
	test, uid, ctx, other := newSyncTest(t), dav.NewUID(), context.Background(), party()
	other.Title = "Groot feest"
	first, err := test.syncer.Create(ctx, "/home/", uid, party())
	if err != nil {
		t.Fatal(err)
	}
	test.source.late = late
	if again, err := test.syncer.Create(ctx, "/home/", uid, party()); late == 0 && (err != nil || again != first) {
		t.Errorf("the same form again: %d, %v; want %d", again, err, first)
	}
	test.source.late = 0
	if id, err := test.syncer.Create(ctx, "/home/", uid, other); id != first || !errors.Is(err, ErrExists) {
		t.Errorf("a changed form: %d, %v", id, err)
	}
	if december := test.month("2026-12"); len(test.source.events) != 4 || strings.Count(december, "eest") != 1 {
		t.Errorf("%d appointments, December: %s", len(test.source.events), december)
	}
}

func TestCreateShownLate(t *testing.T) {
	test := newSyncTest(t)
	test.source.late = 9
	if id, err := test.syncer.Create(context.Background(), "/home/", dav.NewUID(), party()); err != nil || id == 0 {
		t.Errorf("id = %d, %v", id, err)
	}
	test.source.late = 0
	test.sync()
	if got := test.month("2026-12"); strings.Count(got, "Feest") != 1 {
		t.Errorf("December: %s", got)
	}
}

func TestCreateNeedsACalendar(t *testing.T) {
	test := newSyncTest(t)
	if _, err := test.syncer.Create(context.Background(), "/elders/", dav.NewUID(), party()); !errors.Is(err, dav.ErrNoEvents) {
		t.Errorf("error = %v", err)
	}
	if _, err := test.syncer.Create(context.Background(), "/home/", "../x", party()); !errors.Is(err, errUID) {
		t.Errorf("error = %v", err)
	}
}

func TestDeleteAndRestore(t *testing.T) {
	test := newSyncTest(t)
	if err := test.delete("/home/1.ics"); err != nil {
		t.Fatal(err)
	}
	versions := test.versions()
	if len(test.source.events) != 2 || strings.Contains(test.month("2026-12"), "Tandarts") || len(versions) != 1 || !versions[0].Deleted {
		t.Fatalf("not deleted: %s, versions %+v", test.month("2026-12"), versions)
	}
	for range 2 { // the second time it is there already
		if _, err := test.syncer.Restore(context.Background(), versions[0].ID); err != nil {
			t.Fatal(err)
		}
		if got := test.month("2026-12"); len(test.source.events) != 3 || strings.Count(got, "Tandarts") != 1 {
			t.Errorf("not restored: %s", got)
		}
	}
}

func TestDeleteLeavesSeriesAlone(t *testing.T) {
	test := newSyncTest(t)
	if err := test.delete("/home/2.ics"); !errors.Is(err, ical.ErrRepeats) {
		t.Errorf("error = %v", err)
	}
	if len(test.source.events) != 3 {
		t.Error("a series was deleted")
	}
}

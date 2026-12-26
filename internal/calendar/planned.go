package calendar

import (
	"context"
	"time"

	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

const plannedLayout = "2006-01-02"

// PlannedDay names one time of a series. It stays the same when that one is
// moved, or when all of them get another hour.
func (e Entry) PlannedDay() string { return e.Planned.Format(plannedLayout) }

// Planned returns the entry with this UID and PlannedDay, or
// store.ErrNotFound when the appointment is no longer there.
func Planned(ctx context.Context, st *store.Store, uid, day string) (Entry, error) {
	date, err := time.ParseInLocation(plannedLayout, day, time.Local)
	if err != nil || uid == "" {
		return Entry{}, store.ErrNotFound
	}
	events, err := st.EventsMentioning(ctx, uid)
	if err != nil {
		return Entry{}, err
	}
	reader := ical.NewReader(time.Local)
	for _, event := range events {
		// One that cannot be read is not in the calendar either; the sync logs it.
		occurrence, ok, _ := reader.PlannedOn(event.ICS, uid, date)
		if ok {
			return Entry{occurrence, event.Calendar, event.ID}, nil
		}
	}
	return Entry{}, store.ErrNotFound
}

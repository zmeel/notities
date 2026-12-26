// Package calendar copies the appointments of a CalDAV server, says what
// there is to do in a month, and writes changes to the server.
package calendar

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

const (
	topicName    = "Kalender"
	settingTopic = "calendar_topic" // the id of the topic with the months
	interval     = 15 * time.Minute
	batchSize    = 50 // appointments per request
)

// Source is the server with the calendars; dav.Client is one.
type Source interface {
	Calendars(ctx context.Context) ([]dav.Calendar, error)
	ETags(ctx context.Context, calendar string) (map[string]string, error)
	Events(ctx context.Context, calendar string, hrefs []string) ([]dav.Item, error)
	Create(ctx context.Context, href, data string) error
	Replace(ctx context.Context, href, etag, data string) error
	Delete(ctx context.Context, href, etag string) error
}

// Status is how the last sync went.
type Status struct {
	TopicID int64     // the topic with the months; 0 before the first sync
	Last    time.Time // the last sync that worked; zero when none did
	Err     error     // why the latest one failed; nil when it worked
}

// Syncer copies the appointments of a server, and writes changes to it.
type Syncer struct {
	store  *store.Store
	source Source
	now    func() time.Time
	pause  time.Duration // between attempts to read a change back

	running sync.Mutex // one sync or change at a time
	lock    sync.Mutex // guards status
	status  Status
}

// NewSyncer prepares a sync from source to st.
func NewSyncer(st *store.Store, source Source) *Syncer {
	return &Syncer{store: st, source: source, now: time.Now, pause: dav.ReadBackPause}
}

// Status returns how the last sync went.
func (s *Syncer) Status() Status {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.status
}

// Run syncs now and then every interval, until ctx ends. After a refused
// password it only looks after the months, and waits for a sync by hand: a
// NAS blocks an address that keeps trying.
func (s *Syncer) Run(ctx context.Context) {
	for {
		var err error
		if errors.Is(s.Status().Err, dav.ErrLogin) {
			err = s.months(ctx)
		} else {
			err = s.Sync(ctx)
		}
		if err != nil && ctx.Err() == nil {
			slog.Error("sync the calendar", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Sync copies what changed on the server since the last time.
func (s *Syncer) Sync(ctx context.Context) error {
	s.running.Lock()
	defer s.running.Unlock()
	err := s.months(ctx)
	if err == nil {
		err = s.copyChanges(ctx)
	}
	s.lock.Lock()
	defer s.lock.Unlock()
	s.status.Err = err
	if err == nil {
		s.status.Last = s.now()
	}
	return err
}

// months makes sure that this month and the next have a note.
func (s *Syncer) months(ctx context.Context) error {
	topicID, err := Topic(ctx, s.store)
	if err != nil {
		return err
	}
	s.lock.Lock()
	s.status.TopicID = topicID // now, because the server can take long to answer
	s.lock.Unlock()
	month := MonthOf(s.now())
	for _, m := range []Month{month, month.Add(1)} {
		if _, err := s.store.EnsureMonth(ctx, topicID, m.String(), m.Title()); err != nil {
			return err
		}
	}
	return nil
}

// Topic returns the topic with the notes of months, and makes it when it is
// not there.
func Topic(ctx context.Context, st *store.Store) (int64, error) {
	return st.OwnTopic(ctx, topicName, settingTopic, store.KindMonth)
}

// copyChanges fetches the appointments that are new or changed, and drops
// those that are no longer on the server.
func (s *Syncer) copyChanges(ctx context.Context) error {
	calendars, err := s.calendars(ctx)
	if err != nil {
		return err
	}
	known, err := s.store.EventETags(ctx)
	if err != nil {
		return err
	}
	present := map[string]string{}
	for _, calendar := range calendars {
		if err := s.copyCalendar(ctx, calendar.Href, known, present); err != nil {
			return err
		}
	}
	return s.store.DropEvents(ctx, missing(known, present))
}

func (s *Syncer) calendars(ctx context.Context) ([]dav.Calendar, error) {
	found, err := s.source.Calendars(ctx)
	if err != nil {
		return nil, err
	}
	calendars := make([]store.Calendar, len(found))
	for i, c := range found {
		calendars[i] = store.Calendar{Href: c.Href, Name: c.Name, Color: c.Color}
	}
	return found, s.store.SaveCalendars(ctx, calendars)
}

// copyCalendar saves the changed appointments of one calendar, and adds all
// it has to present.
func (s *Syncer) copyCalendar(ctx context.Context, calendar string, known, present map[string]string) error {
	tags, err := s.source.ETags(ctx, calendar)
	if err != nil {
		return err
	}
	maps.Copy(present, tags)
	return s.copyEvents(ctx, calendar, changedIn(tags, known), tags)
}

// changedIn lists the appointments with another ETag than is known.
func changedIn(tags, known map[string]string) []string {
	var changed []string
	for href, tag := range tags {
		if known[href] != tag {
			changed = append(changed, href)
		}
	}
	slices.Sort(changed)
	return changed
}

func (s *Syncer) copyEvents(ctx context.Context, calendar string, hrefs []string, tags map[string]string) error {
	for batch := range slices.Chunk(hrefs, batchSize) {
		items, err := s.source.Events(ctx, calendar, batch)
		if err != nil {
			return err
		}
		if err := s.store.SaveEvents(ctx, calendar, readEvents(items, tags)); err != nil {
			return err
		}
	}
	return nil
}

// readEvents turns what the server sent into what the database keeps. Tasks
// and texts that cannot be read are kept too, as something that is long over:
// otherwise every sync would fetch them again.
func readEvents(items []dav.Item, tags map[string]string) []store.CalendarEvent {
	reader := ical.NewReader(time.Local)
	events := make([]store.CalendarEvent, len(items))
	for i, item := range items {
		summary, ok, err := reader.Summary(item.Data)
		if err != nil {
			// Without its address or text: a log is no place for appointments.
			slog.Warn("skip an appointment that cannot be read", "error", err)
		}
		if !ok {
			summary = ical.Summary{First: time.Unix(0, 0), Last: time.Unix(0, 0)}
		}
		events[i] = store.CalendarEvent{Href: item.Href, ETag: tags[item.Href], ICS: ical.WithoutFiles(item.Data),
			Search: summary.Search, First: summary.First, Last: summary.Last}
	}
	return events
}

// missing lists the appointments that are known but not on the server.
func missing(known, present map[string]string) []string {
	var hrefs []string
	for href := range known {
		if _, ok := present[href]; !ok {
			hrefs = append(hrefs, href)
		}
	}
	return hrefs
}

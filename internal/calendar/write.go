package calendar

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

var (
	// ErrExists says that a form for a new appointment was sent before, with
	// something else in it.
	ErrExists = errors.New("this appointment was already made, with other details")
	// ErrNotCopied says that a change is on the server, but not saved here.
	ErrNotCopied = errors.New("the change is on the server, but could not be saved here")

	errUID    = errors.New("the id of the new appointment is not a UUID")
	errUnread = errors.New("the server has this appointment, but does not send it")
)

// Fingerprint recognises an appointment, to see whether it changed since a
// form was made. Attachments do not count: they are not in the database.
func Fingerprint(data string) string {
	plain := strings.TrimSpace(strings.ReplaceAll(ical.WithoutFiles(data), "\r\n", "\n"))
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// Save writes the form to the server. The form was made from the appointment
// with this fingerprint; when it has changed since, nothing is written, the
// newest details are saved here and the error is dav.ErrChanged.
func (s *Syncer) Save(ctx context.Context, id int64, fingerprint string, form ical.Form) error {
	s.running.Lock()
	defer s.running.Unlock()
	event, current, err := s.unchanged(ctx, id, fingerprint)
	if err != nil {
		return err
	}
	changed, err := ical.NewReader(time.Local).Edit(current.Data, form, s.now())
	if err != nil || changed == current.Data {
		return err
	}
	return s.replace(ctx, event.Calendar.Href, current, changed)
}

// unchanged returns an appointment as it is on the server right now, if it
// still has this fingerprint. Otherwise it saves the newest details here.
func (s *Syncer) unchanged(ctx context.Context, id int64, fingerprint string) (store.CalendarEvent, dav.Item, error) {
	event, current, err := s.current(ctx, id)
	if err == nil && Fingerprint(current.Data) != fingerprint {
		err = errors.Join(dav.ErrChanged, s.save(ctx, event.Calendar.Href, current))
	}
	return event, current, err
}

// current returns an appointment as it is on the server right now.
func (s *Syncer) current(ctx context.Context, id int64) (store.CalendarEvent, dav.Item, error) {
	event, err := s.store.Event(ctx, id)
	if err != nil {
		return event, dav.Item{}, err
	}
	item, err := s.read(ctx, event.Calendar.Href, event.Href)
	if errors.Is(err, dav.ErrGone) {
		err = errors.Join(err, s.store.DropEvents(ctx, []string{event.Href}))
	}
	return event, item, err
}

// read returns one appointment from the server, or dav.ErrGone. Servers
// differ in how they answer about one that is not there, so after an error
// the list of the calendar decides.
func (s *Syncer) read(ctx context.Context, calendar, href string) (dav.Item, error) {
	items, err := s.source.Events(ctx, calendar, []string{href})
	if err == nil && len(items) == 1 {
		return items[0], nil
	}
	tags, tagsErr := s.source.ETags(ctx, calendar)
	if tagsErr != nil {
		return dav.Item{}, tagsErr
	}
	if _, there := tags[href]; there {
		return dav.Item{}, errors.Join(errUnread, err)
	}
	return dav.Item{}, dav.ErrGone
}

// save copies one appointment as the server has it.
func (s *Syncer) save(ctx context.Context, calendar string, item dav.Item) error {
	return s.store.SaveEvents(ctx, calendar, readEvents([]dav.Item{item}, map[string]string{item.Href: item.ETag}))
}

// keeping stores how an appointment is, and then changes it on the server.
// When that fails there is nothing to undo, so the version goes again.
func (s *Syncer) keeping(ctx context.Context, calendar string, current dav.Item, deleted bool, change func() error) error {
	version := store.EventVersion{Calendar: calendar, Href: current.Href, ICS: current.Data, Deleted: deleted}
	id, err := s.store.KeepEventVersion(ctx, version)
	if err != nil {
		return err
	}
	err = change()
	if refused(err) {
		if dropErr := s.store.DropEventVersion(ctx, id); dropErr != nil {
			slog.Warn("drop a version that is not needed", "error", dropErr)
		}
	}
	return err
}

// refused reports whether the server certainly did not make the change.
// After a lost connection for example, it may have.
func refused(err error) bool {
	return errors.Is(err, dav.ErrChanged) || errors.Is(err, dav.ErrGone) || errors.Is(err, dav.ErrReadOnly) || errors.Is(err, dav.ErrLogin)
}

// replace writes a changed appointment.
func (s *Syncer) replace(ctx context.Context, calendar string, current dav.Item, changed string) error {
	err := s.keeping(ctx, calendar, current, false, func() error {
		return s.source.Replace(ctx, current.Href, current.ETag, changed)
	})
	if err != nil {
		return err
	}
	return s.readBack(ctx, calendar, dav.Item{Href: current.Href, Data: changed}, current.ETag)
}

// readBack saves an appointment as the server has it after a change.
func (s *Syncer) readBack(ctx context.Context, calendar string, sent dav.Item, old string) error {
	item := dav.ReadBack(sent, old, s.pause, func() ([]dav.Item, error) {
		return s.source.Events(ctx, calendar, []string{sent.Href})
	})
	if err := s.save(ctx, calendar, item); err != nil {
		return errors.Join(ErrNotCopied, err)
	}
	return nil
}

// Create adds an appointment to a calendar and returns its id. The uid, made
// with dav.NewUID, belongs to the form: sending the same form again never
// makes a second one, not even in another calendar. When it has other
// details by then, nothing is written, and the error is ErrExists next to
// the id of the first.
func (s *Syncer) Create(ctx context.Context, calendar, uid string, form ical.Form) (int64, error) {
	s.running.Lock()
	defer s.running.Unlock()
	data, err := ical.NewReader(time.Local).New(uid, form, s.now())
	if err != nil {
		return 0, err
	}
	first, err := s.existing(ctx, calendar, uid)
	if err == nil && (first.Calendar.Href != calendar || !sameForm(first.ICS, data)) {
		err = ErrExists
	}
	if !errors.Is(err, store.ErrNotFound) {
		return first.ID, err
	}
	return s.create(ctx, calendar, dav.Item{Href: calendar + uid + ".ics", Data: data})
}

// existing returns the appointment with this uid, or store.ErrNotFound: from
// the calendar itself on the server, and from the others as they were at the
// last sync.
func (s *Syncer) existing(ctx context.Context, calendar, uid string) (store.CalendarEvent, error) {
	calendars, err := s.places(ctx, calendar, uid)
	if err != nil {
		return store.CalendarEvent{}, err
	}
	item, err := s.read(ctx, calendar, calendar+uid+".ics")
	if err == nil {
		err = s.save(ctx, calendar, item)
	}
	if err != nil && !errors.Is(err, dav.ErrGone) {
		return store.CalendarEvent{}, err
	}
	for _, c := range calendars {
		event, err := s.store.EventByHref(ctx, c.Href+uid+".ics")
		if !errors.Is(err, store.ErrNotFound) {
			return event, err
		}
	}
	return store.CalendarEvent{}, store.ErrNotFound
}

// places returns the calendars, after making sure that a new appointment ends
// up in one of them.
func (s *Syncer) places(ctx context.Context, calendar, uid string) ([]store.Calendar, error) {
	if !dav.IsUID(uid) {
		return nil, errUID
	}
	calendars, err := s.store.Calendars(ctx)
	if err == nil && !slices.ContainsFunc(calendars, func(c store.Calendar) bool { return c.Href == calendar }) {
		err = dav.ErrNoEvents
	}
	return calendars, err
}

func sameForm(a, b string) bool {
	reader := ical.NewReader(time.Local)
	formA, errA := reader.FormOf(a)
	formB, errB := reader.FormOf(b)
	return errA == nil && errB == nil && formA == formB
}

// create writes a new appointment, saves it here and returns its id.
func (s *Syncer) create(ctx context.Context, calendar string, item dav.Item) (int64, error) {
	err := s.source.Create(ctx, item.Href, item.Data)
	if errors.Is(err, dav.ErrChanged) {
		return 0, ErrNotCopied // the address is taken, though the server did not say so before
	}
	if err == nil {
		err = s.readBack(ctx, calendar, item, "")
	}
	if err != nil {
		return 0, err
	}
	event, err := s.store.EventByHref(ctx, item.Href)
	return event.ID, err
}

// Delete removes an appointment from the server, provided it still is the one
// with this fingerprint. How it was is kept, so this can be undone.
func (s *Syncer) Delete(ctx context.Context, id int64, fingerprint string) error {
	s.running.Lock()
	defer s.running.Unlock()
	event, current, err := s.unchanged(ctx, id, fingerprint)
	if err != nil {
		return err
	}
	if err := s.delete(ctx, event.Calendar.Href, current); err != nil {
		return err
	}
	if err := s.store.DropEvents(ctx, []string{event.Href}); err != nil {
		return errors.Join(ErrNotCopied, err)
	}
	return nil
}

// delete leaves one that repeats, or has guests, alone.
func (s *Syncer) delete(ctx context.Context, calendar string, current dav.Item) error {
	if _, err := ical.NewReader(time.Local).FormOf(current.Data); err != nil {
		return errors.Join(err, s.save(ctx, calendar, current))
	}
	return s.keeping(ctx, calendar, current, true, func() error {
		return s.source.Delete(ctx, current.Href, current.ETag)
	})
}

// Restore puts an earlier version of an appointment back on the server, also
// when it was deleted there. How it is now is kept as a version too. It
// returns the id of the appointment.
func (s *Syncer) Restore(ctx context.Context, versionID int64) (int64, error) {
	s.running.Lock()
	defer s.running.Unlock()
	version, err := s.store.EventVersion(ctx, versionID)
	if err != nil {
		return 0, err
	}
	return s.putBack(ctx, version)
}

func (s *Syncer) putBack(ctx context.Context, version store.EventVersion) (int64, error) {
	current, err := s.read(ctx, version.Calendar, version.Href)
	data := ical.Renew(version.ICS, current.Data, s.now())
	if errors.Is(err, dav.ErrGone) {
		return s.create(ctx, version.Calendar, dav.Item{Href: version.Href, Data: data})
	}
	if err == nil {
		err = s.replace(ctx, version.Calendar, current, data)
	}
	if err != nil {
		return 0, err
	}
	event, err := s.store.EventByHref(ctx, version.Href)
	return event.ID, err
}

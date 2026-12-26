package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Calendar is a calendar on the server.
type Calendar struct {
	ID    int64
	Href  string // the address on the server
	Name  string
	Color string
}

// CalendarEvent is an appointment as the server has it. One that repeats is
// one event.
type CalendarEvent struct {
	ID       int64
	Calendar Calendar
	Href     string
	ETag     string // changes with every change on the server
	ICS      string
	Search   string    // all there is to search in
	First    time.Time // when it starts for the first time
	Last     time.Time // when it ends for the last time; zero: it goes on
}

// SaveCalendars makes these the calendars, with their names and colours. One
// that is no longer there goes with its appointments.
func (s *Store) SaveCalendars(ctx context.Context, calendars []Calendar) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		hrefs := make([]any, len(calendars))
		for i, c := range calendars {
			hrefs[i] = c.Href
			const save = `INSERT INTO calendars (href, name, color) VALUES (?, ?, ?)
				ON CONFLICT (href) DO UPDATE SET name = excluded.name, color = excluded.color`
			if _, err := tx.ExecContext(ctx, save, c.Href, c.Name, c.Color); err != nil {
				return fmt.Errorf("save a calendar: %w", err)
			}
		}
		drop := `DELETE FROM calendars WHERE href NOT IN (` + placeholders(len(hrefs)) + `)`
		if _, err := tx.ExecContext(ctx, drop, hrefs...); err != nil {
			return fmt.Errorf("drop old calendars: %w", err)
		}
		return nil
	})
}

// EventETags returns the ETag of every appointment by its address on the
// server.
func (s *Store) EventETags(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT href, etag FROM calendar_events`)
	if err != nil {
		return nil, fmt.Errorf("list appointments: %w", err)
	}
	defer rows.Close()
	tags := map[string]string{}
	for rows.Next() {
		var href, tag string
		if err := rows.Scan(&href, &tag); err != nil {
			return nil, fmt.Errorf("scan appointment: %w", err)
		}
		tags[href] = tag
	}
	return tags, rows.Err()
}

// SaveEvents stores appointments as they are on the server now, in the
// calendar with the given address.
func (s *Store) SaveEvents(ctx context.Context, calendar string, events []CalendarEvent) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		const save = `INSERT INTO calendar_events (calendar_id, href, etag, ics, search, first_at, last_at)
			VALUES ((SELECT id FROM calendars WHERE href = ?), ?, ?, ?, ?, ?, ?)
			ON CONFLICT (href) DO UPDATE SET calendar_id = excluded.calendar_id, etag = excluded.etag, ics = excluded.ics,
				search = excluded.search, first_at = excluded.first_at, last_at = excluded.last_at`
		for _, e := range events {
			last := sql.NullInt64{Int64: e.Last.Unix(), Valid: !e.Last.IsZero()}
			if _, err := tx.ExecContext(ctx, save, calendar, e.Href, e.ETag, e.ICS, e.Search, e.First.Unix(), last); err != nil {
				return fmt.Errorf("save an appointment: %w", err)
			}
		}
		return nil
	})
}

// DropEvents removes appointments that are no longer on the server.
func (s *Store) DropEvents(ctx context.Context, hrefs []string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		for _, href := range hrefs {
			if _, err := tx.ExecContext(ctx, `DELETE FROM calendar_events WHERE href = ?`, href); err != nil {
				return fmt.Errorf("drop an appointment: %w", err)
			}
		}
		return nil
	})
}

const eventQuery = `SELECT e.id, calendars.id, calendars.href, calendars.name, calendars.color,
	e.href, e.etag, e.ics, e.search, e.first_at, COALESCE(e.last_at, 0)
	FROM calendar_events AS e JOIN calendars ON calendars.id = e.calendar_id `

// EventsBetween returns the appointments that can take place between two
// times. For one that repeats, that still has to be worked out.
func (s *Store) EventsBetween(ctx context.Context, from, to time.Time) ([]CalendarEvent, error) {
	return s.events(ctx, eventQuery+`WHERE e.first_at < ? AND (e.last_at IS NULL OR e.last_at >= ?)`, to.Unix(), from.Unix())
}

// SearchEvents finds appointments with every word of the query, the best
// matches first.
func (s *Store) SearchEvents(ctx context.Context, query string, limit int) ([]CalendarEvent, error) {
	match := matchExpression(query)
	if match == "" {
		return nil, nil
	}
	return s.events(ctx, eventQuery+`JOIN calendar_fts ON calendar_fts.rowid = e.id
		WHERE calendar_fts MATCH ? ORDER BY bm25(calendar_fts), e.first_at DESC LIMIT ?`, match, limit)
}

// Event returns one appointment, or ErrNotFound.
func (s *Store) Event(ctx context.Context, id int64) (CalendarEvent, error) {
	return first(s.events(ctx, eventQuery+`WHERE e.id = ?`, id))
}

// EventByHref returns the appointment at an address on the server, or
// ErrNotFound.
func (s *Store) EventByHref(ctx context.Context, href string) (CalendarEvent, error) {
	return first(s.events(ctx, eventQuery+`WHERE e.href = ?`, href))
}

func first(events []CalendarEvent, err error) (CalendarEvent, error) {
	if err == nil && len(events) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return CalendarEvent{}, err
	}
	return events[0], nil
}

func (s *Store) events(ctx context.Context, query string, args ...any) ([]CalendarEvent, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("load appointments: %w", err)
	}
	defer rows.Close()
	var events []CalendarEvent
	for rows.Next() {
		var e CalendarEvent
		var first, last int64
		c := &e.Calendar
		if err := rows.Scan(&e.ID, &c.ID, &c.Href, &c.Name, &c.Color, &e.Href, &e.ETag, &e.ICS, &e.Search, &first, &last); err != nil {
			return nil, fmt.Errorf("scan appointment: %w", err)
		}
		e.First, e.Last = unix(first), unix(last)
		events = append(events, e)
	}
	return events, rows.Err()
}

// Calendars returns the calendars by name.
func (s *Store) Calendars(ctx context.Context) ([]Calendar, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, href, name, color FROM calendars ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, fmt.Errorf("list calendars: %w", err)
	}
	defer rows.Close()
	var calendars []Calendar
	for rows.Next() {
		var c Calendar
		if err := rows.Scan(&c.ID, &c.Href, &c.Name, &c.Color); err != nil {
			return nil, fmt.Errorf("scan calendar: %w", err)
		}
		calendars = append(calendars, c)
	}
	return calendars, rows.Err()
}

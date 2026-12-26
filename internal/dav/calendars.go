package dav

import (
	"context"
	"slices"
	"strings"
)

// Calendar is a calendar with appointments.
type Calendar struct {
	Href  string
	Name  string // can be empty
	Color string // such as "#2f5bd3"; can be empty
}

// Calendars finds the calendars at the address of the client: that address
// itself, or the ones below it or below the user's account.
func (c *Client) Calendars(ctx context.Context) ([]Calendar, error) {
	places, err := c.find(ctx, collection{
		is:   prop.hasEvents,
		home: func(p prop) string { return p.CalendarHome.Href },
		none: ErrNoEvents,
	})
	var calendars []Calendar
	for _, found := range places {
		calendars = append(calendars, Calendar{found.href, found.prop.Name, strings.TrimSpace(found.prop.CalendarColor)})
	}
	return calendars, err
}

// hasEvents reports whether this is a calendar for appointments, and not one
// for tasks only. A server that does not say what is in it gets the benefit
// of the doubt.
func (p prop) hasEvents() bool {
	list := p.Components.List
	return p.Type.Calendar != nil && (len(list) == 0 ||
		slices.ContainsFunc(list, func(c component) bool { return strings.EqualFold(c.Name, "VEVENT") }))
}

// Events returns the appointments at the given addresses in a calendar. One
// that was removed in the meantime is left out.
func (c *Client) Events(ctx context.Context, calendar string, hrefs []string) ([]Item, error) {
	return c.items(ctx, calendar, hrefs, "cal:calendar-multiget", "cal:calendar-data", func(p prop) string { return p.CalendarData })
}

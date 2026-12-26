package dav

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"path"
	"strings"
	"time"
)

// Probe finds out how a server handles changes in a calendar: it makes a
// made-up appointment in 2035, changes it in a few ways, reports what the
// server did, and deletes what it made. It never touches or reports other
// appointments. This is temporary, until editing is built.
type Probe struct {
	Client *Client
	Out    io.Writer
	Wait   time.Duration // between a change and looking what it did

	calendar string
	marker   string            // in the title of every appointment it makes
	before   map[string]string // the appointments that were there: never touched
	asked    string            // the appointment, where it was sent to
	href     string            // the appointment, where the server says it is
	edited   bool              // the changes were tried in one calendar already
}

// Run does the whole probe: it makes an appointment in every calendar, and
// changes the one in the first calendar that takes it.
func (p *Probe) Run(ctx context.Context) error {
	p.marker = "Notities Proef " + rand.Text()[:8]
	calendars, err := p.Client.Calendars(ctx)
	if err != nil {
		return err
	}
	for i, calendar := range calendars {
		p.calendar = calendar.Href
		if p.before, err = p.Client.ETags(ctx, calendar.Href); err != nil {
			return err
		}
		p.say("\n== Kalender %d: %q, %d afspraken", i+1, calendar.Name, len(p.before))
		if err := p.tryCalendar(ctx); err != nil {
			return err
		}
	}
	return nil
}

func (p *Probe) say(format string, args ...any) { fmt.Fprintf(p.Out, format+"\n", args...) }

const probeEvent = `BEGIN:VCALENDAR
VERSION:2.0
PRODID:-//Notities//NL
BEGIN:VTIMEZONE
TZID:Europe/Amsterdam
BEGIN:DAYLIGHT
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
TZNAME:CEST
DTSTART:19700329T020000
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
BEGIN:STANDARD
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
TZNAME:CET
DTSTART:19701025T030000
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
END:VTIMEZONE
BEGIN:VEVENT
UID:%s
DTSTAMP:20260101T000000Z
DTSTART;TZID=Europe/Amsterdam:20350109T100000
DTEND;TZID=Europe/Amsterdam:20350109T103000
SUMMARY:%s
LOCATION:Dorpsstraat 1\, Voorbeeld
DESCRIPTION:versie 0
X-NOTITIES-PROEF:blijft dit staan
END:VEVENT
END:VCALENDAR
`

func (p *Probe) tryCalendar(ctx context.Context) error {
	uid := strings.ToLower(rand.Text())
	p.asked = p.calendar + uid + ".ics"
	defer p.cleanUp(context.WithoutCancel(ctx))
	added, err := p.put(ctx, "0 maken", p.asked, map[string]string{"If-None-Match": "*"}, fmt.Sprintf(probeEvent, uid, p.marker))
	if err != nil {
		return err
	}
	if len(added) == 0 {
		p.say("De nieuwe afspraak staat niet in deze kalender.")
		return nil
	}
	p.href = added[0].Href
	p.say("Zelfde adres als gevraagd: %t, zelfde UID: %t", p.href == p.asked, field(added[0].Data, "UID") == uid)
	if !p.edited {
		p.edited = true
		err = p.edits(ctx, added[0])
	}
	return err
}

// field returns the value of the first line with this name in the VEVENT.
func field(data, name string) string {
	_, event, _ := strings.Cut(data, "BEGIN:VEVENT")
	for line := range strings.Lines(event) {
		start, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		if start, _, _ = strings.Cut(start, ";"); strings.EqualFold(start, name) {
			return value
		}
	}
	return "-"
}

// edits changes the appointment in several ways. first is how it was at the
// start; its ETag is out of date after the first change.
func (p *Probe) edits(ctx context.Context, first Item) error {
	p.say("Zo geeft de server de afspraak terug:\n%s", strings.TrimSpace(first.Data))
	steps := []struct{ name, data, etag string }{
		{"1 zoals Notities het gaat doen", first.Data, "now"},
		{"2 met een oude versie (hoort geweigerd te worden)", first.Data, first.ETag},
		{"3 zonder versie", first.Data, ""},
		{"4 een hele dag", wholeDay(first.Data), "now"},
	}
	for _, step := range steps {
		if err := p.edit(ctx, step.name, step.data, step.etag); err != nil {
			return err
		}
	}
	err := p.Client.Delete(ctx, p.href, first.ETag)
	p.say("5 verwijderen met een oude versie (hoort geweigerd te worden): %v", err)
	return nil
}

func wholeDay(data string) string {
	return strings.NewReplacer("DTSTART"+after(data, "DTSTART"), "DTSTART;VALUE=DATE:20350109",
		"DTEND"+after(data, "DTEND"), "DTEND;VALUE=DATE:20350110").Replace(data)
}

// after returns the rest of the line that starts with name, in the VEVENT.
func after(data, name string) string {
	_, event, _ := strings.Cut(data, "BEGIN:VEVENT")
	_, rest, _ := strings.Cut(event, "\n"+name)
	line, _, _ := strings.Cut(rest, "\n")
	return strings.TrimSuffix(line, "\r")
}

func (p *Probe) edit(ctx context.Context, name, data, etag string) error {
	if etag == "now" {
		item, err := p.current(ctx)
		if err != nil {
			return err
		}
		etag = item.ETag
	}
	header := map[string]string{}
	if etag != "" {
		header["If-Match"] = etag
	}
	if _, err := p.put(ctx, name, p.href, header, strings.Replace(data, "versie 0", "versie "+name[:1], 1)); err != nil {
		return err
	}
	item, err := p.current(ctx)
	p.say("  daarna: %s, begin %s, ETag %s, X-regel %q, fout: %v", field(item.Data, "DESCRIPTION"),
		field(item.Data, "DTSTART"), item.ETag, field(item.Data, "X-NOTITIES-PROEF"), err)
	return nil
}

func (p *Probe) current(ctx context.Context) (Item, error) {
	items, err := p.Client.Events(ctx, p.calendar, []string{p.href})
	if err == nil && len(items) == 0 {
		err = ErrGone
	}
	if err != nil {
		return Item{}, err
	}
	return items[0], nil
}

// put sends the appointment and returns those that are new since then.
func (p *Probe) put(ctx context.Context, name, href string, header map[string]string, data string) ([]Item, error) {
	old, err := p.Client.ETags(ctx, p.calendar)
	if err != nil {
		return nil, err
	}
	header["Content-Type"] = "text/calendar; charset=utf-8"
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n", "\n"), "\n", "\r\n")
	res, err := p.Client.do(ctx, http.MethodPut, href, header, data)
	if err != nil {
		return nil, err
	}
	_ = res.Body.Close()
	time.Sleep(p.Wait)
	added, removed, err := p.difference(ctx, old)
	p.say("%s: antwoord %s, ETag %q, Location %q; erbij: %d, weg: %d", name, res.Status,
		res.Header.Get("ETag"), path.Base(res.Header.Get("Location")), len(added), removed)
	return added, err
}

// difference compares the calendar with how it was: which appointments are
// new, and how many are gone.
func (p *Probe) difference(ctx context.Context, old map[string]string) ([]Item, int, error) {
	now, err := p.Client.ETags(ctx, p.calendar)
	if err != nil {
		return nil, 0, err
	}
	var fresh []string
	for href := range now {
		if _, ok := old[href]; !ok {
			fresh = append(fresh, href)
		}
	}
	removed := len(old) + len(fresh) - len(now)
	if len(fresh) == 0 {
		return nil, removed, nil
	}
	items, err := p.Client.Events(ctx, p.calendar, fresh)
	return items, removed, err
}

// cleanUp deletes what the probe made: only appointments that were not there
// before and have its marker in their text.
func (p *Probe) cleanUp(ctx context.Context) {
	made, _, err := p.difference(ctx, p.before)
	if err != nil {
		p.say("Opruimen lukt niet: %v. Verwijder zelf de afspraak %q op 9 januari 2035.", err, p.marker)
		return
	}
	for _, item := range made {
		if strings.Contains(item.Data, p.marker) {
			p.say("Opgeruimd, fout: %v", p.Client.Delete(ctx, item.Href, item.ETag))
		}
	}
	time.Sleep(p.Wait)
	left, removed, err := p.difference(ctx, p.before)
	p.say("Na afloop: %d erbij en %d weg vergeleken met het begin, fout: %v", len(left), removed, err)
}

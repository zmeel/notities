package dav

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"strings"
)

// Item is one contact or appointment as the server keeps it.
type Item struct {
	Href string // its address on the server
	ETag string // changes with every change
	Data string // the vCard, or the iCalendar text
}

// Book is an address book.
type Book struct {
	Href string
	Name string // can be empty
}

const (
	cardNamespace = "urn:ietf:params:xml:ns:carddav"
	calNamespace  = "urn:ietf:params:xml:ns:caldav"
)

type multistatus struct {
	Responses []response `xml:"DAV: response"`
}

type response struct {
	Href  string     `xml:"DAV: href"`
	Stats []propstat `xml:"DAV: propstat"`
}

type propstat struct {
	Status string `xml:"DAV: status"`
	Prop   prop   `xml:"DAV: prop"`
}

type prop struct {
	Type struct {
		Collection *struct{} `xml:"DAV: collection"`
		Book       *struct{} `xml:"urn:ietf:params:xml:ns:carddav addressbook"`
		Calendar   *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
	} `xml:"DAV: resourcetype"`
	Name      string `xml:"DAV: displayname"`
	Principal string `xml:"DAV: current-user-principal>href"`
	Home      home   `xml:"urn:ietf:params:xml:ns:carddav addressbook-home-set"`
	ETag      string `xml:"DAV: getetag"`
	Data      string `xml:"urn:ietf:params:xml:ns:carddav address-data"`

	CalendarHome  home       `xml:"urn:ietf:params:xml:ns:caldav calendar-home-set"`
	CalendarColor string     `xml:"http://apple.com/ns/ical/ calendar-color"`
	Components    components `xml:"urn:ietf:params:xml:ns:caldav supported-calendar-component-set"`
	CalendarData  string     `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
}

// components says what a calendar holds: VEVENT, or only VTODO for a list of
// tasks.
type components struct {
	List []component `xml:"urn:ietf:params:xml:ns:caldav comp"`
}

type component struct {
	Name string `xml:"name,attr"`
}

type home struct {
	Href string `xml:"DAV: href"`
}

// found returns the properties the server has; those it does not have come
// in a propstat of their own, with status 404.
func (r response) found() prop {
	for _, stat := range r.Stats {
		if strings.Contains(stat.Status, " 200") {
			return stat.Prop
		}
	}
	return prop{}
}

// placeProps are the properties that say what is at an address.
const placeProps = `<d:resourcetype/><d:displayname/><d:current-user-principal/><c:addressbook-home-set/>` +
	`<cal:calendar-home-set/><cal:supported-calendar-component-set/><a:calendar-color xmlns:a="http://apple.com/ns/ical/"/>`

// place is an address on the server, with what is there.
type place struct {
	href string
	prop prop
}

// collection is a kind of place to look for.
type collection struct {
	is   func(prop) bool
	home func(prop) string // the address below which an account keeps them
	none error             // when there are none
}

// AddressBooks finds the address books at the address of the client: that
// address itself, or the ones below it or below the user's account.
func (c *Client) AddressBooks(ctx context.Context) ([]Book, error) {
	places, err := c.find(ctx, collection{
		is:   func(p prop) bool { return p.Type.Book != nil },
		home: func(p prop) string { return p.Home.Href },
		none: ErrNoBooks,
	})
	var books []Book
	for _, found := range places {
		books = append(books, Book{found.href, found.prop.Name})
	}
	return books, err
}

func (c *Client) find(ctx context.Context, kind collection) ([]place, error) {
	here, err := c.lookAt(ctx, c.base.String())
	if err != nil {
		return nil, err
	}
	if kind.is(here) {
		return []place{{c.base.EscapedPath(), here}}, nil
	}
	if places, err := c.below(ctx, c.base.String(), kind); err == nil && len(places) > 0 {
		return places, nil
	}
	if kind.home(here) == "" && here.Principal != "" {
		if here, err = c.lookAt(ctx, here.Principal); err != nil {
			return nil, err
		}
	}
	places, err := c.below(ctx, cmp.Or(kind.home(here), c.base.String()), kind)
	return places, orNone(err, places, kind.none)
}

// orNone turns finding nothing into an error.
func orNone(err error, places []place, none error) error {
	if err == nil && len(places) == 0 {
		return none
	}
	return err
}

// lookAt returns what the server says about one address.
func (c *Client) lookAt(ctx context.Context, href string) (prop, error) {
	responses, err := c.propfind(ctx, href, "0", placeProps)
	if err != nil {
		return prop{}, err
	}
	if len(responses) == 0 {
		return prop{}, errors.New("the server says nothing about this address")
	}
	return responses[0].found(), nil
}

// below lists the places of this kind directly below an address.
func (c *Client) below(ctx context.Context, href string, kind collection) ([]place, error) {
	responses, err := c.propfind(ctx, href, "1", placeProps)
	var places []place
	for _, r := range responses {
		if found := r.found(); kind.is(found) {
			places = append(places, place{r.Href, found})
		}
	}
	return places, err
}

// ETags returns the address and ETag of everything in an address book or
// calendar.
func (c *Client) ETags(ctx context.Context, book string) (map[string]string, error) {
	responses, err := c.propfind(ctx, book, "1", `<d:resourcetype/><d:getetag/>`)
	if err != nil {
		return nil, err
	}
	tags := make(map[string]string, len(responses))
	for _, r := range responses {
		found := r.found()
		if found.Type.Collection == nil && found.ETag != "" && !strings.HasSuffix(r.Href, "/") {
			tags[r.Href] = found.ETag
		}
	}
	return tags, nil
}

// Cards returns the contacts at the given addresses in a book. A contact
// that was removed in the meantime is left out.
func (c *Client) Cards(ctx context.Context, book string, hrefs []string) ([]Item, error) {
	return c.items(ctx, book, hrefs, "c:addressbook-multiget", "c:address-data", func(p prop) string { return p.Data })
}

// items asks for the data at a number of addresses at once.
func (c *Client) items(ctx context.Context, in string, hrefs []string, question, data string, read func(prop) string) ([]Item, error) {
	asked := make(map[string]string, len(hrefs)) // the address as first given, by its plain path
	for _, href := range hrefs {
		asked[plainPath(href)] = href
	}
	responses, err := c.send(ctx, "REPORT", in, "1", multiget(question, data, hrefs))
	var items []Item
	for _, r := range responses {
		found := r.found()
		if href, ok := asked[plainPath(r.Href)]; ok && read(found) != "" {
			items = append(items, Item{Href: href, ETag: found.ETag, Data: read(found)})
		}
	}
	return items, err
}

func multiget(question, data string, hrefs []string) string {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="utf-8"?><` + question + ` xmlns:d="DAV:" xmlns:c="` + cardNamespace +
		`" xmlns:cal="` + calNamespace + `"><d:prop><d:getetag/><` + data + `/></d:prop>`)
	for _, href := range hrefs {
		body.WriteString("<d:href>")
		_ = xml.EscapeText(&body, []byte(href)) // a strings.Builder does not fail
		body.WriteString("</d:href>")
	}
	body.WriteString("</" + question + ">")
	return body.String()
}

// plainPath makes addresses comparable: a server may write the same one as
// "/a%40b" and "/a@b".
func plainPath(href string) string {
	parsed, err := url.Parse(href)
	if err != nil {
		return href
	}
	return parsed.Path
}

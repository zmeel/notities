package carddav

import (
	"context"
	"encoding/xml"
	"errors"
	"net/url"
	"strings"
)

// Card is one contact as the server keeps it.
type Card struct {
	Href string // the address of the contact on the server
	ETag string // changes with every change of the contact
	Data string // the vCard
}

// Book is an address book.
type Book struct {
	Href string
	Name string // can be empty
}

const cardNamespace = "urn:ietf:params:xml:ns:carddav"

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
	} `xml:"DAV: resourcetype"`
	Name      string `xml:"DAV: displayname"`
	Principal string `xml:"DAV: current-user-principal>href"`
	Home      home   `xml:"urn:ietf:params:xml:ns:carddav addressbook-home-set"`
	ETag      string `xml:"DAV: getetag"`
	Data      string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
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

const placeProps = `<d:resourcetype/><d:displayname/><d:current-user-principal/><c:addressbook-home-set/>`

// AddressBooks finds the address books at the address of the client: that
// address itself, or the ones below it or below the user's account.
func (c *Client) AddressBooks(ctx context.Context) ([]Book, error) {
	place, err := c.place(ctx, c.base.String())
	if err != nil {
		return nil, err
	}
	if place.Type.Book != nil {
		return []Book{{c.base.EscapedPath(), place.Name}}, nil
	}
	if place.Home.Href == "" && place.Principal != "" {
		if books, err := c.booksIn(ctx, c.base.String()); err == nil && len(books) > 0 {
			return books, nil
		}
		if place, err = c.place(ctx, place.Principal); err != nil {
			return nil, err
		}
	}
	return c.booksBelow(ctx, place)
}

// booksBelow lists the books in the home of an account, or else those
// directly below the address of the client.
func (c *Client) booksBelow(ctx context.Context, place prop) ([]Book, error) {
	home := place.Home.Href
	if home == "" {
		home = c.base.String()
	}
	books, err := c.booksIn(ctx, home)
	if err == nil && len(books) == 0 {
		return nil, ErrNoBooks
	}
	return books, err
}

// place returns what the server says about one address.
func (c *Client) place(ctx context.Context, href string) (prop, error) {
	responses, err := c.propfind(ctx, href, "0", placeProps)
	if err != nil {
		return prop{}, err
	}
	if len(responses) == 0 {
		return prop{}, errors.New("the server says nothing about this address")
	}
	return responses[0].found(), nil
}

func (c *Client) booksIn(ctx context.Context, href string) ([]Book, error) {
	responses, err := c.propfind(ctx, href, "1", `<d:resourcetype/><d:displayname/>`)
	var books []Book
	for _, r := range responses {
		if found := r.found(); found.Type.Book != nil {
			books = append(books, Book{r.Href, found.Name})
		}
	}
	return books, err
}

// ETags returns the address and ETag of every contact in a book.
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
func (c *Client) Cards(ctx context.Context, book string, hrefs []string) ([]Card, error) {
	asked := make(map[string]string, len(hrefs)) // the address as first given, by its plain path
	for _, href := range hrefs {
		asked[plainPath(href)] = href
	}
	responses, err := c.send(ctx, "REPORT", book, "1", multiget(hrefs))
	return cardsFrom(responses, asked), err
}

// multiget is the question for a number of contacts at once.
func multiget(hrefs []string) string {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0" encoding="utf-8"?><c:addressbook-multiget xmlns:d="DAV:" xmlns:c="` +
		cardNamespace + `"><d:prop><d:getetag/><c:address-data/></d:prop>`)
	for _, href := range hrefs {
		body.WriteString("<d:href>")
		_ = xml.EscapeText(&body, []byte(href)) // a strings.Builder does not fail
		body.WriteString("</d:href>")
	}
	body.WriteString("</c:addressbook-multiget>")
	return body.String()
}

func cardsFrom(responses []response, asked map[string]string) []Card {
	var cards []Card
	for _, r := range responses {
		found := r.found()
		if href, ok := asked[plainPath(r.Href)]; ok && found.Data != "" {
			cards = append(cards, Card{Href: href, ETag: found.ETag, Data: found.Data})
		}
	}
	return cards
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

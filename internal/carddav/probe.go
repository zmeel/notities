package carddav

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"
)

// Probe finds out how a server handles changes: it creates a made-up
// contact, changes it in a few ways, reports what the server did, and
// deletes what it made. It never touches other contacts.
type Probe struct {
	Client *Client
	Out    io.Writer
	Wait   time.Duration // between a change and looking what it did

	book   string
	marker string            // in the name of every contact it makes
	before map[string]string // the contacts that were there: never touched
	href   string            // the contact, where the server says it is
	asked  string            // the contact, where it was sent to
}

// Run does the whole probe. The report has no details of real contacts,
// other than the technical ones of those whose name contains search.
func (p *Probe) Run(ctx context.Context, search string) error {
	p.marker = "Notities Proef " + rand.Text()[:8]
	books, err := p.Client.AddressBooks(ctx)
	if err != nil {
		return err
	}
	for i, book := range books {
		if err := p.showBook(ctx, i+1, book, search); err != nil {
			return err
		}
	}
	p.book = books[0].Href
	if p.before, err = p.Client.ETags(ctx, p.book); err != nil {
		return err
	}
	return p.changes(ctx)
}

func (p *Probe) say(format string, args ...any) { fmt.Fprintf(p.Out, format+"\n", args...) }

// showBook reports the size of a book and the contacts that were asked for.
func (p *Probe) showBook(ctx context.Context, number int, book Book, search string) error {
	tags, err := p.Client.ETags(ctx, book.Href)
	if err != nil {
		return err
	}
	p.say("Adresboek %d: %q, map %s, %d contacten", number, book.Name, path.Base(book.Href), len(tags))
	if search == "" {
		return nil
	}
	cards, err := p.cards(ctx, book.Href, tags)
	for _, card := range cards {
		if strings.Contains(strings.ToLower(field(card.Data, "FN")), strings.ToLower(search)) {
			p.show("  gevonden", card)
		}
	}
	return err
}

func (p *Probe) cards(ctx context.Context, book string, tags map[string]string) ([]Card, error) {
	var hrefs []string
	for href := range tags {
		hrefs = append(hrefs, href)
	}
	slices.Sort(hrefs)
	var cards []Card
	for batch := range slices.Chunk(hrefs, 25) {
		some, err := p.Client.Cards(ctx, book, batch)
		if err != nil {
			return nil, err
		}
		cards = append(cards, some...)
	}
	return cards, nil
}

// show reports the technical lines of a contact only.
func (p *Probe) show(what string, card Card) {
	p.say("%s: bestand %s, UID %s, ETag %s, REV %s, PRODID %s", what, path.Base(card.Href),
		field(card.Data, "UID"), card.ETag, field(card.Data, "REV"), field(card.Data, "PRODID"))
}

// field returns the value of the first line with this name.
func field(data, name string) string {
	for line := range strings.Lines(data) {
		start, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		if start, _, _ = strings.Cut(start, ";"); strings.EqualFold(start, name) {
			return value
		}
	}
	return "-"
}

func (p *Probe) changes(ctx context.Context) error {
	uid := strings.ToLower(rand.Text())
	p.asked = p.book + uid + ".vcf"
	data := "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:" + uid + "\r\nN:Proef;" + p.marker + ";;;\r\nFN:" + p.marker + "\r\nNOTE:versie 0\r\nEND:VCARD\r\n"
	defer p.cleanUp(context.WithoutCancel(ctx))
	added, err := p.put(ctx, "0 maken", p.asked, map[string]string{"If-None-Match": "*"}, data)
	if err != nil {
		return err
	}
	if len(added) == 0 {
		p.say("Het nieuwe contact staat niet in de lijst; de proef stopt.")
		return nil
	}
	p.href = added[0]
	p.askedAddress(ctx)
	return p.edits(ctx, data)
}

// askedAddress reports whether the address the contact was sent to works.
func (p *Probe) askedAddress(ctx context.Context) {
	cards, err := p.Client.Cards(ctx, p.book, []string{p.asked})
	p.say("Op het gevraagde adres: %d contact, fout: %v; zelfde adres als in de lijst: %t", len(cards), err, p.asked == p.href)
}

// edits changes the contact in several ways, to see which make a copy.
func (p *Probe) edits(ctx context.Context, first string) error {
	card, err := p.current(ctx)
	if err != nil {
		return err
	}
	p.say("Zo geeft de server het contact terug:\n%s", strings.TrimSpace(card.Data))
	for _, way := range p.ways(card.Data, first) {
		if err := p.edit(ctx, way); err != nil {
			return err
		}
	}
	return nil
}

// way is one way to change a contact.
type way struct {
	name, href, data string
	match            bool // name the version that is replaced
}

func (p *Probe) ways(data, first string) []way {
	name := strings.TrimSuffix(path.Base(p.href), ".vcf")
	return []way{
		{"1 zoals Notities het doet", p.href, data, true},
		{"2 zonder If-Match", p.href, data, false},
		{"3 met de bestandsnaam als UID", p.href, strings.Replace(data, "UID:"+field(data, "UID"), "UID:"+name, 1), true},
		{"4 met de kaart zoals gemaakt", p.href, first, true},
		{"5 op het gevraagde adres", p.asked, data, false},
	}
}

func (p *Probe) edit(ctx context.Context, way way) error {
	header := map[string]string{}
	if way.match {
		card, err := p.current(ctx)
		if err != nil {
			p.say("%s: overgeslagen, %v", way.name, err)
			return nil
		}
		header["If-Match"] = card.ETag
	}
	data := strings.ReplaceAll(strings.ReplaceAll(way.data, "\r\n", "\n"), "\n", "\r\n")
	data = strings.Replace(data, "NOTE:versie 0", "NOTE:versie "+way.name[:1], 1)
	if _, err := p.put(ctx, way.name, way.href, header, data); err != nil {
		return err
	}
	card, err := p.current(ctx)
	p.say("  het contact zelf: %s, fout: %v", field(card.Data, "NOTE"), err)
	return nil
}

func (p *Probe) current(ctx context.Context) (Card, error) {
	cards, err := p.Client.Cards(ctx, p.book, []string{p.href})
	if err == nil && len(cards) == 0 {
		err = ErrGone
	}
	if err != nil {
		return Card{}, err
	}
	return cards[0], nil
}

// put sends a contact and returns the addresses that are new since then.
func (p *Probe) put(ctx context.Context, name, href string, header map[string]string, data string) ([]string, error) {
	old, err := p.Client.ETags(ctx, p.book)
	if err != nil {
		return nil, err
	}
	header["Content-Type"] = "text/vcard; charset=utf-8"
	res, err := p.Client.do(ctx, http.MethodPut, href, header, data)
	if err != nil {
		return nil, err
	}
	_ = res.Body.Close()
	time.Sleep(p.Wait)
	added, removed, err := p.difference(ctx, old)
	p.say("%s: antwoord %s, ETag %q, Location %q; erbij: %d, weg: %d", name, res.Status,
		res.Header.Get("ETag"), path.Base(res.Header.Get("Location")), len(added), removed)
	for _, card := range added {
		p.show("  erbij", card)
	}
	return addresses(added), err
}

func addresses(cards []Card) []string {
	var hrefs []string
	for _, card := range cards {
		hrefs = append(hrefs, card.Href)
	}
	return hrefs
}

// difference compares the book with how it was: which contacts are new, and
// how many are gone.
func (p *Probe) difference(ctx context.Context, old map[string]string) ([]Card, int, error) {
	now, err := p.Client.ETags(ctx, p.book)
	if err != nil {
		return nil, 0, err
	}
	fresh, removed := map[string]string{}, 0
	for href, tag := range now {
		if _, ok := old[href]; !ok {
			fresh[href] = tag
		}
	}
	for href := range old {
		if _, ok := now[href]; !ok {
			removed++
		}
	}
	cards, err := p.cards(ctx, p.book, fresh)
	return cards, removed, err
}

// cleanUp deletes what the probe made: only contacts that were not there
// before and have its marker in their name.
func (p *Probe) cleanUp(ctx context.Context) {
	made, _, err := p.difference(ctx, p.before)
	if err != nil {
		p.say("Opruimen lukt niet: %v. Verwijder zelf de contacten met %q.", err, p.marker)
		return
	}
	for _, card := range made {
		if strings.Contains(card.Data, p.marker) {
			err := p.Client.Delete(ctx, card.Href, card.ETag)
			p.say("Opgeruimd: %s, fout: %v", path.Base(card.Href), err)
		}
	}
	time.Sleep(p.Wait)
	left, removed, err := p.difference(ctx, p.before)
	p.say("Na afloop: %d erbij en %d weg vergeleken met het begin, fout: %v", len(left), removed, err)
}

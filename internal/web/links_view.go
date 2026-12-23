package web

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"slices"
	"strings"
	"unicode"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// linksInSummary is how many titles the card of a link note shows.
const linksInSummary = 3

// linkView is what the page of a link note shows instead of its text.
type linkView struct {
	NoteID int64
	Intro  template.HTML // lines that are not links
	Unread []linkCard    // newest first
	Read   []linkCard    // newest first
	Notes  []linkNoteTab // all link notes, the inbox first
}

// linkCard is one link with what its page looks like.
type linkCard struct {
	Link    linknote.Link
	Preview store.LinkPreview
}

// Initial is the first letter of the site, shown when there is no image.
func (c linkCard) Initial() string {
	for _, r := range c.Preview.Site {
		return string(unicode.ToUpper(r))
	}
	return "?"
}

// linkNoteTab is a link note in the row at the top, with its unread links.
type linkNoteTab struct {
	Note    store.Note
	Unread  int
	Current bool
}

// linkCardData feeds the "link-card" template.
type linkCardData struct {
	View *linkView
	Card linkCard
}

func newLinkCardData(view *linkView, card linkCard) linkCardData {
	return linkCardData{View: view, Card: card}
}

// Others are the link notes a link can move to.
func (d linkCardData) Others() []linkNoteTab {
	return slices.DeleteFunc(slices.Clone(d.View.Notes), func(t linkNoteTab) bool { return t.Current })
}

// linkView reads the links of a link note with their previews.
func (s *Server) linkView(ctx context.Context, note store.Note) (*linkView, error) {
	links, rest := linknote.Parse(note.Content)
	previews, err := s.store.LinkPreviews(ctx, linkURLs(links))
	view := &linkView{NoteID: note.ID}
	view.Unread, view.Read = sortLinkCards(links, previews)
	intro, introErr := s.renderLinked(ctx, markdown.WithoutTagLines(rest), note.TopicID)
	view.Intro = intro
	tabs, tabsErr := s.linkNoteTabs(ctx, note.ID)
	view.Notes = tabs
	return view, errors.Join(err, introErr, tabsErr)
}

func linkURLs(links []linknote.Link) []string {
	urls := make([]string, len(links))
	for i, link := range links {
		urls[i] = link.URL
	}
	return urls
}

// sortLinkCards splits the links in unread and read ones, the newest first.
// New links are added at the end of the text.
func sortLinkCards(links []linknote.Link, previews map[string]store.LinkPreview) (unread, read []linkCard) {
	for _, link := range slices.Backward(links) {
		card := linkCard{Link: link, Preview: previews[link.URL]}
		if link.Read {
			read = append(read, card)
		} else {
			unread = append(unread, card)
		}
	}
	return unread, read
}

// linkNoteTabs lists the link notes with their unread links, the inbox first.
func (s *Server) linkNoteTabs(ctx context.Context, current int64) ([]linkNoteTab, error) {
	notes, err := s.store.LinkNotes(ctx)
	var tabs []linkNoteTab
	for _, note := range notes {
		tab := linkNoteTab{Note: note, Unread: unreadLinks(note.Content), Current: note.ID == current}
		if strings.EqualFold(note.Title, linkInboxTitle) {
			tabs = slices.Insert(tabs, 0, tab)
		} else {
			tabs = append(tabs, tab)
		}
	}
	return tabs, err
}

// linkNoteSummary says how many links a link note has, with the titles of
// the newest unread ones: "2 te lezen, 1 gelezen. Nieuwste: A; B".
func linkNoteSummary(content string) string {
	links, _ := linknote.Parse(content)
	unread := unreadLinks(content)
	summary := fmt.Sprintf("%d te lezen, %d gelezen.", unread, len(links)-unread)
	var titles []string
	for _, link := range slices.Backward(links) {
		if !link.Read && len(titles) < linksInSummary {
			titles = append(titles, link.Title)
		}
	}
	if len(titles) > 0 {
		summary += " Nieuwste: " + strings.Join(titles, "; ")
	}
	return summary
}

func unreadLinks(content string) int {
	links, _ := linknote.Parse(content)
	unread := 0
	for _, link := range links {
		if !link.Read {
			unread++
		}
	}
	return unread
}

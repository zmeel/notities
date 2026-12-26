package web

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// contactList feeds the "contact-list" template: the contacts in a topic.
type contactList struct {
	TopicID int64
	Items   []contactItem
	Total   int // without the filter on a tag
	Tags    []store.TagCount
	Tag     string
	Sync    *contactSync // only in the topic where new contacts arrive

	Deletable bool // there is a server to delete them from
}

type contactItem struct {
	Note     store.Note
	Initials string
	Org      string
	Phone    *contactRow
}

// contactList returns the contacts directly in a topic by name, or nil when
// the topic has nothing to do with contacts.
func (s *Server) contactList(ctx context.Context, topicID int64, tag string) (*contactList, error) {
	notes, err := s.store.Notes(ctx, store.NoteFilter{TopicID: topicID})
	if err != nil {
		return nil, err
	}
	notes = slices.DeleteFunc(notes, func(n store.Note) bool { return !isContact(n) })
	sync := s.contactSync(topicID)
	if len(notes) == 0 && sync == nil {
		return nil, nil
	}
	details, err := s.store.ContactsInTopic(ctx, topicID)
	return &contactList{TopicID: topicID, Items: contactItems(notes, details, tag), Total: len(notes),
		Tags: countTags(notes), Tag: tag, Sync: sync, Deletable: s.cfg.Contacts != nil}, err
}

// contactItems lists the contacts with the tag, or all without one, by name.
func contactItems(notes []store.Note, details map[int64]store.Contact, tag string) []contactItem {
	var items []contactItem
	for _, note := range notes {
		if tag == "" || slices.Contains(note.Tags, tag) {
			items = append(items, newContactItem(note, details[note.ID]))
		}
	}
	slices.SortFunc(items, func(a, b contactItem) int {
		return strings.Compare(strings.ToLower(a.Note.Title), strings.ToLower(b.Note.Title))
	})
	return items
}

// Back is the address of this list, with its filter.
func (l contactList) Back() string {
	if l.Tag == "" {
		return topicURL(l.TopicID)
	}
	return topicURL(l.TopicID) + "?tag=" + url.QueryEscape(l.Tag)
}

func isContact(n store.Note) bool { return n.Kind == store.KindContact }

func newContactItem(note store.Note, details store.Contact) contactItem {
	item := contactItem{Note: note, Initials: initials(note.Title)}
	if details.Org != note.Title {
		item.Org = details.Org
	}
	if details.Phone != "" {
		item.Phone = &contactRow{Value: details.Phone, Href: phoneURL(details.Phone)}
	}
	return item
}

// countTags counts the tags of the notes, the most used first.
func countTags(notes []store.Note) []store.TagCount {
	var tags []store.TagCount
	for _, note := range notes {
		for _, tag := range note.Tags {
			i := slices.IndexFunc(tags, func(t store.TagCount) bool { return t.Tag == tag })
			if i < 0 {
				tags = append(tags, store.TagCount{Tag: tag})
				i = len(tags) - 1
			}
			tags[i].Count++
		}
	}
	slices.SortStableFunc(tags, func(a, b store.TagCount) int { return b.Count - a.Count })
	return tags
}

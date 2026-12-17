package web

import (
	"fmt"

	"github.com/zmeel/notities/internal/store"
)

// upLink is the small arrow above a page that leads one level up: from a
// note to its topic, from a subtopic to its parent, from an edit form to
// what is being edited.
type upLink struct {
	Href  string
	Label string
}

// pageUp returns the level above a page from what the page shows. Pages
// without their own place in the tree lead to the home page.
func pageUp(tree *store.Tree, data any) *upLink {
	switch d := data.(type) {
	case noteData:
		return noteHomeUp(tree, d.Note.TopicID)
	case noteForm:
		return noteFormUp(tree, d.Note)
	case historyData:
		return noteUp(d.Note)
	case versionData:
		return &upLink{fmt.Sprintf("/notes/%d/history", d.Note.ID), "Geschiedenis"}
	case topicData:
		return topicUp(tree, d.Topic.ParentID)
	case topicForm:
		return topicFormUp(tree, d.Topic)
	case orderData:
		return topicUp(tree, d.Parent.ID)
	}
	return homeUp()
}

func homeUp() *upLink {
	return &upLink{"/", "Hoofdpagina"}
}

// topicUp leads to a topic, or to the home page for the top level.
func topicUp(tree *store.Tree, topicID int64) *upLink {
	if node := tree.Node(topicID); node != nil {
		return &upLink{topicURL(node.ID), node.Name}
	}
	return homeUp()
}

// noteHomeUp is where a note lives: its topic, or the unsorted notes.
func noteHomeUp(tree *store.Tree, topicID int64) *upLink {
	if topicID == 0 {
		return &upLink{"/unsorted", "Ongesorteerd"}
	}
	return topicUp(tree, topicID)
}

func noteUp(note store.Note) *upLink {
	return &upLink{noteURL(note.ID), noteTitle(note)}
}

// noteFormUp leads from editing a note back to it, and from a new note to
// the topic it is written in.
func noteFormUp(tree *store.Tree, note store.Note) *upLink {
	if note.ID != 0 {
		return noteUp(note)
	}
	return topicUp(tree, note.TopicID)
}

// topicFormUp leads from editing a topic back to it, and from a new topic
// to its parent.
func topicFormUp(tree *store.Tree, topic store.Topic) *upLink {
	if topic.ID != 0 {
		return topicUp(tree, topic.ID)
	}
	return topicUp(tree, topic.ParentID)
}

// placeIn sets where the page lives: the arrow up and, for pages in the
// topic tree, the breadcrumb.
func (p *page) placeIn(data any) {
	p.Up = pageUp(p.Tree, data)
	p.Crumbs = pageCrumbs(p.Tree, data)
}

// pageCrumbs returns the breadcrumb for notes and topics. A main topic gets
// none: its only step would be the home page, which the arrow already shows.
func pageCrumbs(tree *store.Tree, data any) *trail {
	var path trail
	switch d := data.(type) {
	case noteData:
		path = crumbs(tree, d.Note.TopicID, true)
	case topicData:
		path = crumbs(tree, d.Topic.ID, false)
	case orderData:
		path = crumbs(tree, d.Parent.ID, true)
	}
	if len(path.Steps) == 0 {
		return nil
	}
	return &path
}

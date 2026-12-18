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

// placeIn sets where the page lives: the arrow up for a phone and the
// breadcrumb for wider screens. Both lead to the same level above.
func (p *page) placeIn(data any) {
	if d, ok := data.(ownPlace); ok {
		path := d.crumbs()
		p.Up, p.Crumbs = path.last(), &path
		return
	}
	p.Up = pageUp(p.Tree, data)
	p.Crumbs = pageCrumbs(p.Tree, data)
}

// ownPlace is page data that knows the levels above it, for pages outside
// the topic tree such as the folders of the photo library.
type ownPlace interface {
	crumbs() trail
}

// last is the level directly above: the last step, or the home page.
func (t trail) last() *upLink {
	if len(t.Steps) == 0 {
		return homeUp()
	}
	step := t.Steps[len(t.Steps)-1]
	return &upLink{step.URL, step.Label}
}

// pageCrumbs returns the path from the home page to the level above the
// page: the last step is where the arrow up leads.
func pageCrumbs(tree *store.Tree, data any) *trail {
	var path trail
	switch d := data.(type) {
	case noteData:
		path = crumbs(tree, d.Note.TopicID, true)
	case noteForm:
		path = noteFormCrumbs(tree, d.Note)
	case historyData:
		path = noteCrumbs(tree, d.Note)
	case versionData:
		path = noteCrumbs(tree, d.Note).then(upLink{fmt.Sprintf("/notes/%d/history", d.Note.ID), "Geschiedenis"})
	case topicData:
		path = crumbs(tree, d.Topic.ID, false)
	case topicForm:
		path = topicFormCrumbs(tree, d.Topic)
	case orderData:
		path = topicCrumbs(tree, d.Parent.ID)
	}
	return &path
}

// then returns the trail with one more step at the end.
func (t trail) then(step upLink) trail {
	steps := append(t.Steps[:len(t.Steps):len(t.Steps)], crumb{step.Label, step.Href})
	return trail{Steps: steps}
}

// topicCrumbs is the path up to and including a topic; none for the top.
func topicCrumbs(tree *store.Tree, topicID int64) trail {
	if topicID == 0 {
		return trail{}
	}
	return crumbs(tree, topicID, true)
}

// noteCrumbs is the path up to and including a note.
func noteCrumbs(tree *store.Tree, note store.Note) trail {
	return crumbs(tree, note.TopicID, true).then(*noteUp(note))
}

func noteFormCrumbs(tree *store.Tree, note store.Note) trail {
	if note.ID != 0 {
		return noteCrumbs(tree, note)
	}
	return topicCrumbs(tree, note.TopicID)
}

func topicFormCrumbs(tree *store.Tree, topic store.Topic) trail {
	if topic.ID != 0 {
		return topicCrumbs(tree, topic.ID)
	}
	return topicCrumbs(tree, topic.ParentID)
}

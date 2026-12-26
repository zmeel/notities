package web

import (
	"context"
	"html/template"
	"slices"

	"github.com/zmeel/notities/internal/store"
)

const notesPerSubtopic = 5 // notes in the panel of each subtopic

// topicData is what the page of a topic shows: its own notes as cards and
// a panel for each subtopic with the notes in it.
type topicData struct {
	Topic         store.Topic
	Description   template.HTML
	Cards         []noteBlock
	SubtopicNotes map[int64][]store.Note // by subtopic id
	Contacts      *contactList           // nil in a topic without contacts
	Calendar      *calendarYear          // nil except in the topic of the calendar
}

// loadTopicPage reads a topic, its rendered description, its notes and
// the first notes of each of its subtopics.
func (s *Server) loadTopicPage(ctx context.Context, id int64) (topicData, error) {
	topic, err := s.store.Topic(ctx, id)
	if err != nil {
		return topicData{}, err
	}
	data := topicData{Topic: topic}
	data.Description, err = s.renderLinked(ctx, topic.Description, id)
	if err == nil {
		data.Cards, err = s.noteCards(ctx, id)
	}
	if err == nil {
		data.SubtopicNotes, err = s.store.NotesOfSubtopics(ctx, id, notesPerSubtopic)
	}
	return data, err
}

// noteCards returns the notes directly in a topic, each with the start of
// its text and its first image. Contacts and months have a list of their own.
func (s *Server) noteCards(ctx context.Context, topicID int64) ([]noteBlock, error) {
	notes, err := s.store.Notes(ctx, store.NoteFilter{TopicID: topicID})
	if err != nil {
		return nil, err
	}
	notes = slices.DeleteFunc(notes, func(n store.Note) bool {
		return isContact(n) || n.Kind == store.KindMonth && s.isCalendarTopic(topicID)
	})
	images, err := s.store.FirstImagesInTopic(ctx, topicID)
	cards := make([]noteBlock, len(notes))
	for i, note := range notes {
		cards[i] = s.cardBlock(note)
		if image, ok := images[note.ID]; ok {
			cards[i].Image = &image
		}
	}
	return cards, err
}

// subtopicPanel feeds the "subtopic-panel" template.
type subtopicPanel struct {
	Topic *store.TopicNode
	Notes []store.Note
	Color string // the panel-* class
}

func newSubtopicPanel(topic *store.TopicNode, notes []store.Note, index int) subtopicPanel {
	colors := []string{"panel-mint", "panel-beige", "panel-lavender", "panel-sky", "panel-olive"}
	return subtopicPanel{Topic: topic, Notes: notes, Color: colors[index%len(colors)]}
}

// Hidden counts the notes in the subtopic, and in its own subtopics, that
// the panel does not list.
func (p subtopicPanel) Hidden() int {
	return p.Topic.TotalCount - len(p.Notes)
}

// noteCardList feeds the "note-cards" template.
type noteCardList struct {
	Cards []noteBlock
	Tree  *store.Tree
	Back  string // where to return after moving notes
}

func newNoteCardList(cards []noteBlock, tree *store.Tree, back string) noteCardList {
	return noteCardList{Cards: cards, Tree: tree, Back: back}
}

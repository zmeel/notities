package web

import (
	"context"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

func (s *Server) topicRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /topics/new", s.newTopic)
	mux.HandleFunc("GET /topics/order", s.topicOrder)
	mux.HandleFunc("POST /topics/order", s.sortTopicsByName)
	mux.HandleFunc("POST /topics/{id}/order", s.moveTopic)
	mux.HandleFunc("POST /topics", s.createTopic)
	mux.HandleFunc("GET /topics/{id}", s.showTopic)
	mux.HandleFunc("GET /topics/{id}/edit", s.editTopic)
	mux.HandleFunc("POST /topics/{id}", s.updateTopic)
	mux.HandleFunc("POST /topics/{id}/delete", s.deleteTopic)
}

type topicData struct {
	Topic       store.Topic
	Description template.HTML
	Notes       []store.Note
}

func (s *Server) showTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	var data topicData
	if err == nil {
		data, err = s.loadTopicPage(r.Context(), id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderInTopic(w, r, "topic", data.Topic.Name, id, data)
}

// loadTopicPage reads a topic, its rendered description and its notes.
func (s *Server) loadTopicPage(ctx context.Context, id int64) (topicData, error) {
	topic, err := s.store.Topic(ctx, id)
	if err != nil {
		return topicData{}, err
	}
	description, err := s.renderLinked(ctx, topic.Description, id)
	if err != nil {
		return topicData{}, err
	}
	notes, err := s.store.Notes(ctx, store.NoteFilter{TopicID: id})
	return topicData{Topic: topic, Description: description, Notes: notes}, err
}

func (s *Server) renderInTopic(w http.ResponseWriter, r *http.Request, name, title string, topicID int64, data any) {
	s.renderWithLook(w, r, name, title, topicID, data, nil)
}

// renderWithLook is renderInTopic for a page with its own look, such as a
// note with a larger text than the settings page says.
func (s *Server) renderWithLook(w http.ResponseWriter, r *http.Request, name, title string, topicID int64, data any, overrides look) {
	p, err := s.basePage(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Title, p.CurrentTopic, p.Data = title, topicID, data
	p.Look = p.Look.with(overrides)
	s.execute(w, r, name, "layout.html", p, http.StatusOK)
}

// topicForm is the data of the new and edit topic forms.
type topicForm struct {
	Topic     store.Topic
	Error     string
	Notes     int // shown when deleting
	Subtopics int
}

func (s *Server) newTopic(w http.ResponseWriter, r *http.Request) {
	form := topicForm{Topic: store.Topic{ParentID: formID(r, "parent")}}
	s.render(w, r, "topic_form", "Nieuw onderwerp", form)
}

func (s *Server) createTopic(w http.ResponseWriter, r *http.Request) {
	topic := topicFromForm(r)
	id, err := s.store.CreateTopic(r.Context(), topic.ParentID, topic.Name, topic.Description)
	if message := topicErrorMessage(err); message != "" {
		s.render(w, r, "topic_form", "Nieuw onderwerp", topicForm{Topic: topic, Error: message})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	setFlash(w, "Onderwerp “"+topic.Name+"” is aangemaakt.")
	redirect(w, r, topicURL(id))
}

func topicFromForm(r *http.Request) store.Topic {
	return store.Topic{
		ParentID:    formID(r, "parent"),
		Name:        strings.TrimSpace(r.FormValue("name")),
		Description: r.FormValue("description"),
	}
}

// topicErrorMessage explains a validation error to the user, or returns ""
// when the error is not about the form.
func topicErrorMessage(err error) string {
	switch {
	case errors.Is(err, store.ErrEmptyName):
		return "Geef het onderwerp een naam."
	case errors.Is(err, store.ErrDuplicateName):
		return "Er is al een onderwerp met deze naam op deze plek."
	case errors.Is(err, store.ErrCycle):
		return "Een onderwerp kan niet onder zichzelf of een eigen subonderwerp staan."
	}
	return ""
}

func (s *Server) editTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	topic, err := s.store.Topic(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderTopicEdit(w, r, topicForm{Topic: topic})
}

// renderTopicEdit shows the edit form with what a delete would move.
func (s *Server) renderTopicEdit(w http.ResponseWriter, r *http.Request, form topicForm) {
	notes, subtopics, err := s.store.TopicContents(r.Context(), form.Topic.ID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form.Notes, form.Subtopics = notes, subtopics
	s.renderInTopic(w, r, "topic_form", "Onderwerp wijzigen", form.Topic.ID, form)
}

func (s *Server) updateTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	topic := topicFromForm(r)
	topic.ID = id
	err = s.store.UpdateTopic(r.Context(), id, topic.ParentID, topic.Name, topic.Description)
	if message := topicErrorMessage(err); message != "" {
		s.renderTopicEdit(w, r, topicForm{Topic: topic, Error: message})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, topicURL(id))
}

func (s *Server) deleteTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	topic, err := s.store.Topic(r.Context(), id)
	if err == nil {
		err = s.store.DeleteTopic(r.Context(), id)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	setFlash(w, "Onderwerp “"+topic.Name+"” is verwijderd. De inhoud is één niveau omhoog verplaatst.")
	redirect(w, r, parentURL(topic))
}

// parentURL is where you land after deleting a topic: its parent, or the
// home page for a main topic.
func parentURL(topic store.Topic) string {
	if topic.ParentID == 0 {
		return "/"
	}
	return topicURL(topic.ParentID)
}

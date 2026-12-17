package web

import (
	"fmt"
	"net/http"

	"github.com/zmeel/notities/internal/store"
)

// orderData is the page that puts the subtopics of one topic, or the main
// topics, in the order the user wants.
type orderData struct {
	Parent   store.Topic // zero for the main topics
	Children []*store.TopicNode
	Manual   bool
}

func (s *Server) topicOrder(w http.ResponseWriter, r *http.Request) {
	p, err := s.basePage(w, r)
	var data orderData
	if err == nil {
		data, err = loadOrder(p.Tree, formID(r, "parent"))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Title, p.CurrentTopic, p.Data, p.Up = "Volgorde", data.Parent.ID, data, pageUp(p.Tree, data)
	s.execute(w, r, "topic_order", "layout.html", p, http.StatusOK)
}

func loadOrder(tree *store.Tree, parentID int64) (orderData, error) {
	data := orderData{Children: tree.Roots}
	if parentID != 0 {
		node := tree.Node(parentID)
		if node == nil {
			return orderData{}, store.ErrNotFound
		}
		data.Parent, data.Children = node.Topic, node.Children
	}
	for _, child := range data.Children {
		data.Manual = data.Manual || child.Position > 0
	}
	return data, nil
}

// moveTopic handles the up and down buttons, then shows the same list with
// the moved topic in view.
func (s *Server) moveTopic(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	var topic store.Topic
	if err == nil {
		topic, err = s.store.Topic(r.Context(), id)
	}
	if err == nil {
		err = s.store.MoveTopic(r.Context(), id, moveDelta(r.FormValue("direction")))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, fmt.Sprintf("%s#topic-%d", orderURL(topic.ParentID), id))
}

func moveDelta(direction string) int {
	if direction == "up" {
		return -1
	}
	return 1
}

func (s *Server) sortTopicsByName(w http.ResponseWriter, r *http.Request) {
	parentID := formID(r, "parent")
	if err := s.store.SortTopicsByName(r.Context(), parentID); err != nil {
		s.fail(w, r, err)
		return
	}
	setFlash(w, "De onderwerpen staan weer op alfabet.")
	redirect(w, r, orderURL(parentID))
}

func orderURL(parentID int64) string {
	if parentID == 0 {
		return "/topics/order"
	}
	return fmt.Sprintf("/topics/order?parent=%d", parentID)
}

package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// moveNotes moves one or more notes to a topic. The form sends the note ids,
// the chosen topic ("target", 0 for unsorted) and optionally a new topic
// path such as "Huis/Tuin", which wins over the chosen topic.
func (s *Server) moveNotes(w http.ResponseWriter, r *http.Request) {
	ids := formIDs(r, "id")
	back := localPath(r.FormValue("back"), "/")
	if len(ids) == 0 {
		setFlash(w, "Selecteer eerst een of meer notities.")
		redirect(w, r, back)
		return
	}
	topicID, message := s.moveTarget(r.Context(), r)
	if message == "" {
		message = s.moveAndDescribe(r.Context(), ids, topicID)
	}
	setFlash(w, message)
	redirect(w, r, back)
}

// moveTarget returns the topic to move to, or a message explaining why
// there is none.
func (s *Server) moveTarget(ctx context.Context, r *http.Request) (int64, string) {
	if names := splitPath(r.FormValue("new_topic")); len(names) > 0 {
		id, err := s.store.EnsureTopicPath(ctx, names)
		if err != nil {
			return 0, "Het nieuwe onderwerp kon niet worden aangemaakt."
		}
		return id, ""
	}
	if strings.TrimSpace(r.FormValue("target")) == "" {
		return 0, "Kies eerst waar de notities naartoe moeten."
	}
	return formID(r, "target"), ""
}

// moveAndDescribe moves the notes and returns a message such as
// "12 notities verplaatst naar Huis › Tuin."
func (s *Server) moveAndDescribe(ctx context.Context, ids []int64, topicID int64) string {
	moved, err := s.store.MoveNotes(ctx, ids, topicID)
	if err != nil {
		return "Verplaatsen is niet gelukt: dat onderwerp bestaat niet meer."
	}
	destination := "Ongesorteerd"
	if tree, err := s.store.Tree(ctx); err == nil && topicID != 0 {
		destination = tree.PathName(topicID)
	}
	noun := "notities"
	if moved == 1 {
		noun = "notitie"
	}
	return fmt.Sprintf("%d %s verplaatst naar %s.", moved, noun, destination)
}

package web

import (
	"net/http"

	"github.com/zmeel/notities/internal/store"
)

// noteDeletion is the page that asks whether a note may really go. It is a
// page and not a dialog, so it also asks without JavaScript.
type noteDeletion struct {
	Note store.Note
	path trail
}

func (d noteDeletion) crumbs() trail { return d.path }

func (s *Server) confirmDeleteNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok || s.keepsContact(w, r, note) {
		return
	}
	tree, err := s.store.Tree(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderInTopic(w, r, "note_delete", "Notitie verwijderen", note.TopicID, noteDeletion{note, noteCrumbs(tree, note)})
}

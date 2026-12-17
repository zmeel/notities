package web

import (
	"context"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/store"
)

// moveLink moves a link to another link note, or to a new one.
func (s *Server) moveLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	target, message := s.linkMoveTarget(r.Context(), r, id)
	if message != "" {
		s.afterLinkChange(w, r, id, nil, message)
		return
	}
	address := r.FormValue("url")
	err = s.store.EditContents(r.Context(), []int64{id, target.ID}, func(texts []string) ([]string, error) {
		from, link, err := linknote.Remove(texts[0], address)
		return []string{from, linknote.Append(texts[1], link)}, err
	})
	s.afterLinkChange(w, r, id, err, "De link staat nu in "+noteTitle(target)+".")
}

// linkMoveTarget returns the link note to move to, making a new one when a
// name is given. Otherwise it returns a message saying what is wrong.
func (s *Server) linkMoveTarget(ctx context.Context, r *http.Request, from int64) (store.Note, string) {
	targetID := formID(r, "target")
	if name := strings.Join(strings.Fields(r.FormValue("new_name")), " "); name != "" {
		id, err := s.linkNoteNamed(ctx, name)
		if err != nil {
			return store.Note{}, "De nieuwe linknotitie kon niet worden aangemaakt."
		}
		targetID = id
	}
	if targetID == 0 || targetID == from {
		return store.Note{}, "Kies een andere linknotitie, of typ de naam van een nieuwe."
	}
	target, err := s.store.Note(ctx, targetID)
	if err != nil || target.Kind != store.KindLinks {
		return store.Note{}, "Een link kan alleen naar een andere linknotitie."
	}
	return target, ""
}

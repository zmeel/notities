package web

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/store"
)

func (s *Server) linkRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /links", s.openLinkInbox)
	mux.HandleFunc("GET "+addLinkPath, s.addLinkPage)
	mux.HandleFunc("POST "+addLinkPath, s.addLink)
	mux.HandleFunc("POST /links/new", s.newLinkNote)
	mux.HandleFunc("GET /links/image/{hash}", s.linkImage)
	mux.HandleFunc("POST /notes/{id}/links/read", s.markLinkRead)
	mux.HandleFunc("POST /notes/{id}/links/move", s.moveLink)
	mux.HandleFunc("POST /notes/{id}/links/tags", s.tagLink)
	mux.HandleFunc("POST /notes/{id}/links/delete", s.deleteLink)
}

// openLinkInbox goes to "Nieuwe links", making it when it is missing.
func (s *Server) openLinkInbox(w http.ResponseWriter, r *http.Request) {
	id, err := s.linkNoteNamed(r.Context(), linkInboxTitle)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, noteURL(id))
}

// newLinkNote makes a link note in the topic "Links", or opens the one
// that already has that name.
func (s *Server) newLinkNote(w http.ResponseWriter, r *http.Request) {
	name := strings.Join(strings.Fields(r.FormValue("name")), " ")
	if name == "" {
		s.setError(w, "Geef de nieuwe linknotitie een naam.")
		redirect(w, r, localPath(r.FormValue("back"), "/links"))
		return
	}
	id, err := s.linkNoteNamed(r.Context(), name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, noteURL(id))
}

// markLinkRead ticks or unticks a link.
func (s *Server) markLinkRead(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	address, read := r.FormValue("url"), r.FormValue("value") == "1"
	if err == nil {
		err = s.editLinkNote(r.Context(), id, func(text string) (string, error) {
			return linknote.SetRead(text, address, read)
		})
	}
	s.afterLinkChange(w, r, id, err, "")
}

// deleteLink takes a link out of its note, and its preview when no other
// note has the link.
func (s *Server) deleteLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	address := r.FormValue("url")
	if err == nil {
		err = s.editLinkNote(r.Context(), id, func(text string) (string, error) {
			text, _, err := linknote.Remove(text, address)
			return text, err
		})
	}
	if err == nil {
		err = s.store.ForgetLinkPreview(r.Context(), address)
	}
	s.afterLinkChange(w, r, id, err, "De link is verwijderd.")
}

func (s *Server) editLinkNote(ctx context.Context, id int64, edit func(string) (string, error)) error {
	return s.store.EditContents(ctx, []int64{id}, func(texts []string) ([]string, error) {
		text, err := edit(texts[0])
		return []string{text}, err
	})
}

// afterLinkChange returns to the link note with a message.
func (s *Server) afterLinkChange(w http.ResponseWriter, r *http.Request, id int64, err error, message string) {
	if errors.Is(err, linknote.ErrNotFound) {
		err, message = nil, "Deze link staat niet (meer) in de notitie."
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if message != "" {
		s.setFlash(w, message)
	}
	redirect(w, r, noteURL(id))
}

// linkImage sends the image of a link preview.
func (s *Server) linkImage(w http.ResponseWriter, r *http.Request) {
	hash := r.PathValue("hash")
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) {
		http.NotFound(w, r)
		return
	}
	mimeType, err := s.store.LinkImageType(r.Context(), hash)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	file, err := s.files.Open(hash)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	defer file.Close()
	setAttachmentHeaders(w.Header(), store.Attachment{Filename: "voorbeeld", MimeType: mimeType, SHA256: hash})
	http.ServeContent(w, r, "", time.Time{}, file)
}

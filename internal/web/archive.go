package web

import (
	"fmt"
	"net/http"

	"github.com/zmeel/notities/internal/store"
)

const archiveURL = "/archive"

func (s *Server) archiveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+archiveURL, s.archive)
	mux.HandleFunc("POST /notes/restore", s.restoreNotes)
}

// archive lists the archived notes, most recently changed first, so they
// can be found again and brought back.
func (s *Server) archive(w http.ResponseWriter, r *http.Request) {
	notes, err := s.store.Notes(r.Context(), store.NoteFilter{Archived: true})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "archive", "Archief", notes)
}

// restoreNotes takes the chosen notes out of the archive. They go back to
// the topic they were in, which archiving never changed.
func (s *Server) restoreNotes(w http.ResponseWriter, r *http.Request) {
	ids := formIDs(r, "id")
	if len(ids) == 0 {
		s.setError(w, "Selecteer eerst een of meer notities.")
		redirect(w, r, archiveURL)
		return
	}
	restored, err := s.store.RestoreNotes(r.Context(), ids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, restoredMessage(restored))
	redirect(w, r, archiveURL)
}

// restoredMessage says how many notes came back, such as "3 notities uit
// het archief gehaald."
func restoredMessage(count int) string {
	if count == 1 {
		return "1 notitie uit het archief gehaald."
	}
	return fmt.Sprintf("%d notities uit het archief gehaald.", count)
}

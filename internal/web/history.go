package web

import (
	"errors"
	"html/template"
	"net/http"

	"github.com/zmeel/notities/internal/diff"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// diffContext is how many unchanged lines are shown around a change.
const diffContext = 2

func (s *Server) historyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /notes/{id}/history", s.showHistory)
	mux.HandleFunc("GET /notes/{id}/history/{version}", s.showVersion)
	mux.HandleFunc("POST /notes/{id}/history/{version}/restore", s.restoreVersion)
}

type historyData struct {
	Note     store.Note
	Versions []store.Version
	Contact  *contactHistory // nil without earlier details of a contact
}

func (s *Server) showHistory(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	versions, err := s.store.Versions(r.Context(), note.ID)
	contact, contactErr := s.contactHistory(r.Context(), note.ID)
	if err = errors.Join(err, contactErr); err != nil {
		s.fail(w, r, err)
		return
	}
	data := historyData{Note: note, Versions: versions, Contact: contact}
	s.renderInTopic(w, r, "history", "Geschiedenis van "+noteTitle(note), note.TopicID, data)
}

type versionData struct {
	Note         store.Note
	Version      store.Version
	TitleChanged bool
	Diff         []diffLine
	Added        int
	Removed      int
	HTML         template.HTML // the old text, as it looked
}

// diffLine is a line of a comparison, ready for the template.
type diffLine struct {
	Class string // "same", "added", "removed" or "skipped"
	Text  string
	Count int
}

func (s *Server) showVersion(w http.ResponseWriter, r *http.Request) {
	note, version, err := s.loadVersion(r)
	var data versionData
	if err == nil {
		data, err = s.compareVersion(r, note, version)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderInTopic(w, r, "version", "Eerdere versie van "+noteTitle(note), note.TopicID, data)
}

func (s *Server) loadVersion(r *http.Request) (store.Note, store.Version, error) {
	noteID, err := pathID(r)
	if err != nil {
		return store.Note{}, store.Version{}, err
	}
	versionID, err := pathNumber(r, "version")
	if err != nil {
		return store.Note{}, store.Version{}, err
	}
	note, err := s.store.Note(r.Context(), noteID)
	if err != nil {
		return store.Note{}, store.Version{}, err
	}
	version, err := s.store.Version(r.Context(), noteID, versionID)
	return note, version, err
}

// compareVersion shows what changed from an earlier version to the text
// of today.
func (s *Server) compareVersion(r *http.Request, note store.Note, version store.Version) (versionData, error) {
	lines := diff.Lines(version.Content, note.Content)
	added, removed := diff.Count(lines)
	_, body := markdown.TitleAndBody(version.Title, version.Content)
	html, err := s.renderLinked(r.Context(), body, note.TopicID)
	return versionData{
		Note: note, Version: version, TitleChanged: version.Title != note.Title,
		Diff: diffLines(diff.Compact(lines, diffContext)), Added: added, Removed: removed, HTML: html,
	}, err
}

func diffLines(lines []diff.Line) []diffLine {
	classes := map[diff.Kind]string{diff.Same: "same", diff.Added: "added", diff.Removed: "removed", diff.Skipped: "skipped"}
	result := make([]diffLine, len(lines))
	for i, line := range lines {
		result[i] = diffLine{Class: classes[line.Kind], Text: line.Text, Count: line.Count}
	}
	return result
}

// restoreVersion makes an earlier version the current text. The text it
// replaces becomes a version itself, so this can be undone.
func (s *Server) restoreVersion(w http.ResponseWriter, r *http.Request) {
	note, version, err := s.loadVersion(r)
	if err == nil {
		err = s.store.RestoreVersion(r.Context(), note.ID, version.ID)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "De versie van "+longDate(version.SavedAt)+" is teruggezet. De tekst van daarvoor staat in de geschiedenis.")
	redirect(w, r, noteURL(note.ID))
}

package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// moveChoices is how many recently changed notes the move page offers
// before anything is searched.
const moveChoices = 20

// attachmentMove is the page that moves an attachment to another note.
type attachmentMove struct {
	File  store.Attachment
	From  store.Note
	Query string
	Notes []moveTarget
	path  trail
}

// moveTarget is a note the attachment can go to, with where it lives.
type moveTarget struct {
	Note  store.Note
	Place string
}

func (d attachmentMove) crumbs() trail { return d.path }

// attachmentMovePage shows the notes an attachment can move to: the most
// recently changed ones, or the ones that match the search.
func (s *Server) attachmentMovePage(w http.ResponseWriter, r *http.Request) {
	d, err := s.loadAttachmentMove(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "attachment_move", "Bijlage verplaatsen", d)
}

func (s *Server) loadAttachmentMove(r *http.Request) (attachmentMove, error) {
	file, from, err := s.attachmentWithNote(r)
	if err != nil {
		return attachmentMove{}, err
	}
	tree, err := s.store.Tree(r.Context())
	if err != nil {
		return attachmentMove{}, err
	}
	d := attachmentMove{File: file, From: from, Query: strings.TrimSpace(r.URL.Query().Get("q")),
		path: noteCrumbs(tree, from)}
	notes, err := s.moveCandidates(r.Context(), d.Query)
	d.Notes = moveTargets(tree, notes, from.ID)
	return d, err
}

// attachmentWithNote loads the attachment in the path and its note.
func (s *Server) attachmentWithNote(r *http.Request) (store.Attachment, store.Note, error) {
	file, err := s.attachmentFromPath(r)
	if err != nil {
		return file, store.Note{}, err
	}
	note, err := s.store.Note(r.Context(), file.NoteID)
	return file, note, err
}

func (s *Server) moveCandidates(ctx context.Context, query string) ([]store.Note, error) {
	if query == "" {
		return s.store.RecentNotes(ctx, moveChoices)
	}
	results, err := s.store.Search(ctx, query, 0)
	notes := make([]store.Note, len(results))
	for i, result := range results {
		notes[i] = result.Note
	}
	return notes, err
}

// moveTargets leaves out the note the attachment is in, and link notes,
// whose text is a list of links only.
func moveTargets(tree *store.Tree, notes []store.Note, from int64) []moveTarget {
	var targets []moveTarget
	for _, note := range notes {
		if note.ID != from && note.Kind != store.KindLinks {
			targets = append(targets, moveTarget{Note: note, Place: notePlace(tree, note.TopicID)})
		}
	}
	return targets
}

// notePlace is the topic path of a note, such as "Huis / Tuin".
func notePlace(tree *store.Tree, topicID int64) string {
	path := crumbs(tree, topicID, true)
	if len(path.Steps) == 0 {
		return "Ongesorteerd"
	}
	names := make([]string, len(path.Steps))
	for i, step := range path.Steps {
		names[i] = step.Label
	}
	return strings.Join(names, " / ")
}

// moveAttachment gives an attachment to the chosen note. When the old
// note showed it in its text, the link moves along to the end of the new
// note's text, so the image or link stays visible.
func (s *Server) moveAttachment(w http.ResponseWriter, r *http.Request) {
	file, from, err := s.attachmentWithNote(r)
	var to store.Note
	if err == nil {
		to, err = s.moveDestination(r, from)
	}
	if err == nil {
		err = s.store.MoveAttachment(r.Context(), file.ID, to.ID)
	}
	if err == nil {
		err = s.carryLinks(r, file, from, to)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Bijlage “"+file.Filename+"” is verplaatst naar “"+noteTitle(to)+"”.")
	redirect(w, r, noteURL(from.ID))
}

// moveDestination is the note chosen on the move page. The same note or a
// link note is not a destination.
func (s *Server) moveDestination(r *http.Request, from store.Note) (store.Note, error) {
	to, err := s.store.Note(r.Context(), formID(r, "note"))
	if err == nil && (to.ID == from.ID || to.Kind == store.KindLinks) {
		err = fmt.Errorf("move attachment to note %d: %w", to.ID, store.ErrNotFound)
	}
	return to, err
}

// carryLinks takes the links to a moved file out of the old note and adds
// one at the end of the new note, but only when the old text had one.
func (s *Server) carryLinks(r *http.Request, file store.Attachment, from, to store.Note) error {
	if !strings.Contains(from.Content, fmt.Sprintf("](/files/%d/", file.ID)) {
		return nil
	}
	if err := s.saveContent(r, from, removeLinks(from.Content, file.ID)); err != nil {
		return err
	}
	return s.saveContent(r, to, appendLine(to.Content, attachmentLink(file)))
}

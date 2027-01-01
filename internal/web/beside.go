package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// besideURL is the page with two notes next to each other. The address
// names both, so a pair can be kept as a bookmark.
func besideURL(left, right int64) string {
	return fmt.Sprintf("%s/beside/%d", noteURL(left), right)
}

// besideChoice is the page to choose the note that opens next to From.
type besideChoice struct {
	From  store.Note
	Query string
	Notes []moveTarget
	path  trail
}

func (d besideChoice) crumbs() trail { return d.path }

// URL is where a chosen note opens.
func (d besideChoice) URL(note store.Note) string { return besideURL(d.From.ID, note.ID) }

// chooseBeside offers the most recently changed notes, or the ones that
// match the search.
func (s *Server) chooseBeside(w http.ResponseWriter, r *http.Request) {
	from, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	d := besideChoice{From: from, Query: strings.TrimSpace(r.URL.Query().Get("q"))}
	tree, err := s.store.Tree(r.Context())
	notes, notesErr := s.moveCandidates(r.Context(), d.Query)
	if err = errors.Join(err, notesErr, pairable(from)); err != nil {
		s.fail(w, r, err)
		return
	}
	d.path, d.Notes = noteCrumbs(tree, from), moveTargets(tree, notes, from.ID)
	s.render(w, r, "beside_choice", "Naast elkaar", d)
}

// pairable refuses link notes: their page is a list with its own buttons,
// which needs the whole width.
func pairable(note store.Note) error {
	if note.Kind == store.KindLinks {
		return fmt.Errorf("note %d is a link note: %w", note.ID, store.ErrNotFound)
	}
	return nil
}

// besidePage is two notes next to each other.
type besidePage struct {
	Sides []noteSide
	path  trail
}

func (d besidePage) crumbs() trail { return d.path }

// noteSide is one of the two notes. Form is set while it is being edited.
type noteSide struct {
	noteData
	Form  *noteForm
	Edit  string // opens the editor on this side
	Close string // the other note, on its own page
}

func (s *Server) showBeside(w http.ResponseWriter, r *http.Request) {
	left, right, err := s.besideNotes(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if left.ID == right.ID {
		redirect(w, r, noteURL(left.ID))
		return
	}
	d, err := s.besidePage(r, left, right)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	title := d.Sides[0].Title + " en " + d.Sides[1].Title
	s.renderInTopic(w, r, "beside", title, left.TopicID, d)
}

// besideNotes loads the two notes in the URL.
func (s *Server) besideNotes(r *http.Request) (left, right store.Note, err error) {
	leftID, err := pathID(r)
	rightID, rightErr := pathNumber(r, "other")
	if err = errors.Join(err, rightErr); err != nil {
		return left, right, err
	}
	left, err = s.store.Note(r.Context(), leftID)
	right, rightErr = s.store.Note(r.Context(), rightID)
	return left, right, errors.Join(err, rightErr, pairable(left), pairable(right))
}

// besidePage builds both sides; ?edit= says which note is being edited.
// Only one is at a time, so saving never loses text on the other side.
func (s *Server) besidePage(r *http.Request, left, right store.Note) (besidePage, error) {
	ctx, here := r.Context(), besideURL(left.ID, right.ID)
	tree, err := s.store.Tree(ctx)
	one, oneErr := s.noteSide(ctx, left, right, here)
	two, twoErr := s.noteSide(ctx, right, left, here)
	settings, settingsErr := s.loadSettings(ctx)
	if err = errors.Join(err, oneErr, twoErr, settingsErr); err != nil {
		return besidePage{}, err
	}
	d := besidePage{Sides: []noteSide{one, two}, path: crumbs(tree, left.TopicID, true)}
	for i, side := range d.Sides {
		if side.Note.ID == formID(r, "edit") {
			d.Sides[i].Form = &noteForm{Note: side.Note, Return: here + sideAnchor(side.Note),
				PreviewDelay: settings.PreviewSeconds * 1000}
		}
	}
	return d, nil
}

func (s *Server) noteSide(ctx context.Context, note, other store.Note, here string) (noteSide, error) {
	data, err := s.noteView(ctx, note)
	edit := fmt.Sprintf("%s?edit=%d%s", here, note.ID, sideAnchor(note))
	return noteSide{noteData: data, Edit: edit, Close: noteURL(other.ID)}, err
}

// sideAnchor keeps the note in view on a phone, where the second one is
// below the first.
func sideAnchor(note store.Note) string { return fmt.Sprintf("#notitie-%d", note.ID) }

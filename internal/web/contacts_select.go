package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/zmeel/notities/internal/contacts"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/store"
)

const nothingSelected = "Selecteer eerst een of meer contacten."

// contactsDelete is the page that asks whether the chosen contacts can go.
type contactsDelete struct {
	Contacts []store.Contact
	Back     string // the list they were chosen in

	path trail
}

func (d contactsDelete) crumbs() trail { return d.path }

// archiveContacts puts the notes of the chosen contacts in the archive. The
// contacts themselves stay on the server.
func (s *Server) archiveContacts(w http.ResponseWriter, r *http.Request) {
	archived, err := s.store.ArchiveNotes(r.Context(), formIDs(r, "id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if archived == 0 {
		s.setError(w, nothingSelected)
	} else {
		s.setFlash(w, countContacts(archived)+" gearchiveerd. In Synology en op je telefoon verandert er niets.")
	}
	redirect(w, r, localPath(r.FormValue("back"), archiveURL))
}

// confirmDeleteContacts shows which contacts are about to be deleted.
func (s *Server) confirmDeleteContacts(w http.ResponseWriter, r *http.Request) {
	page := contactsDelete{Back: localPath(r.FormValue("back"), "/")}
	chosen, err := s.liveContacts(r.Context(), parseIDs(r.Form["id"]))
	tree, treeErr := s.store.Tree(r.Context())
	if err = cmp.Or(err, treeErr); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(chosen) == 0 {
		s.setError(w, nothingSelected)
		redirect(w, r, page.Back)
		return
	}
	topicID := s.cfg.Contacts.Status().TopicID
	page.Contacts, page.path = chosen, topicCrumbs(tree, topicID)
	s.renderInTopic(w, r, "contacts_delete", "Contacten verwijderen", topicID, page)
}

// liveContacts returns those of the contacts that are on the server, by name.
func (s *Server) liveContacts(ctx context.Context, ids []int64) ([]store.Contact, error) {
	all, err := s.store.Contacts(ctx)
	var live []store.Contact
	for _, id := range ids {
		if contact, ok := all[id]; ok && !contact.Gone {
			live = append(live, contact)
		}
	}
	slices.SortFunc(live, func(a, b store.Contact) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return live, err
}

// deleteContacts deletes the chosen contacts on the server and archives
// their notes. It goes on when the browser stops waiting: many contacts take
// a while, and halfway is the worst place to stop.
func (s *Server) deleteContacts(w http.ResponseWriter, r *http.Request) {
	ids := formIDs(r, "id")
	deleted, err := s.cfg.Contacts.DeleteAll(context.WithoutCancel(r.Context()), ids)
	switch {
	case err != nil:
		slog.Warn("delete contacts on the server", "deleted", deleted, "chosen", len(ids), "error", err)
		s.setError(w, fmt.Sprintf("%d van de %d contacten verwijderd. ", deleted, len(ids))+keptProblem(err))
	case deleted == 0:
		s.setError(w, nothingSelected)
	default:
		s.setFlash(w, countContacts(deleted)+" verwijderd uit Synology en naar het archief verplaatst. Bij Geschiedenis van een contact kun je het terugzetten.")
	}
	redirect(w, r, localPath(r.FormValue("back"), "/"))
}

// keptProblem explains why some contacts are still there.
func keptProblem(err error) string {
	var refused *contacts.ReadOnlyError
	switch {
	case errors.As(err, &refused) && refused.Book != "":
		return "Synology weigert dit in het adresboek " + refused.Book + "."
	case errors.Is(err, dav.ErrReadOnly):
		return "Synology laat deze gebruiker het adresboek alleen lezen."
	case errors.Is(err, dav.ErrChanged), errors.Is(err, dav.ErrGone), errors.Is(err, store.ErrNotFound):
		return "De rest is intussen ergens anders gewijzigd of verwijderd. Klik op Nu bijwerken en probeer het opnieuw."
	}
	return syncProblem(err, "NOTITIES_CONTACTS")
}

func countContacts(count int) string {
	if count == 1 {
		return "1 contact"
	}
	return fmt.Sprintf("%d contacten", count)
}

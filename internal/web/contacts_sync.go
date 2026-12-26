package web

import (
	"crypto/tls"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/zmeel/notities/internal/carddav"
	"github.com/zmeel/notities/internal/store"
)

// contactSync says how the last sync went.
type contactSync struct {
	Last    time.Time
	Problem string
}

// contactSync returns how the last sync went, for the topic where new
// contacts arrive.
func (s *Server) contactSync(topicID int64) *contactSync {
	if s.cfg.Contacts == nil {
		return nil
	}
	status := s.cfg.Contacts.Status()
	if status.TopicID != topicID {
		return nil
	}
	return &contactSync{Last: status.Last, Problem: syncProblem(status.Err)}
}

// syncContacts fetches the changes from the server now.
func (s *Server) syncContacts(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Contacts == nil {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	// The page shows a problem itself, so there is no message for it here.
	if err := s.cfg.Contacts.Sync(r.Context()); err != nil {
		slog.Error("sync contacts", "error", err)
	} else {
		s.setFlash(w, "De contacten zijn bijgewerkt.")
	}
	redirect(w, r, topicURL(s.cfg.Contacts.Status().TopicID))
}

// syncProblem explains in plain words why the last sync failed.
func syncProblem(err error) string {
	var certificate *tls.CertificateVerificationError
	switch {
	case err == nil:
		return ""
	case errors.Is(err, carddav.ErrLogin):
		return "Synology weigert de naam of het wachtwoord. Controleer die in .env. Notities probeert het pas weer als je op Nu bijwerken klikt, zodat de NAS het adres niet blokkeert."
	case errors.Is(err, carddav.ErrRedirect):
		return "De NAS stuurt dit adres door, bijvoorbeeld van http naar https. Zet het nieuwe adres in .env."
	case errors.Is(err, carddav.ErrNoBooks):
		return "Op dit CardDAV-adres staat geen adresboek. Kopieer het adres opnieuw uit Synology Contacts."
	case errors.As(err, &certificate):
		return "Het certificaat van de NAS klopt niet voor dit adres. Zet NOTITIES_CONTACTS_CERT_CHECK=off in .env als het adres in je eigen netwerk staat."
	}
	return "Bijwerken met Synology is niet gelukt. In het logboek van Notities staat waarom."
}

// keepsContact stops deleting a contact that is still on the server: it
// would be back after the next sync. It says so and returns true.
func (s *Server) keepsContact(w http.ResponseWriter, r *http.Request, note store.Note) bool {
	if !isContact(note) {
		return false
	}
	contact, err := s.store.Contact(r.Context(), note.ID)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	if contact.Gone {
		return false
	}
	s.setError(w, "Dit contact staat in Synology Contacts. Verwijder het daar; dan verdwijnt het hier ook.")
	redirect(w, r, noteURL(note.ID))
	return true
}

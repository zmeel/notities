package web

import (
	"context"
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/zmeel/notities/internal/dav"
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
	return &contactSync{Last: status.Last, Problem: syncProblem(status.Err, "NOTITIES_CONTACTS")}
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

// syncProblem explains in plain words why the last sync failed. The settings
// of this link start with env.
func syncProblem(err error, env string) string {
	if err == nil {
		return ""
	}
	return explainProblem(err, env)
}

func explainProblem(err error, env string) string {
	var certificate *tls.CertificateVerificationError
	var network net.Error
	switch {
	case errors.Is(err, dav.ErrLogin):
		return "Synology weigert de naam of het wachtwoord. Controleer die in .env. Notities probeert het pas weer als je op Nu bijwerken klikt, zodat de NAS het adres niet blokkeert."
	case errors.Is(err, dav.ErrRedirect):
		return "De NAS stuurt dit adres door, bijvoorbeeld van http naar https. Zet het nieuwe adres in .env."
	case errors.Is(err, dav.ErrNoBooks):
		return "Op dit CardDAV-adres staat geen adresboek. Kopieer het adres opnieuw uit Synology Contacts."
	case errors.Is(err, dav.ErrNoEvents):
		return "Op dit CalDAV-adres staat geen kalender. Kopieer het adres opnieuw uit Synology Calendar."
	case errors.As(err, &certificate):
		return "Het certificaat van de NAS klopt niet voor dit adres. Zet " + env + "_CERT_CHECK=off in .env als het adres in je eigen netwerk staat."
	case errors.As(err, &network):
		return "De NAS antwoordt niet op dit adres. Gebruik in .env het IP-adres van de NAS, niet je domeinnaam, en controleer of de firewall van DSM het toelaat."
	}
	return "De verbinding met Synology werkt niet. In het logboek van Notities staat waarom."
}

// deleteContact deletes a contact on the server and archives its note. It
// returns false for a note that is not on the server: that can go for good.
func (s *Server) deleteContact(w http.ResponseWriter, r *http.Request, note store.Note) bool {
	live, err := s.isLiveContact(r.Context(), note)
	if err != nil {
		s.fail(w, r, err)
		return true
	}
	if !live {
		return false
	}
	if s.cfg.Contacts == nil {
		s.setError(w, "Notities is niet verbonden met Synology Contacts. Verwijder dit contact daar.")
	} else if err := s.cfg.Contacts.Delete(r.Context(), note.ID); err != nil {
		s.setError(w, writeProblem(err))
	} else {
		s.setFlash(w, "Het contact is verwijderd uit Synology. De notitie staat in het archief; bij Geschiedenis kun je het contact terugzetten.")
	}
	redirect(w, r, noteURL(note.ID))
	return true
}

// isLiveContact reports whether a note is a contact that is on the server.
func (s *Server) isLiveContact(ctx context.Context, note store.Note) (bool, error) {
	if !isContact(note) {
		return false, nil
	}
	contact, err := s.store.Contact(ctx, note.ID)
	return !contact.Gone, err
}

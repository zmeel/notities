package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/store"
)

// Limits of what another app may send to the API.
const (
	maxAPIBody      = 16 << 10
	maxLogTitle     = 200
	maxLogText      = 1000
	logTimeFormat   = "2006-01-02 15:04:05"
	MinAPITokenSize = 20 // shorter tokens are refused at start-up
)

// logEntry is the JSON another app sends to POST /api/log.
type logEntry struct {
	Note string    `json:"note"` // title of the note; it is made when missing
	Text string    `json:"text"` // one line of text
	Time time.Time `json:"time"` // optional; when it happened
}

// apiRoutes are reached with a token instead of a session, so other apps,
// such as Move and Stap, can write to a note.
func (s *Server) apiRoutes(mux *http.ServeMux) {
	mux.Handle("POST /api/log", s.requireToken(http.HandlerFunc(s.apiLog)))
	mux.Handle("POST /api/links", s.requireToken(http.HandlerFunc(s.apiLinks)))
}

// requireToken lets a request through when it carries the API token as
// "Authorization: Bearer <token>". Without a configured token the API is off.
func (s *Server) requireToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.APIToken == "" {
			apiError(w, http.StatusNotFound, "De API staat uit. Zet NOTITIES_API_TOKEN om haar aan te zetten.")
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || subtle.ConstantTimeCompare([]byte(token), []byte(s.cfg.APIToken)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			apiError(w, http.StatusUnauthorized, "Geen geldig token.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// apiLog adds a line with the date and time to the end of a note.
func (s *Server) apiLog(w http.ResponseWriter, r *http.Request) {
	entry, problem := readLogEntry(w, r)
	if problem != "" {
		apiError(w, http.StatusBadRequest, problem)
		return
	}
	id, created, err := s.appendLog(r.Context(), entry)
	if err != nil {
		slog.Error("api log failed", "note", entry.Note, "error", err)
		apiError(w, http.StatusInternalServerError, "De regel kon niet worden opgeslagen.")
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"note": id, "url": noteURL(id)})
}

// readLogEntry reads and checks the JSON body. It returns a message for
// the other app when something is wrong.
func readLogEntry(w http.ResponseWriter, r *http.Request) (logEntry, string) {
	var entry logEntry
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAPIBody)).Decode(&entry); err != nil {
		return entry, "Stuur JSON zoals {\"note\": \"Inlogpogingen\", \"text\": \"...\"}."
	}
	entry.Note = strings.TrimSpace(entry.Note)
	entry.Text = strings.Join(strings.Fields(entry.Text), " ") // one line
	switch {
	case entry.Note == "" || entry.Text == "":
		return entry, "Zowel \"note\" als \"text\" is verplicht."
	case utf8.RuneCountInString(entry.Note) > maxLogTitle:
		return entry, "De titel in \"note\" is te lang."
	}
	entry.Text = cutRunes(entry.Text, maxLogText)
	return entry, ""
}

// appendLog finds the note by its title, makes it when it is missing and
// adds the line. The lock keeps two requests from both making the note.
func (s *Server) appendLog(ctx context.Context, entry logEntry) (id int64, created bool, err error) {
	s.logLock.Lock()
	defer s.logLock.Unlock()
	id, err = s.store.NoteIDByTitle(ctx, entry.Note)
	if errors.Is(err, store.ErrNotFound) {
		id, err = s.store.CreateNote(ctx, store.NoteInput{Title: entry.Note})
		created = true
	}
	if err != nil {
		return 0, false, err
	}
	return id, created, s.store.AppendLine(ctx, id, logLine(entry))
}

// logLine formats an entry as a list item: "- 2026-12-17 09:30:12 · text".
func logLine(entry logEntry) string {
	when := entry.Time
	if when.IsZero() {
		when = time.Now()
	}
	return "- " + when.Local().Format(logTimeFormat) + " · " + entry.Text
}

// cutRunes shortens text to at most n characters, marking the cut with "…".
func cutRunes(text string, n int) string {
	if utf8.RuneCountInString(text) <= n {
		return text
	}
	return string([]rune(text)[:n-1]) + "…"
}

// apiError answers with the problem as "error", and as "message" too, so the
// iPhone shortcut shows it the same way as a success.
func apiError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

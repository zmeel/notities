package web

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// Limits of what another app may send to the API.
const (
	maxAPIBody    = 16 << 10
	maxLogTitle   = 200
	maxLogText    = 1000
	logTimeFormat = "2006-01-02 15:04:05"
)

// logEntry is the JSON another app sends to POST /api/log.
type logEntry struct {
	Note string    `json:"note"` // title of the note; it is made when missing
	Text string    `json:"text"` // one line of text
	Time time.Time `json:"time"` // optional; when it happened
}

// apiRoutes are reached with a token instead of a session, so other apps,
// such as Move and Stap, can write to a note. Each route has its own
// tokens: a token that leaks only opens that route, and it can be replaced
// without touching the other apps.
func (s *Server) apiRoutes(mux *http.ServeMux) {
	logTokens := slices.DeleteFunc(slices.Clone(s.cfg.LogTokens), isEmpty)
	linksTokens := slices.DeleteFunc([]string{s.cfg.LinksToken}, isEmpty)
	mux.Handle("POST /api/log", requireToken(logTokens, "NOTITIES_LOG_TOKENS", http.HandlerFunc(s.apiLog)))
	mux.Handle("POST /api/links", requireToken(linksTokens, "NOTITIES_LINKS_TOKEN", http.HandlerFunc(s.apiLinks)))
}

func isEmpty(text string) bool { return text == "" }

// requireToken lets a request through when it carries one of the tokens as
// "Authorization: Bearer <token>". Without tokens the route is off.
func requireToken(tokens []string, setting string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(tokens) == 0 {
			apiError(w, http.StatusNotFound, "Deze API staat uit. Zet "+setting+" om haar aan te zetten.")
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !knownToken(tokens, token) {
			slog.Warn("api token refused", "path", r.URL.Path, "from", clientIP(r))
			w.Header().Set("WWW-Authenticate", "Bearer")
			apiError(w, http.StatusUnauthorized, "Geen geldig token.")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// knownToken compares the token with all tokens in constant time, so the
// answer time does not tell how much of a token was right.
func knownToken(tokens []string, token string) bool {
	known := 0
	for _, t := range tokens {
		known |= subtle.ConstantTimeCompare([]byte(token), []byte(t))
	}
	return known == 1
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
		status, message := logProblem(entry.Note, err)
		apiError(w, status, message)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"note": id, "url": noteURL(id)})
}

// logProblem explains why a line could not be added.
func logProblem(note string, err error) (int, string) {
	if errors.Is(err, errNotALogNote) {
		return http.StatusConflict, "Er is al een gewone notitie met de titel \"" + note +
			"\". Via de API komen regels alleen in notities die de API zelf heeft gemaakt; kies een andere titel."
	}
	slog.Error("api log failed", "note", note, "error", err)
	return http.StatusInternalServerError, "De regel kon niet worden opgeslagen."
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

// errNotALogNote means the title belongs to one of the user's own notes.
var errNotALogNote = errors.New("the note was not made by the API")

// appendLog finds the log note by its title, makes it when it is missing
// and adds the line. Notes the user made are never written to, so a leaked
// token cannot change them. The lock keeps two requests from both making
// the note.
func (s *Server) appendLog(ctx context.Context, entry logEntry) (id int64, created bool, err error) {
	s.logLock.Lock()
	defer s.logLock.Unlock()
	id, err = s.store.LogNoteByTitle(ctx, entry.Note)
	if errors.Is(err, store.ErrNotFound) {
		id, created, err = s.createLogNote(ctx, entry.Note)
	}
	if err != nil {
		return 0, false, err
	}
	return id, created, s.store.PrependLine(ctx, id, logLine(entry))
}

// createLogNote makes a log note, unless the user has a note with that title.
func (s *Server) createLogNote(ctx context.Context, title string) (int64, bool, error) {
	_, err := s.store.NoteIDByTitle(ctx, title)
	if err == nil {
		return 0, false, errNotALogNote
	}
	if !errors.Is(err, store.ErrNotFound) {
		return 0, false, err
	}
	id, err := s.store.CreateLogNote(ctx, title)
	return id, err == nil, err
}

// logLine formats an entry as a list item: "- 2026-12-17 09:30:12 · text".
// The text comes from another app and may hold what a stranger typed, such
// as a user name on a login form, so it is shown as plain text: it cannot
// add links or images to the note.
func logLine(entry logEntry) string {
	when := entry.Time
	if when.IsZero() {
		when = time.Now()
	}
	return "- " + when.Local().Format(logTimeFormat) + " · " + markdown.EscapeText(entry.Text)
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

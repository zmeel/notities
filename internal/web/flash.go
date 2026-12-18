package web

import (
	"net/http"
	"net/url"
	"regexp"
	"time"
)

const flashCookie = "notities_flash"

// undoPath is the only action a flash may offer to undo: taking a note
// out of the archive again. The cookie is not signed, so its button must
// not be able to post anywhere else.
var undoPath = regexp.MustCompile(`^/notes/[0-9]+/archive$`)

// flash is a one-time message on the next page after an action. An error
// looks different from a success. Undo offers to reverse the action with
// one click, such as taking a note out of the archive again.
type flash struct {
	Text  string
	Error bool
	Undo  *undoAction
}

// undoAction is a form post that reverses the action of a flash.
type undoAction struct {
	URL   string
	Value string
	Label string
}

// setFlash stores a message to show once on the next page.
func (s *Server) setFlash(w http.ResponseWriter, text string) {
	s.writeFlash(w, flash{Text: text})
}

// setError stores a message about something that did not work.
func (s *Server) setError(w http.ResponseWriter, text string) {
	s.writeFlash(w, flash{Text: text, Error: true})
}

func (s *Server) writeFlash(w http.ResponseWriter, f flash) {
	values := url.Values{"text": {f.Text}}
	if f.Error {
		values.Set("error", "1")
	}
	if f.Undo != nil {
		values.Set("undo", f.Undo.URL)
		values.Set("undo_value", f.Undo.Value)
		values.Set("undo_label", f.Undo.Label)
	}
	http.SetCookie(w, s.cookie(flashCookie, url.QueryEscape(values.Encode()), time.Time{}))
}

// popFlash returns the stored message, if any, and removes it.
func (s *Server) popFlash(w http.ResponseWriter, r *http.Request) *flash {
	cookie, err := r.Cookie(s.cookieName(flashCookie))
	if err != nil {
		return nil
	}
	http.SetCookie(w, s.cookie(flashCookie, "", time.Unix(0, 0)))
	return parseFlash(cookie.Value)
}

func parseFlash(value string) *flash {
	decoded, err := url.QueryUnescape(value)
	if err != nil {
		return nil
	}
	values, err := url.ParseQuery(decoded)
	if err != nil || values.Get("text") == "" {
		return nil
	}
	f := &flash{Text: values.Get("text"), Error: values.Get("error") == "1"}
	if undo := values.Get("undo"); undoPath.MatchString(undo) {
		f.Undo = &undoAction{URL: undo, Value: values.Get("undo_value"), Label: values.Get("undo_label")}
	}
	return f
}

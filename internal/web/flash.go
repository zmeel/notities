package web

import (
	"net/http"
	"net/url"
	"time"
)

const flashCookie = "notities_flash"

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
func setFlash(w http.ResponseWriter, text string) {
	writeFlash(w, flash{Text: text})
}

// setError stores a message about something that did not work.
func setError(w http.ResponseWriter, text string) {
	writeFlash(w, flash{Text: text, Error: true})
}

func writeFlash(w http.ResponseWriter, f flash) {
	values := url.Values{"text": {f.Text}}
	if f.Error {
		values.Set("error", "1")
	}
	if f.Undo != nil {
		values.Set("undo", f.Undo.URL)
		values.Set("undo_value", f.Undo.Value)
		values.Set("undo_label", f.Undo.Label)
	}
	http.SetCookie(w, &http.Cookie{
		Name: flashCookie, Value: url.QueryEscape(values.Encode()), Path: "/",
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// popFlash returns the stored message, if any, and removes it.
func popFlash(w http.ResponseWriter, r *http.Request) *flash {
	cookie, err := r.Cookie(flashCookie)
	if err != nil {
		return nil
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Path: "/", Expires: time.Unix(0, 0), MaxAge: -1})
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
	if undo := values.Get("undo"); undo != "" {
		f.Undo = &undoAction{URL: localPath(undo, "/"), Value: values.Get("undo_value"), Label: values.Get("undo_label")}
	}
	return f
}

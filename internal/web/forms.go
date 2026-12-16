package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

const flashCookie = "notities_flash"

// setFlash stores a message to show once on the next page.
func setFlash(w http.ResponseWriter, message string) {
	http.SetCookie(w, &http.Cookie{
		Name:     flashCookie,
		Value:    url.QueryEscape(message),
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// popFlash returns the stored message, if any, and removes it.
func popFlash(w http.ResponseWriter, r *http.Request) string {
	cookie, err := r.Cookie(flashCookie)
	if err != nil {
		return ""
	}
	http.SetCookie(w, &http.Cookie{Name: flashCookie, Path: "/", Expires: time.Unix(0, 0), MaxAge: -1})
	message, err := url.QueryUnescape(cookie.Value)
	if err != nil {
		return ""
	}
	return message
}

// pathID reads a numeric id from the URL, such as {id} in /notes/{id}.
func pathID(r *http.Request) (int64, error) {
	return pathNumber(r, "id")
}

// pathNumber reads a positive number from a part of the URL pattern.
func pathNumber(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, store.ErrNotFound
	}
	return id, nil
}

// formID reads an optional id from a form or query value; "" and "0" give 0.
func formID(r *http.Request, name string) int64 {
	id, err := strconv.ParseInt(r.FormValue(name), 10, 64)
	if err != nil || id < 0 {
		return 0
	}
	return id
}

// formIDs reads all ids from a repeated form field, such as checkboxes.
func formIDs(r *http.Request, name string) []int64 {
	if err := r.ParseForm(); err != nil {
		return nil
	}
	var ids []int64
	for _, value := range r.PostForm[name] {
		if id, err := strconv.ParseInt(value, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// localPath accepts only paths on this site, so a form cannot send the
// user to another website after an action.
func localPath(path, fallback string) string {
	if strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "//") && !strings.Contains(path, "\\") {
		return path
	}
	return fallback
}

// splitPath turns "Huis/Tuin" into ["Huis", "Tuin"], ignoring empty parts.
func splitPath(path string) []string {
	var names []string
	for _, name := range strings.Split(path, "/") {
		if name = strings.TrimSpace(name); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// topicURL links to a topic, or to the unsorted notes for id 0.
func topicURL(id int64) string {
	if id == 0 {
		return "/unsorted"
	}
	return "/topics/" + strconv.FormatInt(id, 10)
}

func noteURL(id int64) string {
	return "/notes/" + strconv.FormatInt(id, 10)
}

package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Limits of a link sent to the API.
const (
	maxLinkLength    = 2000
	maxLinkComment   = 500
	linkExampleInAPI = `Stuur JSON zoals {"url": "https://…", "comment": "optioneel"}.`
)

// linkEntry is the JSON the iPhone shortcut sends to POST /api/links.
type linkEntry struct {
	URL     string `json:"url"`
	Comment string `json:"comment"`
	Title   string `json:"-"` // what the browser calls the page; it can be behind a login
}

// apiLinks saves a link in the link note "Nieuwe links", with a preview of
// the page. It answers with the title, so the shortcut can show it.
func (s *Server) apiLinks(w http.ResponseWriter, r *http.Request) {
	entry, problem := readLinkEntry(w, r)
	if problem != "" {
		apiError(w, http.StatusBadRequest, problem)
		return
	}
	title, added, err := s.saveLink(r.Context(), entry)
	if err != nil {
		slog.Error("api link failed", "error", err)
		apiError(w, http.StatusInternalServerError, "De link kon niet worden bewaard.")
		return
	}
	status, message := http.StatusCreated, "Bewaard in Notities: "+title
	if !added {
		status, message = http.StatusOK, "Deze link stond al in Notities: "+title
	}
	writeJSON(w, status, map[string]string{"title": title, "message": message})
}

// readLinkEntry reads and checks the JSON body. It returns a message for
// the shortcut when something is wrong.
func readLinkEntry(w http.ResponseWriter, r *http.Request) (linkEntry, string) {
	var entry linkEntry
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAPIBody)).Decode(&entry); err != nil {
		return entry, linkExampleInAPI
	}
	entry.URL = firstWebAddress(entry.URL)
	if entry.URL == "" {
		return entry, "Er staat geen webadres (http of https) in \"url\". " + linkExampleInAPI
	}
	entry.Comment = cutRunes(strings.Join(strings.Fields(entry.Comment), " "), maxLinkComment)
	return entry, ""
}

// firstWebAddress finds the first http or https address in the text, since
// some apps share a title together with the link. It returns "" when there
// is none, or when it is too long to be a real link.
func firstWebAddress(text string) string {
	candidate := regexp.MustCompile(`https?://[^\s<>"]+`).FindString(text)
	address, err := url.Parse(candidate)
	if err != nil || address.Host == "" || len(candidate) > maxLinkLength {
		return ""
	}
	return candidate
}

package web

import (
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"

	"github.com/zmeel/notities/internal/markdown"
)

const (
	addLinkPath    = "/links/add"
	maxLinkTitle   = 200
	maxTitleInNote = 80 // of the title in the message after saving
)

// linkForm is the page to save a link in the browser. The button for the
// bookmarks bar opens it with the address and title filled in.
type linkForm struct {
	URL     string
	Title   string // what the browser calls the page
	Comment string
	Tags    string
	Error   string
	Button  template.URL // empty when that button opened the page
}

func (linkForm) crumbs() trail { return trail{Steps: []crumb{{linkInboxTitle, "/links"}}} }

func readLinkForm(r *http.Request) linkForm {
	line := func(name string, limit int) string {
		return cutRunes(strings.Join(strings.Fields(r.FormValue(name)), " "), limit)
	}
	return linkForm{URL: strings.TrimSpace(r.FormValue("url")), Title: line("title", maxLinkTitle),
		Comment: line("comment", maxLinkComment), Tags: line("tags", maxLinkComment)}
}

func (s *Server) addLinkPage(w http.ResponseWriter, r *http.Request) {
	form := readLinkForm(r)
	if form.URL == "" {
		form.Button = s.bookmarkButton(r)
	}
	s.render(w, r, "link_add", "Link bewaren", form)
}

// bookmarkButton is the script behind the button for the bookmarks bar. It
// opens this page in a small window, or in the tab when that is blocked.
func (s *Server) bookmarkButton(r *http.Request) template.URL {
	scheme := "http"
	if s.cfg.SecureCookie {
		scheme = "https"
	}
	page := template.JSEscapeString(scheme + "://" + r.Host + addLinkPath)
	return template.URL(fmt.Sprintf("javascript:(function(){var u='%s?url='+encodeURIComponent(location.href)"+
		"+'&title='+encodeURIComponent(document.title);"+
		"if(!window.open(u,'_blank','width=560,height=720'))location.href=u})()", page))
}

// addLink saves the link from the form, and shows the inbox with it.
func (s *Server) addLink(w http.ResponseWriter, r *http.Request) {
	form := readLinkForm(r)
	entry, problem := form.entry()
	if problem != "" {
		form.Error = problem
		s.render(w, r, "link_add", "Link bewaren", form)
		return
	}
	title, added, err := s.saveLink(r.Context(), entry)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, savedMessage(cutRunes(title, maxTitleInNote), added, entry.Comment != ""))
	redirect(w, r, "/links")
}

// entry is the link to save, or a message when something is wrong.
func (f linkForm) entry() (linkEntry, string) {
	address := firstWebAddress(f.URL)
	if address == "" {
		return linkEntry{}, "Dit is geen webadres. Het begint met http:// of https://."
	}
	tags, bad := markdown.ReadTags(f.Tags)
	if bad != "" {
		return linkEntry{}, "“" + bad + "” kan geen tag zijn. Gebruik letters, cijfers, - en _."
	}
	comment := f.Comment
	for _, tag := range tags {
		comment += " #" + tag
	}
	return linkEntry{URL: address, Title: f.Title, Comment: strings.TrimSpace(comment)}, ""
}

func savedMessage(title string, added, commented bool) string {
	switch {
	case added:
		return "Bewaard in Notities: " + title
	case commented:
		return "Deze link stond al in Notities: " + title + ". Je opmerking en tags zijn niet toegevoegd."
	}
	return "Deze link stond al in Notities: " + title
}

// loginURL is where someone without a session goes. The page to save a link
// is remembered, so the link is not lost.
func loginURL(r *http.Request) string {
	if r.Method != http.MethodGet || r.URL.Path != addLinkPath {
		return "/login"
	}
	return "/login?back=" + url.QueryEscape(r.URL.RequestURI())
}

// pageAfterLogin reads that page from the address of the login page. Only
// this one page will do, so the address cannot lead to another website.
func pageAfterLogin(r *http.Request) string {
	back := r.URL.Query().Get("back")
	if strings.HasPrefix(back, addLinkPath+"?") {
		return back
	}
	return ""
}

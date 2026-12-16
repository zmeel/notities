package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

const recentLimit = 15

type homeData struct {
	Recent     []store.Note
	Notes      int // notes that are not archived
	LastChange time.Time
	Tasks      []taskItem // the first open tasks
	TaskCount  int        // all open tasks
}

// home shows the topics, open tasks, unsorted notes and recent changes.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	recent, err := s.store.RecentNotes(r.Context(), recentLimit)
	groups, tasksErr := s.openTasks(r.Context())
	p, baseErr := s.basePage(w, r)
	if err = errors.Join(err, tasksErr, baseErr); err != nil {
		s.fail(w, r, err)
		return
	}
	data := homeData{Recent: recent, Notes: p.Unsorted}
	for _, root := range p.Tree.Roots {
		data.Notes += root.TotalCount
	}
	if len(recent) > 0 {
		data.LastChange = recent[0].UpdatedAt
	}
	data.Tasks, data.TaskCount = firstTasks(groups, homeTaskLimit)
	p.Data = data
	s.execute(w, r, "home", "layout.html", p, http.StatusOK)
}

type unsortedData struct {
	Tags  []store.TagCount
	Tag   string
	Notes []store.Note
	Back  string
}

// unsorted lists notes without a topic, optionally only those with one tag.
func (s *Server) unsorted(w http.ResponseWriter, r *http.Request) {
	tag := strings.TrimSpace(r.URL.Query().Get("tag"))
	tags, err := s.store.UnsortedTags(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	notes, err := s.store.Notes(r.Context(), store.NoteFilter{Unsorted: true, Tag: tag})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	back := "/unsorted"
	if tag != "" {
		back += "?tag=" + url.QueryEscape(tag)
	}
	s.render(w, r, "unsorted", "Ongesorteerd", unsortedData{tags, tag, notes, back})
}

type searchData struct {
	Query   string
	TopicID int64
	Results []store.SearchResult
	Back    string
}

// search shows results for the query. With partial=1 only the result list
// is returned, for live search while typing.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	topicID := formID(r, "topic")
	results, err := s.store.Search(r.Context(), query, topicID)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := searchData{Query: query, TopicID: topicID, Results: results, Back: searchURL(r.URL.Query())}
	if r.URL.Query().Get("partial") == "1" {
		s.renderResults(w, r, data)
		return
	}
	s.renderSearchPage(w, r, data)
}

// searchURL is the address of the full search page for these parameters,
// used to come back after moving notes from the results.
func searchURL(params url.Values) string {
	params.Del("partial")
	return "/search?" + params.Encode()
}

func (s *Server) renderSearchPage(w http.ResponseWriter, r *http.Request, data searchData) {
	p, err := s.basePage(w, r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p.Title, p.Query, p.SearchTopic, p.Data = "Zoeken", data.Query, data.TopicID, data
	s.execute(w, r, "search", "layout.html", p, http.StatusOK)
}

// renderResults returns just the result list. It needs the topic tree to
// show where each note lives.
func (s *Server) renderResults(w http.ResponseWriter, r *http.Request, data searchData) {
	tree, err := s.store.Tree(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := &page{LoggedIn: true, Tree: tree, Data: data}
	s.execute(w, r, "search", "results", p, http.StatusOK)
}

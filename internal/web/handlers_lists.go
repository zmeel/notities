package web

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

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
	Links   []linkMatch        // links with the tags in the query
	Events  []eventMatch       // appointments in the calendar
	Files   []fileMatch        // attachments with the words
	Topics  []*store.TopicNode // topics whose name matches the query
	Roots   []*store.TopicNode // main topics with results, for the filter
	Back    string
}

// search shows results for the query. With partial=1 only the result list
// is returned, for live search on the search page; with quick=1 a short
// list for the panel under the search field on other pages.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	topicID := formID(r, "topic")
	results, err := s.store.Search(r.Context(), query, topicID)
	var tree *store.Tree
	if err == nil {
		tree, err = s.store.Tree(r.Context())
	}
	data := searchData{Query: query, TopicID: topicID, Results: results, Back: searchURL(r.URL.Query())}
	if err == nil {
		err = s.addMatches(r.Context(), tree, &data)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.showSearch(w, r, tree, data)
}

// addMatches adds what else matches the search besides notes.
func (s *Server) addMatches(ctx context.Context, tree *store.Tree, data *searchData) (err error) {
	data.Topics, data.Roots = matchingTopics(tree, data.Query, maxTopicMatches), resultRoots(tree, data.Results)
	if data.Links, err = s.matchingLinks(ctx, tree, data.Query, data.TopicID); err != nil {
		return err
	}
	if data.Files, err = s.matchingFiles(ctx, data.Query, data.TopicID); err != nil {
		return err
	}
	data.Events, err = s.matchingEvents(ctx, data.Query, data.TopicID)
	return err
}

// showSearch picks the full page, the result list or the quick list.
func (s *Server) showSearch(w http.ResponseWriter, r *http.Request, tree *store.Tree, data searchData) {
	switch {
	case r.URL.Query().Get("quick") == "1":
		data.Topics = data.Topics[:min(quickTopics, len(data.Topics))]
		data.Links = data.Links[:min(quickLinks, len(data.Links))]
		data.Events = data.Events[:min(quickEvents, len(data.Events))]
		data.Files = data.Files[:min(quickFiles, len(data.Files))]
		data.Results = data.Results[:min(quickNotes, len(data.Results))]
		s.execute(w, r, "search", "quick", &page{LoggedIn: true, Tree: tree, Data: data}, http.StatusOK)
	case r.URL.Query().Get("partial") == "1":
		s.execute(w, r, "search", "results", &page{LoggedIn: true, Tree: tree, Data: data}, http.StatusOK)
	default:
		s.renderSearchPage(w, r, data)
	}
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
	p.placeIn(data)
	s.execute(w, r, "search", "layout.html", p, http.StatusOK)
}

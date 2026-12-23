package web

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// tagLink replaces the tags of a link by those in the form.
func (s *Server) tagLink(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	tags, bad := markdown.ReadTags(r.FormValue("tags"))
	if err == nil && bad != "" {
		s.setError(w, "“"+bad+"” kan geen tag zijn. Gebruik letters, cijfers, - en _.")
		redirect(w, r, noteURL(id))
		return
	}
	if err == nil {
		err = s.editLinkNote(r.Context(), id, func(text string) (string, error) {
			return linknote.SetTags(text, r.FormValue("url"), tags)
		})
	}
	s.afterLinkChange(w, r, id, err, "De tags zijn bewaard.")
}

// linkMatch is a link in the search results, with the note it is in.
type linkMatch struct {
	linkCard
	Note store.Note
}

// matchingLinks returns the links with every tag in the query, the newest
// first. Other words must be in the title or comment. A query without tags
// gives no links: it finds the link notes themselves. With topicID set, only
// link notes in that topic and its subtopics count.
func (s *Server) matchingLinks(ctx context.Context, tree *store.Tree, query string, topicID int64) ([]linkMatch, error) {
	if len(markdown.Tags(query)) == 0 {
		return nil, nil
	}
	notes, err := s.store.LinkNotes(ctx)
	if err != nil {
		return nil, err
	}
	var found []linkMatch
	for _, note := range notes {
		if inTopic(tree, note.TopicID, topicID) {
			found = append(found, linksInNote(note, query)...)
		}
	}
	slices.SortStableFunc(found, func(a, b linkMatch) int {
		return cmp.Compare(b.Link.Added.Unix(), a.Link.Added.Unix())
	})
	return s.withPreviews(ctx, found)
}

// inTopic reports whether a topic is the wanted one or lies below it. No
// wanted topic means that every topic will do.
func inTopic(tree *store.Tree, id, wanted int64) bool {
	for node := tree.Node(id); node != nil && wanted != 0; node = node.Parent {
		if node.ID == wanted {
			return true
		}
	}
	return wanted == 0
}

func linksInNote(note store.Note, query string) []linkMatch {
	tags := markdown.Tags(query)
	words := slices.DeleteFunc(strings.Fields(strings.ToLower(query)), func(w string) bool { return strings.HasPrefix(w, "#") })
	links, _ := linknote.Parse(note.Content)
	var found []linkMatch
	for _, link := range slices.Backward(links) {
		text := strings.ToLower(link.Title + " " + link.Comment)
		missing := func(word string) bool { return !strings.Contains(text, word) }
		if link.HasTags(tags) && !slices.ContainsFunc(words, missing) {
			found = append(found, linkMatch{linkCard: linkCard{Link: link}, Note: note})
		}
	}
	return found
}

func (s *Server) withPreviews(ctx context.Context, found []linkMatch) ([]linkMatch, error) {
	links := make([]linknote.Link, len(found))
	for i, match := range found {
		links[i] = match.Link
	}
	previews, err := s.store.LinkPreviews(ctx, linkURLs(links))
	for i := range found {
		found[i].Preview = previews[found[i].Link.URL]
	}
	return found, err
}

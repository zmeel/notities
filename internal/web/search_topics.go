package web

import (
	"slices"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// Limits for the search page and the quick results under the search field.
const (
	maxTopicMatches = 5
	maxEventMatches = 10
	maxFileMatches  = 10
	quickTopics     = 3
	quickLinks      = 3
	quickEvents     = 3
	quickFiles      = 3
	quickNotes      = 6
)

// matchingTopics returns the topics whose name contains the query, names
// that start with it first, then the topics with the most notes.
func matchingTopics(tree *store.Tree, query string, limit int) []*store.TopicNode {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	var found []*store.TopicNode
	for _, node := range tree.Flat() {
		if strings.Contains(strings.ToLower(node.Name), query) {
			found = append(found, node)
		}
	}
	slices.SortStableFunc(found, func(a, b *store.TopicNode) int {
		return byTopicMatch(a, b, query)
	})
	return found[:min(limit, len(found))]
}

func byTopicMatch(a, b *store.TopicNode, query string) int {
	aStarts := strings.HasPrefix(strings.ToLower(a.Name), query)
	bStarts := strings.HasPrefix(strings.ToLower(b.Name), query)
	if aStarts != bStarts {
		if aStarts {
			return -1
		}
		return 1
	}
	return b.TotalCount - a.TotalCount
}

// resultRoots returns the main topics that hold at least one result, in
// the order of the tree, for the filter above the results.
func resultRoots(tree *store.Tree, results []store.SearchResult) []*store.TopicNode {
	used := make(map[int64]bool)
	for _, result := range results {
		if root := mainTopic(tree, result.TopicID); root != nil {
			used[root.ID] = true
		}
	}
	var roots []*store.TopicNode
	for _, root := range tree.Roots {
		if used[root.ID] {
			roots = append(roots, root)
		}
	}
	return roots
}

// topicMatch is a topic in the search results: its mark and full path.
type topicMatch struct {
	Node *store.TopicNode
	Mark topicMark
	Path string
}

func newTopicMatch(tree *store.Tree, node *store.TopicNode) topicMatch {
	return topicMatch{Node: node, Mark: newTopicMark(tree, node.ID), Path: tree.PathName(node.ID)}
}

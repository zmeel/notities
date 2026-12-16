package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
)

// TopicNode is a topic together with its place in the topic tree.
type TopicNode struct {
	Topic
	Parent     *TopicNode
	Children   []*TopicNode
	Depth      int // 0 for top-level topics
	NoteCount  int // notes directly in this topic
	TotalCount int // notes in this topic and all its subtopics
}

// Tree holds all topics as a tree. Topics are few compared to notes,
// so the whole tree is loaded at once for every page.
type Tree struct {
	Roots []*TopicNode
	byID  map[int64]*TopicNode
}

// Tree loads all topics with their note counts. Archived notes are not counted.
func (s *Store) Tree(ctx context.Context) (*Tree, error) {
	topics, err := allTopics(ctx, s.db)
	if err != nil {
		return nil, err
	}
	counts, err := noteCountsByTopic(ctx, s.db)
	if err != nil {
		return nil, err
	}
	return buildTree(topics, counts), nil
}

func noteCountsByTopic(ctx context.Context, q querier) (map[int64]int, error) {
	const query = `SELECT topic_id, COUNT(*) FROM notes
		WHERE topic_id IS NOT NULL AND archived = 0 GROUP BY topic_id`
	rows, err := q.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("count notes per topic: %w", err)
	}
	defer rows.Close()
	counts := make(map[int64]int)
	for rows.Next() {
		var id int64
		var count int
		if err := rows.Scan(&id, &count); err != nil {
			return nil, fmt.Errorf("scan note count: %w", err)
		}
		counts[id] = count
	}
	return counts, rows.Err()
}

func buildTree(topics []Topic, counts map[int64]int) *Tree {
	tree := &Tree{byID: make(map[int64]*TopicNode, len(topics))}
	for _, topic := range topics {
		tree.byID[topic.ID] = &TopicNode{Topic: topic, NoteCount: counts[topic.ID]}
	}
	for _, topic := range topics {
		tree.attach(tree.byID[topic.ID])
	}
	finishLevel(tree.Roots, 0)
	return tree
}

// attach links a node to its parent, or makes it a root.
func (t *Tree) attach(node *TopicNode) {
	parent := t.byID[node.ParentID]
	if parent == nil {
		t.Roots = append(t.Roots, node)
		return
	}
	node.Parent = parent
	parent.Children = append(parent.Children, node)
}

// finishLevel sorts the nodes, sets their depth and total note counts,
// and returns the total number of notes below this level.
func finishLevel(nodes []*TopicNode, depth int) int {
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Position != nodes[j].Position {
			return nodes[i].Position < nodes[j].Position
		}
		return strings.ToLower(nodes[i].Name) < strings.ToLower(nodes[j].Name)
	})
	total := 0
	for _, node := range nodes {
		node.Depth = depth
		node.TotalCount = node.NoteCount + finishLevel(node.Children, depth+1)
		total += node.TotalCount
	}
	return total
}

// Node returns the node for a topic id, or nil.
func (t *Tree) Node(id int64) *TopicNode {
	return t.byID[id]
}

// Len returns the number of topics.
func (t *Tree) Len() int {
	return len(t.byID)
}

// Path returns the nodes from the top level down to the topic itself.
func (t *Tree) Path(id int64) []*TopicNode {
	var path []*TopicNode
	for node := t.byID[id]; node != nil; node = node.Parent {
		path = append([]*TopicNode{node}, path...)
	}
	return path
}

// PathName returns a readable path such as "Huis › Tuin", or "" for id 0.
func (t *Tree) PathName(id int64) string {
	names := make([]string, 0, 4)
	for _, node := range t.Path(id) {
		names = append(names, node.Name)
	}
	return strings.Join(names, " › ")
}

// Flat returns all nodes depth-first, in display order, for selection lists.
func (t *Tree) Flat() []*TopicNode {
	var flat []*TopicNode
	var walk func(nodes []*TopicNode)
	walk = func(nodes []*TopicNode) {
		for _, node := range nodes {
			flat = append(flat, node)
			walk(node.Children)
		}
	}
	walk(t.Roots)
	return flat
}

// IsInside reports whether topic id is ancestorID itself or one of its subtopics.
func (t *Tree) IsInside(id, ancestorID int64) bool {
	for node := t.byID[id]; node != nil; node = node.Parent {
		if node.ID == ancestorID {
			return true
		}
	}
	return false
}

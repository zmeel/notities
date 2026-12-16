package store

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
)

// Topics are listed alphabetically while all siblings have position 0.
// Once the user moves one, the whole level gets positions 1, 2, 3, ...
// and new topics join at the end instead of in alphabetical order.

// MoveTopic moves a topic one place up (delta -1) or down (delta 1) among
// its siblings. Moving past either end changes nothing.
func (s *Store) MoveTopic(ctx context.Context, id int64, delta int) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		topic, err := topicByID(ctx, tx, id)
		if err != nil {
			return err
		}
		siblings, err := orderedChildren(ctx, tx, topic.ParentID)
		if err != nil {
			return err
		}
		from := indexOfTopic(siblings, id)
		to := from + delta
		if to < 0 || to >= len(siblings) {
			return nil
		}
		siblings[from], siblings[to] = siblings[to], siblings[from]
		return numberTopics(ctx, tx, siblings)
	})
}

// SortTopicsByName puts the subtopics of parentID (0 for the top level)
// back in alphabetical order.
func (s *Store) SortTopicsByName(ctx context.Context, parentID int64) error {
	const reset = `UPDATE topics SET position = 0 WHERE parent_id IS ?`
	if _, err := s.db.ExecContext(ctx, reset, nullID(parentID)); err != nil {
		return fmt.Errorf("sort topics by name: %w", err)
	}
	return nil
}

// orderedChildren returns the subtopics of parentID in the order the
// sidebar shows them.
func orderedChildren(ctx context.Context, q querier, parentID int64) ([]Topic, error) {
	children, err := childTopics(ctx, q, parentID)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(children, func(i, j int) bool {
		if children[i].Position != children[j].Position {
			return children[i].Position < children[j].Position
		}
		return strings.ToLower(children[i].Name) < strings.ToLower(children[j].Name)
	})
	return children, nil
}

func indexOfTopic(topics []Topic, id int64) int {
	for i, topic := range topics {
		if topic.ID == id {
			return i
		}
	}
	return -1
}

func numberTopics(ctx context.Context, q querier, topics []Topic) error {
	for i, topic := range topics {
		const update = `UPDATE topics SET position = ? WHERE id = ?`
		if _, err := q.ExecContext(ctx, update, i+1, topic.ID); err != nil {
			return fmt.Errorf("set position of topic %d: %w", topic.ID, err)
		}
	}
	return nil
}

// nextPosition is the position for a topic that joins parentID: at the end
// of a manually ordered level, or 0 in an alphabetical one.
func nextPosition(ctx context.Context, q querier, parentID int64) (int, error) {
	const query = `SELECT COALESCE(MAX(position), 0) FROM topics WHERE parent_id IS ?`
	var highest int
	if err := q.QueryRowContext(ctx, query, nullID(parentID)).Scan(&highest); err != nil {
		return 0, fmt.Errorf("find next topic position: %w", err)
	}
	if highest == 0 {
		return 0, nil
	}
	return highest + 1, nil
}

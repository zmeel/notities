package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Topic is a folder in the topic tree. ParentID 0 means a top-level topic.
type Topic struct {
	ID          int64
	ParentID    int64
	Name        string
	Description string
	Position    int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const topicColumns = `id, COALESCE(parent_id, 0), name, description, position, created_at, updated_at`

// rowScanner is satisfied by both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanTopic(row rowScanner) (Topic, error) {
	var t Topic
	var created, updated int64
	err := row.Scan(&t.ID, &t.ParentID, &t.Name, &t.Description, &t.Position, &created, &updated)
	t.CreatedAt, t.UpdatedAt = unix(created), unix(updated)
	return t, err
}

// Topic returns one topic, or ErrNotFound.
func (s *Store) Topic(ctx context.Context, id int64) (Topic, error) {
	return topicByID(ctx, s.db, id)
}

func topicByID(ctx context.Context, q querier, id int64) (Topic, error) {
	row := q.QueryRowContext(ctx, `SELECT `+topicColumns+` FROM topics WHERE id = ?`, id)
	topic, err := scanTopic(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Topic{}, ErrNotFound
	}
	if err != nil {
		return Topic{}, fmt.Errorf("load topic %d: %w", id, err)
	}
	return topic, nil
}

// allTopics returns every topic, in creation order.
func allTopics(ctx context.Context, q querier) ([]Topic, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+topicColumns+` FROM topics ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list topics: %w", err)
	}
	defer rows.Close()
	var topics []Topic
	for rows.Next() {
		topic, err := scanTopic(rows)
		if err != nil {
			return nil, fmt.Errorf("scan topic: %w", err)
		}
		topics = append(topics, topic)
	}
	return topics, rows.Err()
}

// CreateTopic adds a topic below parentID (0 for top level) and returns its id.
func (s *Store) CreateTopic(ctx context.Context, parentID int64, name, description string) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = createTopic(ctx, tx, parentID, name, description)
		return err
	})
	return id, err
}

func createTopic(ctx context.Context, q querier, parentID int64, name, description string) (int64, error) {
	name = strings.TrimSpace(name)
	if err := validateTopicName(ctx, q, parentID, name, 0); err != nil {
		return 0, err
	}
	position, err := nextPosition(ctx, q, parentID)
	if err != nil {
		return 0, err
	}
	const insert = `INSERT INTO topics (parent_id, name, description, position, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)`
	stamp := now()
	result, err := q.ExecContext(ctx, insert, nullID(parentID), name, description, position, stamp, stamp)
	if err != nil {
		return 0, fmt.Errorf("insert topic: %w", err)
	}
	return result.LastInsertId()
}

// validateTopicName checks that the name is not empty, that the parent exists
// and that no sibling (other than exceptID) already has the same name.
func validateTopicName(ctx context.Context, q querier, parentID int64, name string, exceptID int64) error {
	if name == "" {
		return ErrEmptyName
	}
	if parentID != 0 {
		if _, err := topicByID(ctx, q, parentID); err != nil {
			return fmt.Errorf("parent topic: %w", err)
		}
	}
	sibling, err := siblingByName(ctx, q, parentID, name)
	if err != nil {
		return err
	}
	if sibling != 0 && sibling != exceptID {
		return ErrDuplicateName
	}
	return nil
}

// siblingByName finds a topic with this name (ignoring case) below parentID.
// It returns 0 when there is none.
func siblingByName(ctx context.Context, q querier, parentID int64, name string) (int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, name FROM topics WHERE parent_id IS ?`, nullID(parentID))
	if err != nil {
		return 0, fmt.Errorf("list sibling topics: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var existing string
		if err := rows.Scan(&id, &existing); err != nil {
			return 0, fmt.Errorf("scan sibling topic: %w", err)
		}
		if strings.EqualFold(existing, name) {
			return id, nil
		}
	}
	return 0, rows.Err()
}

// UpdateTopic renames a topic, changes its description and moves it below
// parentID. A topic can never be moved below itself or its own subtopics.
func (s *Store) UpdateTopic(ctx context.Context, id, parentID int64, name, description string) error {
	name = strings.TrimSpace(name)
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if err := checkNoCycle(ctx, tx, id, parentID); err != nil {
			return err
		}
		if err := validateTopicName(ctx, tx, parentID, name, id); err != nil {
			return err
		}
		if err := joinParent(ctx, tx, id, parentID); err != nil {
			return err
		}
		const update = `UPDATE topics SET name = ?, description = ?, updated_at = ? WHERE id = ?`
		if _, err := tx.ExecContext(ctx, update, name, description, now(), id); err != nil {
			return fmt.Errorf("update topic %d: %w", id, err)
		}
		return nil
	})
}

// joinParent moves a topic below parentID, at the end of a manually ordered
// level. A topic that stays where it is keeps its place.
func joinParent(ctx context.Context, q querier, id, parentID int64) error {
	topic, err := topicByID(ctx, q, id)
	if err != nil || topic.ParentID == parentID {
		return err
	}
	position, err := nextPosition(ctx, q, parentID)
	if err != nil {
		return err
	}
	const update = `UPDATE topics SET parent_id = ?, position = ? WHERE id = ?`
	if _, err := q.ExecContext(ctx, update, nullID(parentID), position, id); err != nil {
		return fmt.Errorf("move topic %d: %w", id, err)
	}
	return nil
}

// checkNoCycle returns ErrCycle when newParentID is the topic itself or lies
// inside its subtree, and ErrNotFound when the topic does not exist.
func checkNoCycle(ctx context.Context, q querier, id, newParentID int64) error {
	topics, err := allTopics(ctx, q)
	if err != nil {
		return err
	}
	tree := buildTree(topics, nil)
	if tree.Node(id) == nil {
		return ErrNotFound
	}
	if newParentID != 0 && tree.IsInside(newParentID, id) {
		return ErrCycle
	}
	return nil
}

// TopicContents counts the notes and direct subtopics of a topic, so the
// user can see what moves when the topic is deleted.
func (s *Store) TopicContents(ctx context.Context, id int64) (notes, subtopics int, err error) {
	const query = `SELECT
		(SELECT COUNT(*) FROM notes WHERE topic_id = ?),
		(SELECT COUNT(*) FROM topics WHERE parent_id = ?)`
	err = s.db.QueryRowContext(ctx, query, id, id).Scan(&notes, &subtopics)
	if err != nil {
		return 0, 0, fmt.Errorf("count contents of topic %d: %w", id, err)
	}
	return notes, subtopics, nil
}

// DeleteTopic removes a topic. Its notes and subtopics move up to the parent
// (or to unsorted and the top level), so no note is ever lost.
func (s *Store) DeleteTopic(ctx context.Context, id int64) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		topic, err := topicByID(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := moveChildTopicsUp(ctx, tx, topic); err != nil {
			return err
		}
		const moveNotes = `UPDATE notes SET topic_id = ? WHERE topic_id = ?`
		if _, err := tx.ExecContext(ctx, moveNotes, nullID(topic.ParentID), id); err != nil {
			return fmt.Errorf("move notes of topic %d: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM topics WHERE id = ?`, id); err != nil {
			return fmt.Errorf("delete topic %d: %w", id, err)
		}
		return nil
	})
}

// moveChildTopicsUp gives the subtopics of topic the topic's own parent,
// renaming them when the new parent already has a topic with that name.
func moveChildTopicsUp(ctx context.Context, q querier, topic Topic) error {
	children, err := orderedChildren(ctx, q, topic.ID)
	if err != nil {
		return err
	}
	for _, child := range children {
		name, err := freeName(ctx, q, topic.ParentID, child.Name)
		if err != nil {
			return err
		}
		const rename = `UPDATE topics SET name = ? WHERE id = ?`
		if _, err := q.ExecContext(ctx, rename, name, child.ID); err != nil {
			return fmt.Errorf("rename topic %d: %w", child.ID, err)
		}
		if err := joinParent(ctx, q, child.ID, topic.ParentID); err != nil {
			return err
		}
	}
	return nil
}

func childTopics(ctx context.Context, q querier, parentID int64) ([]Topic, error) {
	topics, err := allTopics(ctx, q)
	if err != nil {
		return nil, err
	}
	var children []Topic
	for _, topic := range topics {
		if topic.ParentID == parentID {
			children = append(children, topic)
		}
	}
	return children, nil
}

// freeName returns name, or "name (2)", "name (3)", ... when the name is
// already used below parentID.
func freeName(ctx context.Context, q querier, parentID int64, name string) (string, error) {
	candidate := name
	for n := 2; ; n++ {
		existing, err := siblingByName(ctx, q, parentID, candidate)
		if err != nil || existing == 0 {
			return candidate, err
		}
		candidate = fmt.Sprintf("%s (%d)", name, n)
	}
}

// EnsureTopicPath returns the topic at the given path of names, such as
// ["Huis", "Tuin"], creating any topics that do not exist yet.
func (s *Store) EnsureTopicPath(ctx context.Context, names []string) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		var err error
		id, err = ensureTopicPath(ctx, tx, names)
		return err
	})
	return id, err
}

func ensureTopicPath(ctx context.Context, q querier, names []string) (int64, error) {
	var parentID int64
	for _, name := range names {
		name = strings.TrimSpace(name)
		existing, err := siblingByName(ctx, q, parentID, name)
		if err != nil {
			return 0, err
		}
		if existing == 0 {
			existing, err = createTopic(ctx, q, parentID, name, "")
		}
		if err != nil {
			return 0, err
		}
		parentID = existing
	}
	return parentID, nil
}

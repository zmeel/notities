package store

import (
	"context"
	"database/sql"
	"fmt"
)

// NotesOfSubtopics returns, for each direct subtopic of the topic, up to
// limit active notes that are directly in that subtopic: pinned notes
// first, then the most recently changed. One query for all subtopics.
func (s *Store) NotesOfSubtopics(ctx context.Context, parentID int64, limit int) (map[int64][]Note, error) {
	query := `SELECT ` + noteColumns + ` FROM notes WHERE id IN (
		SELECT id FROM (SELECT id, ROW_NUMBER() OVER (PARTITION BY topic_id
			ORDER BY pinned DESC, updated_at DESC, id DESC) AS place
		FROM notes WHERE archived = 0
		AND topic_id IN (SELECT id FROM topics WHERE parent_id = ?))
		WHERE place <= ?)
		ORDER BY topic_id, pinned DESC, updated_at DESC, id DESC`
	notes, err := queryNotes(ctx, s.db, query, parentID, limit)
	if err != nil {
		return nil, fmt.Errorf("notes of subtopics of %d: %w", parentID, err)
	}
	byTopic := map[int64][]Note{}
	for _, note := range notes {
		byTopic[note.TopicID] = append(byTopic[note.TopicID], note)
	}
	return byTopic, nil
}

// FirstImagesInTopic returns the oldest image of every active note directly
// in the topic, by note id. Notes without an image are not in the map.
func (s *Store) FirstImagesInTopic(ctx context.Context, topicID int64) (map[int64]Attachment, error) {
	query := `SELECT ` + attachmentColumns + ` FROM attachments
		WHERE mime_type LIKE 'image/%'
		AND note_id IN (SELECT id FROM notes WHERE topic_id = ? AND archived = 0)
		ORDER BY created_at, id`
	rows, err := s.db.QueryContext(ctx, query, topicID)
	if err != nil {
		return nil, fmt.Errorf("images in topic %d: %w", topicID, err)
	}
	defer rows.Close()
	return firstPerNote(rows)
}

// firstPerNote keeps the first attachment of each note from the rows.
func firstPerNote(rows *sql.Rows) (map[int64]Attachment, error) {
	images := map[int64]Attachment{}
	for rows.Next() {
		image, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan image: %w", err)
		}
		if _, seen := images[image.NoteID]; !seen {
			images[image.NoteID] = image
		}
	}
	return images, rows.Err()
}

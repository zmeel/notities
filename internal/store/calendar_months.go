package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// KindMonth marks the note of a month in the calendar: its title is the
// month, its content is written by the user.
const KindMonth = "month"

// EnsureMonth returns the note of a month such as "2026-12", and makes it in
// the topic when it is not there.
func (s *Store) EnsureMonth(ctx context.Context, topicID int64, month, title string) (int64, error) {
	var id int64
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT note_id FROM calendar_months WHERE month = ?`, month).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			id, err = insertMonth(ctx, tx, topicID, month, title)
		}
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("make the note of a month: %w", err)
	}
	return id, nil
}

func insertMonth(ctx context.Context, q querier, topicID int64, month, title string) (int64, error) {
	if err := checkTopicExists(ctx, q, topicID); err != nil {
		return 0, err
	}
	id, err := insertNote(ctx, q, Note{TopicID: topicID, Title: title, Kind: KindMonth})
	if err != nil {
		return 0, err
	}
	_, err = q.ExecContext(ctx, `INSERT INTO calendar_months (note_id, month) VALUES (?, ?)`, id, month)
	return id, err
}

// MonthNotes returns the ids of the notes of months, by month.
func (s *Store) MonthNotes(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT month, note_id FROM calendar_months`)
	if err != nil {
		return nil, fmt.Errorf("list the notes of months: %w", err)
	}
	defer rows.Close()
	notes := map[string]int64{}
	for rows.Next() {
		var month string
		var id int64
		if err := rows.Scan(&month, &id); err != nil {
			return nil, fmt.Errorf("scan the note of a month: %w", err)
		}
		notes[month] = id
	}
	return notes, rows.Err()
}

// MonthOf returns the month of a note, such as "2026-12", or ErrNotFound.
func (s *Store) MonthOf(ctx context.Context, noteID int64) (string, error) {
	var month string
	err := s.db.QueryRowContext(ctx, `SELECT month FROM calendar_months WHERE note_id = ?`, noteID).Scan(&month)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("load the month of note %d: %w", noteID, err)
	}
	return month, nil
}

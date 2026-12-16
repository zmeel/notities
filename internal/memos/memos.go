package memos

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zmeel/notities/internal/markdown"
)

// Memo is one memo, ready to become a note. Comments and references are
// already written into Content.
type Memo struct {
	ID             int64
	UID            string
	CreatorID      int64
	Content        string
	Title          string // from the first H1 heading, as Memos found it
	Tags           []string
	Pinned         bool
	Archived       bool
	HasAttachments bool
	Created        time.Time
	Updated        time.Time

	comments   []*Memo
	references []*Memo
}

// payload is the part of memo.payload (JSON) that the importer uses.
type payload struct {
	Tags     []string `json:"tags"`
	Property struct {
		Title string `json:"title"`
	} `json:"property"`
}

// loadMemos reads every memo of every user, oldest first. All memos are
// needed because comments and references can cross users.
func (s *Source) loadMemos(ctx context.Context) ([]*Memo, error) {
	const query = `SELECT id, uid, creator_id, created_ts, updated_ts,
		row_status = 'ARCHIVED', content, pinned, payload
		FROM memo ORDER BY created_ts, id`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read memos: %w", err)
	}
	defer rows.Close()
	var memos []*Memo
	for rows.Next() {
		memo, err := scanMemo(rows)
		if err != nil {
			return nil, fmt.Errorf("read memo: %w", err)
		}
		memos = append(memos, memo)
	}
	return memos, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanMemo(row rowScanner) (*Memo, error) {
	var m Memo
	var created, updated int64
	var rawPayload string
	err := row.Scan(&m.ID, &m.UID, &m.CreatorID, &created, &updated,
		&m.Archived, &m.Content, &m.Pinned, &rawPayload)
	if err != nil {
		return nil, err
	}
	m.Created, m.Updated = time.Unix(created, 0), time.Unix(updated, 0)
	m.Title, m.Tags = readPayload(rawPayload, m.Content)
	return &m, nil
}

// readPayload returns the title and tags Memos stored for a memo. When the
// payload has no tags, they are read from the text instead.
func readPayload(raw, content string) (title string, tags []string) {
	var p payload
	_ = json.Unmarshal([]byte(raw), &p) // a broken payload just means no extras
	if len(p.Tags) == 0 {
		p.Tags = markdown.Tags(content)
	}
	return p.Property.Title, p.Tags
}

// displayTitle is the title the memo gets as a note.
func (m *Memo) displayTitle() string {
	return markdown.DisplayTitle(m.Title, m.Content)
}

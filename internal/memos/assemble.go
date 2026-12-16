package memos

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// Relation types in memo_relation.
const (
	relationComment   = "COMMENT"
	relationReference = "REFERENCE"
)

// Memos returns the memos of one user, with their comments and references
// written into the content. Comments themselves are not returned as memos.
func (s *Source) Memos(ctx context.Context, creatorID int64) ([]*Memo, error) {
	all, err := s.loadMemos(ctx)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*Memo, len(all))
	for _, memo := range all {
		byID[memo.ID] = memo
	}
	comments, err := s.linkRelations(ctx, byID)
	if err != nil {
		return nil, err
	}
	if err := s.markAttachments(ctx, byID); err != nil {
		return nil, err
	}
	return finishMemos(all, comments, creatorID), nil
}

// linkRelations attaches comments and references to their memos and
// returns the ids of the memos that are comments.
func (s *Source) linkRelations(ctx context.Context, byID map[int64]*Memo) (map[int64]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT memo_id, related_memo_id, type FROM memo_relation`)
	if err != nil {
		return nil, fmt.Errorf("read memo relations: %w", err)
	}
	defer rows.Close()
	comments := make(map[int64]bool)
	for rows.Next() {
		var from, to int64
		var kind string
		if err := rows.Scan(&from, &to, &kind); err != nil {
			return nil, fmt.Errorf("read memo relation: %w", err)
		}
		linkRelation(byID, from, to, kind, comments)
	}
	return comments, rows.Err()
}

// linkRelation records one relation. A comment is a memo pointing at the
// memo it reacts to; a reference is a memo pointing at another memo.
func linkRelation(byID map[int64]*Memo, from, to int64, kind string, comments map[int64]bool) {
	source, target := byID[from], byID[to]
	if source == nil || target == nil {
		return
	}
	switch kind {
	case relationComment:
		target.comments = append(target.comments, source)
		comments[from] = true
	case relationReference:
		source.references = append(source.references, target)
	}
}

func (s *Source) markAttachments(ctx context.Context, byID map[int64]*Memo) error {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT memo_id FROM attachment WHERE memo_id IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("read attachments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("read attachment: %w", err)
		}
		if memo := byID[id]; memo != nil {
			memo.HasAttachments = true
		}
	}
	return rows.Err()
}

// finishMemos keeps the memos of one user that are not comments, and writes
// their comments and references into the content.
func finishMemos(all []*Memo, comments map[int64]bool, creatorID int64) []*Memo {
	var result []*Memo
	for _, memo := range all {
		if memo.CreatorID != creatorID || comments[memo.ID] {
			continue
		}
		memo.Content = memo.Content + commentSection(memo.comments) + referenceLine(memo.references)
		result = append(result, memo)
	}
	return result
}

// commentSection writes comments below the memo, oldest first, each with its date.
func commentSection(comments []*Memo) string {
	if len(comments) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n\n## Reacties\n")
	for _, comment := range comments {
		fmt.Fprintf(&b, "\n**%s**\n%s\n", dutchDate(comment.Created), strings.TrimSpace(comment.Content))
	}
	return strings.TrimRight(b.String(), "\n")
}

// referenceLine writes "Zie ook: [[A]], [[B]]" for referenced memos.
func referenceLine(references []*Memo) string {
	if len(references) == 0 {
		return ""
	}
	links := make([]string, 0, len(references))
	for _, ref := range references {
		links = append(links, "[["+ref.displayTitle()+"]]")
	}
	return "\n\nZie ook: " + strings.Join(links, ", ")
}

var dutchMonths = [...]string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// dutchDate formats a time like "2 januari 2025, 14:03".
func dutchDate(t time.Time) string {
	t = t.Local()
	return fmt.Sprintf("%d %s %d, %s", t.Day(), dutchMonths[t.Month()-1], t.Year(), t.Format("15:04"))
}

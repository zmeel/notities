package memos

import (
	"context"
	"fmt"
	"sort"

	"github.com/zmeel/notities/internal/store"
)

// Creator is a Memos user with the number of memos they wrote.
type Creator struct {
	ID       int64
	Username string
	Memos    int
}

// Preview describes what an import would bring in, so the user can decide
// where tags go before anything is stored.
type Preview struct {
	Creators        []Creator // most memos first
	CreatorID       int64     // the user the numbers below are about
	Memos           int
	Archived        int
	Comments        int // comments that become part of a memo
	WithAttachments int // memos with one or more attachments
	Attachments     AttachmentCounts
	Untagged        int
	Tags            []store.TagCount // most used first
}

// Preview counts the memos of a user. With creatorID 0 it picks the user
// with the most memos.
func (s *Source) Preview(ctx context.Context, creatorID int64) (Preview, error) {
	creators, err := s.creators(ctx)
	if err != nil {
		return Preview{}, err
	}
	if creatorID == 0 && len(creators) > 0 {
		creatorID = creators[0].ID
	}
	preview, err := s.previewOf(ctx, creatorID)
	preview.Creators, preview.CreatorID = creators, creatorID
	return preview, err
}

func (s *Source) previewOf(ctx context.Context, creatorID int64) (Preview, error) {
	memos, err := s.Memos(ctx, creatorID)
	if err != nil {
		return Preview{}, err
	}
	attachments, err := s.attachments(ctx, owners(memos))
	if err != nil {
		return Preview{}, err
	}
	preview := countMemos(memos)
	preview.Attachments = s.countAttachments(attachments)
	return preview, nil
}

// creators lists users who wrote memos that are not comments.
func (s *Source) creators(ctx context.Context) ([]Creator, error) {
	const query = `SELECT user.id, user.username, COUNT(memo.id) FROM memo
		JOIN user ON user.id = memo.creator_id
		WHERE memo.id NOT IN (SELECT memo_id FROM memo_relation WHERE type = 'COMMENT')
		GROUP BY user.id ORDER BY COUNT(memo.id) DESC, user.id`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read memo users: %w", err)
	}
	defer rows.Close()
	var creators []Creator
	for rows.Next() {
		var c Creator
		if err := rows.Scan(&c.ID, &c.Username, &c.Memos); err != nil {
			return nil, fmt.Errorf("read memo user: %w", err)
		}
		creators = append(creators, c)
	}
	return creators, rows.Err()
}

func countMemos(memos []*Memo) Preview {
	var p Preview
	tagCounts := make(map[string]int)
	for _, memo := range memos {
		p.Memos++
		p.Comments += len(memo.comments)
		p.Archived += boolToInt(memo.Archived)
		p.WithAttachments += boolToInt(memo.HasAttachments)
		p.Untagged += boolToInt(len(memo.Tags) == 0)
		for _, tag := range memo.Tags {
			tagCounts[tag]++
		}
	}
	p.Tags = sortedTagCounts(tagCounts)
	return p
}

func sortedTagCounts(counts map[string]int) []store.TagCount {
	tags := make([]store.TagCount, 0, len(counts))
	for tag, count := range counts {
		tags = append(tags, store.TagCount{Tag: tag, Count: count})
	}
	sort.Slice(tags, func(i, j int) bool {
		if tags[i].Count != tags[j].Count {
			return tags[i].Count > tags[j].Count
		}
		return tags[i].Tag < tags[j].Tag
	})
	return tags
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

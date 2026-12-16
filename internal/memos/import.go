package memos

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/store"
)

// SuggestedPath proposes a topic path for a tag: "huis/tuin" becomes
// ["Huis", "Tuin"].
func SuggestedPath(tag string) []string {
	var path []string
	for _, part := range strings.Split(tag, "/") {
		if part = strings.TrimSpace(part); part != "" {
			path = append(path, capitalize(part))
		}
	}
	return path
}

func capitalize(word string) string {
	first, size := utf8.DecodeRuneInString(word)
	return string(unicode.ToUpper(first)) + word[size:]
}

// sourceName marks imported notes, so importing again skips them.
const sourceName = "memos"

// Target says which topic receives the memos with a certain tag.
type Target struct {
	TopicID int64    // an existing topic; 0 when not used
	NewPath []string // topic path to create or reuse, such as ["Huis", "Tuin"]
}

// Options control an import.
type Options struct {
	CreatorID    int64             // whose memos to import
	SkipArchived bool              // leave archived memos out
	Targets      map[string]Target // by tag; memos without a target stay unsorted
	Files        FileSaver         // keeps attachments; nil leaves them out
}

// Result tells how an import went.
type Result struct {
	Imported           int // new notes
	Existing           int // memos that were imported before, left untouched
	Attachments        int // new attachments
	SkippedAttachments int // attachments whose file was not available
}

// Import copies the memos of one user and their attachments into the
// store, in one transaction.
func Import(ctx context.Context, src *Source, st *store.Store, opts Options) (Result, error) {
	memos, err := src.Memos(ctx, opts.CreatorID)
	if err != nil {
		return Result{}, err
	}
	memos = withoutSkipped(memos, opts.SkipArchived)
	var result Result
	err = st.Import(ctx, func(im *store.Importer) error {
		topics := &topicResolver{importer: im, targets: opts.Targets, ids: map[string]int64{}}
		for _, memo := range memos {
			if err := importMemo(ctx, im, topics, memo, &result); err != nil {
				return err
			}
		}
		return importAttachments(ctx, src, im, opts.Files, memos, &result)
	})
	return result, err
}

func withoutSkipped(memos []*Memo, skipArchived bool) []*Memo {
	if !skipArchived {
		return memos
	}
	var kept []*Memo
	for _, memo := range memos {
		if !memo.Archived {
			kept = append(kept, memo)
		}
	}
	return kept
}

func importMemo(ctx context.Context, im *store.Importer, topics *topicResolver, memo *Memo, result *Result) error {
	topicID, err := topics.forTags(ctx, memo.Tags)
	if err != nil {
		return err
	}
	added, err := im.AddNote(ctx, toNote(memo, topicID))
	if err != nil {
		return err
	}
	if added {
		result.Imported++
	} else {
		result.Existing++
	}
	return nil
}

func toNote(memo *Memo, topicID int64) store.Note {
	return store.Note{
		TopicID:   topicID,
		Title:     memo.Title,
		Content:   memo.Content,
		Pinned:    memo.Pinned,
		Archived:  memo.Archived,
		Source:    sourceName,
		SourceID:  memo.UID,
		CreatedAt: memo.Created,
		UpdatedAt: memo.Updated,
		Tags:      memo.Tags,
	}
}

// topicResolver finds the topic for a memo from its tags, and creates
// topics only once even when many memos share a tag.
type topicResolver struct {
	importer *store.Importer
	targets  map[string]Target
	ids      map[string]int64
}

// forTags returns the topic of the first tag that has a target, or 0.
func (r *topicResolver) forTags(ctx context.Context, tags []string) (int64, error) {
	for _, tag := range tags {
		if target, ok := r.targets[tag]; ok {
			return r.resolve(ctx, tag, target)
		}
	}
	return 0, nil
}

func (r *topicResolver) resolve(ctx context.Context, tag string, target Target) (int64, error) {
	if id, done := r.ids[tag]; done {
		return id, nil
	}
	id := target.TopicID
	var err error
	if id != 0 {
		err = r.importer.CheckTopic(ctx, id)
	} else if len(target.NewPath) > 0 {
		id, err = r.importer.EnsureTopicPath(ctx, target.NewPath)
	}
	if err != nil {
		return 0, err
	}
	r.ids[tag] = id
	return id, nil
}

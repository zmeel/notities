package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode"

	"github.com/zmeel/notities/internal/markdown"
)

// Snippet markers surround matched words in SearchResult.Snippet.
// They are control characters, so they never occur in normal text and the
// web layer can safely turn them into <mark> after escaping the snippet.
const (
	SnippetStart = "\x01"
	SnippetEnd   = "\x02"
)

// SearchResult is a note found by Search, with a piece of matching text.
type SearchResult struct {
	Note
	Snippet string
}

// searchLimit keeps result pages short; refining the query is quicker
// than scrolling through hundreds of results.
const searchLimit = 100

// Search finds notes whose title or content contains every word of the query.
// Each word also matches longer words that start with it. With topicID set,
// only that topic and its subtopics are searched. A word with a "#" finds
// the notes with that tag; when there are none it counts as a normal word,
// so results also show while a tag is still being typed.
func (s *Store) Search(ctx context.Context, query string, topicID int64) ([]SearchResult, error) {
	if matchExpression(query) == "" {
		return nil, nil
	}
	tags := markdown.Tags(query)
	results, err := s.searchAll(ctx, query, topicID, tags)
	if err != nil || len(results) > 0 || len(tags) == 0 {
		return results, err
	}
	return s.searchAll(ctx, query, topicID, nil)
}

// searchAll searches the notes, and then the details of contacts, such as
// their phone numbers.
func (s *Store) searchAll(ctx context.Context, query string, topicID int64, tags []string) ([]SearchResult, error) {
	results, err := s.search(ctx, noteIndex(), matchExpression(query), topicID, tags)
	if err != nil {
		return nil, err
	}
	contacts, err := s.search(ctx, contactIndex(), contactMatch(query), topicID, tags)
	return mergeResults(results, contacts), err
}

// mergeResults adds the contacts that are not in the results yet. For one
// that is, a snippet with its details says more than an empty one.
func mergeResults(results, contacts []SearchResult) []SearchResult {
	place := make(map[int64]int, len(results))
	for i, result := range results {
		place[result.ID] = i
	}
	for _, contact := range contacts {
		i, known := place[contact.ID]
		if !known {
			results = append(results, contact)
		} else if results[i].Snippet == "" {
			results[i].Snippet = contact.Snippet
		}
	}
	return results
}

// searchIndex is a full-text table whose rows are notes by id.
type searchIndex struct {
	table   string
	column  int    // the column to take the snippet from
	weights string // of the columns, for the ranking
}

// noteIndex holds the notes. Titles weigh five times as much as content.
func noteIndex() searchIndex { return searchIndex{"notes_fts", 1, "5.0, 1.0"} }

func (s *Store) search(ctx context.Context, index searchIndex, match string, topicID int64, tags []string) ([]SearchResult, error) {
	sql, args := searchQuery(index, match, topicID, tags)
	rows, err := s.db.QueryContext(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("search notes: %w", err)
	}
	defer rows.Close()
	return scanSearchResults(rows)
}

func scanSearchResults(rows *sql.Rows) ([]SearchResult, error) {
	var results []SearchResult
	for rows.Next() {
		result, err := scanSearchResult(rows)
		if err != nil {
			return nil, fmt.Errorf("scan search result: %w", err)
		}
		results = append(results, result)
	}
	return results, rows.Err()
}

// inSubtree is the condition that a note is in a topic or its subtopics.
const inSubtree = `notes.topic_id IN (
	WITH RECURSIVE subtree(id) AS (
		SELECT ? UNION ALL
		SELECT topics.id FROM topics JOIN subtree ON topics.parent_id = subtree.id)
	SELECT id FROM subtree)`

// searchQuery builds the SQL for searching one index.
func searchQuery(index searchIndex, match string, topicID int64, tags []string) (string, []any) {
	query := index.selectNotes()
	args := []any{match}
	if topicID != 0 {
		query += ` AND ` + inSubtree
		args = append(args, topicID)
	}
	tagFilter, tagArgs := withTags(tags)
	query += tagFilter + ` ORDER BY rank LIMIT ?`
	return query, append(append(args, tagArgs...), searchLimit)
}

// selectNotes is the start of the query: the notes that match in the index.
// With "rank" the index sorts by itself, so only the notes that are shown
// get a snippet.
func (i searchIndex) selectNotes() string {
	return fmt.Sprintf(`SELECT %s, snippet(%[2]s, %[3]d, char(1), char(2), '…', 20)
		FROM %[2]s JOIN notes ON notes.id = %[2]s.rowid
		WHERE %[2]s MATCH ? AND rank MATCH 'bm25(%[4]s)'`, qualifiedNoteColumns, i.table, i.column, i.weights)
}

// withTags is the part of the query that asks for every one of the tags.
func withTags(tags []string) (string, []any) {
	const hasTag = ` AND notes.id IN (SELECT note_id FROM note_tags WHERE tag = ? COLLATE NOCASE)`
	args := make([]any, len(tags))
	for i, tag := range tags {
		args[i] = tag
	}
	return strings.Repeat(hasTag, len(tags)), args
}

// qualifiedNoteColumns is noteColumns with the table name, because the search
// query joins two tables that both have "title" and "content".
var qualifiedNoteColumns = strings.NewReplacer(
	"id, COALESCE(topic_id", "notes.id, COALESCE(notes.topic_id",
	"title, content,", "notes.title, notes.content,",
).Replace(noteColumns)

func scanSearchResult(rows rowScanner) (SearchResult, error) {
	var result SearchResult
	var created, updated int64
	var tags string
	n := &result.Note
	err := rows.Scan(&n.ID, &n.TopicID, &n.Title, &n.Content, &n.Pinned, &n.Archived,
		&n.Source, &n.SourceID, &created, &updated, &n.Columns, &n.Look, &n.Kind, &tags, &result.Snippet)
	n.CreatedAt, n.UpdatedAt = unix(created), unix(updated)
	n.Tags = strings.Fields(tags)
	return result, err
}

// matchExpression turns user input into a safe FTS5 query: every word is
// quoted (so characters like " or - have no special meaning) and gets a
// prefix wildcard. Words are combined with AND.
func matchExpression(query string) string { return strings.Join(matchTerms(query), " ") }

func matchTerms(query string) []string {
	words := strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, `"`+word+`"*`)
	}
	return terms
}

package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"unicode"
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
// only that topic and its subtopics are searched.
func (s *Store) Search(ctx context.Context, query string, topicID int64) ([]SearchResult, error) {
	match := matchExpression(query)
	if match == "" {
		return nil, nil
	}
	sql, args := searchQuery(match, topicID)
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

// searchQuery builds the SQL for Search. Titles weigh five times as much as
// content in the ranking.
func searchQuery(match string, topicID int64) (string, []any) {
	query := `SELECT ` + qualifiedNoteColumns + `,
			snippet(notes_fts, 1, char(1), char(2), '…', 20)
		FROM notes_fts JOIN notes ON notes.id = notes_fts.rowid
		WHERE notes_fts MATCH ?`
	args := []any{match}
	if topicID != 0 {
		query += ` AND notes.topic_id IN (
			WITH RECURSIVE subtree(id) AS (
				SELECT ? UNION ALL
				SELECT topics.id FROM topics JOIN subtree ON topics.parent_id = subtree.id)
			SELECT id FROM subtree)`
		args = append(args, topicID)
	}
	query += ` ORDER BY bm25(notes_fts, 5.0, 1.0) LIMIT ?`
	return query, append(args, searchLimit)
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
func matchExpression(query string) string {
	words := strings.FieldsFunc(query, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	terms := make([]string, 0, len(words))
	for _, word := range words {
		terms = append(terms, `"`+word+`"*`)
	}
	return strings.Join(terms, " ")
}

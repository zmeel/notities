package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// FileMatch is an attachment found by SearchFiles.
type FileMatch struct {
	Attachment
	Name    string // the file name, with snippet markers
	Page    int    // the first page with the words; 0 when there is none
	Snippet string // of that page; empty when only the name matches
}

// SearchFiles finds attachments with every word of the query, in the text or
// in the name. Files with all words in the name come first, then the newest.
// With topicID set, only notes in that topic and its subtopics count.
func (s *Store) SearchFiles(ctx context.Context, query string, topicID int64, limit int) ([]FileMatch, error) {
	terms := matchTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	sql, args := fileQuery(terms, topicID)
	files, err := queryAttachments(ctx, s.db, sql, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	matches := make([]FileMatch, len(files))
	for i, file := range files {
		if matches[i], err = s.fileMatch(ctx, file, terms); err != nil {
			return nil, err
		}
	}
	return matches, nil
}

func fileQuery(terms []string, topicID int64) (string, []any) {
	const hasTerm = ` AND (id IN (SELECT rowid FROM attachments_fts WHERE attachments_fts MATCH ?)
		OR sha256 IN (SELECT p.sha256 FROM file_pages_fts JOIN file_pages AS p ON p.id = file_pages_fts.rowid
			WHERE file_pages_fts MATCH ?))`
	query, args := `SELECT `+attachmentColumns+` FROM attachments WHERE `+notImage, []any{}
	for _, term := range terms {
		query += hasTerm
		args = append(args, term, term)
	}
	if topicID != 0 {
		query += ` AND note_id IN (SELECT id FROM notes WHERE ` + inSubtree + `)`
		args = append(args, topicID)
	}
	query += ` ORDER BY id IN (SELECT rowid FROM attachments_fts WHERE attachments_fts MATCH ?) DESC,
		created_at DESC, id DESC LIMIT ?`
	return query, append(args, strings.Join(terms, " "))
}

// fileMatch finds the words in the name of a file, and the page to show:
// the first with all words, or else the first with one of them.
func (s *Store) fileMatch(ctx context.Context, file Attachment, terms []string) (FileMatch, error) {
	m := FileMatch{Attachment: file, Name: file.Filename}
	const name = `SELECT highlight(attachments_fts, 0, char(1), char(2)) FROM attachments_fts
		WHERE attachments_fts MATCH ? AND rowid = ?`
	anyTerm := strings.Join(terms, " OR ")
	err := s.db.QueryRowContext(ctx, name, anyTerm, file.ID).Scan(&m.Name)
	for _, match := range []string{strings.Join(terms, " "), anyTerm} {
		if m.Page == 0 && m.Snippet == "" && (err == nil || errors.Is(err, sql.ErrNoRows)) {
			err = s.db.QueryRowContext(ctx, firstPage, match, file.SHA256, file.SHA256).Scan(&m.Page, &m.Snippet)
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return FileMatch{}, fmt.Errorf("search in a file: %w", err)
	}
	return m, nil
}

// firstPage finds the first page of a file with a match. The pages of a file
// are stored in one go, so their ids follow each other, and the index only
// has to look there.
const firstPage = `SELECT (SELECT number FROM file_pages WHERE id = file_pages_fts.rowid),
		snippet(file_pages_fts, 0, char(1), char(2), '…', 20)
	FROM file_pages_fts WHERE file_pages_fts MATCH ?
		AND rowid >= (SELECT MIN(id) FROM file_pages WHERE sha256 = ?)
		AND rowid <= (SELECT MAX(id) FROM file_pages WHERE sha256 = ?)
	ORDER BY rowid LIMIT 1`

package web

import (
	"context"
	"fmt"

	"github.com/zmeel/notities/internal/store"
)

// fileMatch is an attachment in the search results.
type fileMatch struct {
	store.FileMatch
	Note store.Note
	Kind string // such as "PDF"
	URL  string // of the file, at the page with the words
}

// matchingFiles returns the attachments that match a search.
func (s *Server) matchingFiles(ctx context.Context, query string, topicID int64) ([]fileMatch, error) {
	found, err := s.store.SearchFiles(ctx, query, topicID, maxFileMatches)
	if err != nil {
		return nil, err
	}
	matches := make([]fileMatch, len(found))
	for i, m := range found {
		note, err := s.store.Note(ctx, m.NoteID)
		if err != nil {
			return nil, err
		}
		matches[i] = fileMatch{FileMatch: m, Note: note, Kind: fileKind(m.Attachment), URL: attachmentURL(m.Attachment)}
		if m.Page > 0 {
			matches[i].URL += fmt.Sprintf("#page=%d", m.Page)
		}
	}
	return matches, nil
}

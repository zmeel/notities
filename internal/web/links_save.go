package web

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/linknote"
	"github.com/zmeel/notities/internal/linkpreview"
	"github.com/zmeel/notities/internal/store"
)

const (
	linkTopicName    = "Links"        // the topic of new link notes
	linkInboxTitle   = "Nieuwe links" // the link note that links from the phone go to
	linkFetchTimeout = 10 * time.Second
)

// saveLink adds a link to the inbox with a preview of its page. A link that
// a link note already has is not added again; added is false then.
func (s *Server) saveLink(ctx context.Context, entry linkEntry) (title string, added bool, err error) {
	if existing, found, err := s.savedLink(ctx, entry.URL); err != nil || found {
		return existing.Title, false, err
	}
	inbox, err := s.linkNoteNamed(ctx, linkInboxTitle)
	if err != nil {
		return "", false, err
	}
	preview := s.fetchPreview(ctx, entry.URL)
	if err := s.store.SaveLinkPreview(ctx, preview); err != nil {
		return "", false, err
	}
	title = cmp.Or(entry.Title, preview.Title, shortAddress(entry.URL))
	link := linknote.Link{URL: entry.URL, Title: title, Comment: entry.Comment, Added: time.Now()}
	err = s.store.EditContents(ctx, []int64{inbox}, func(texts []string) ([]string, error) {
		return []string{linknote.Append(texts[0], link)}, nil
	})
	return title, err == nil, err
}

// shortAddress names a page that gives no title of its own after its
// address, without "https://" and "www.": "github.com/golang/go".
func shortAddress(address string) string {
	short := address[strings.Index(address, "://")+len("://"):]
	return strings.TrimSuffix(strings.TrimPrefix(short, "www."), "/")
}

// savedLink looks for the link in all link notes.
func (s *Server) savedLink(ctx context.Context, address string) (linknote.Link, bool, error) {
	notes, err := s.store.LinkNotes(ctx)
	for _, note := range notes {
		if link, found := linknote.Find(note.Content, address); found {
			return link, true, err
		}
	}
	return linknote.Link{}, false, err
}

// linkNoteNamed returns the link note with this title, and makes it in the
// topic "Links" when it is missing. The lock keeps two requests from both
// making it.
func (s *Server) linkNoteNamed(ctx context.Context, title string) (int64, error) {
	s.linkLock.Lock()
	defer s.linkLock.Unlock()
	id, err := s.store.LinkNoteByTitle(ctx, title)
	if !errors.Is(err, store.ErrNotFound) {
		return id, err
	}
	topic, err := s.store.EnsureTopicPath(ctx, []string{linkTopicName})
	if err != nil {
		return 0, err
	}
	return s.store.CreateLinkNote(ctx, topic, title)
}

// fetchPreview reads the page behind a link. When the page cannot be read
// the preview only names the site: the link is saved all the same.
func (s *Server) fetchPreview(ctx context.Context, address string) store.LinkPreview {
	ctx, cancel := context.WithTimeout(ctx, linkFetchTimeout)
	defer cancel()
	page, err := s.fetcher.Page(ctx, address)
	if err != nil {
		slog.Warn("link preview failed", "url", address, "error", err)
	}
	preview := store.LinkPreview{URL: address, Title: page.Title, Description: page.Description, Site: page.Site}
	if preview.Site == "" {
		base, _ := url.Parse(address)
		preview.Site = linkpreview.SiteName(base)
	}
	if page.ImageURL != "" {
		preview.ImageSHA256, preview.ImageType = s.fetchLinkImage(ctx, page.ImageURL)
	}
	return preview
}

// fetchLinkImage stores the image of a page as a file. Without a usable
// image it returns empty strings.
func (s *Server) fetchLinkImage(ctx context.Context, address string) (hash, mimeType string) {
	data, mimeType, err := s.fetcher.Image(ctx, address)
	if err == nil {
		hash, _, err = s.files.Save(bytes.NewReader(data))
	}
	if err != nil {
		slog.Warn("link image failed", "url", address, "error", err)
		return "", ""
	}
	return hash, mimeType
}

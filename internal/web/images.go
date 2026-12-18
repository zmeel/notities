package web

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/zmeel/notities/internal/store"
)

const (
	imagesPerPage = 60   // images on the images page, and how many more each time
	maxShown      = 6000 // so a typed-in count cannot make one huge page
)

// imageBlock is an image together with the note it belongs to: an
// attachment, or a photo from the library that the note links to.
type imageBlock struct {
	URL   string    // the image itself, to see it large
	Thumb string    // a smaller version for a tile
	Time  time.Time // when the image came in, to show the newest first
	Note  store.Note
}

// fileBlock makes the block for an attachment.
func fileBlock(file store.Attachment, note store.Note) imageBlock {
	address := attachmentURL(file)
	return imageBlock{URL: address, Thumb: address, Time: file.CreatedAt, Note: note}
}

// imagesData is what the images page shows.
type imagesData struct {
	Images []imageBlock
	Total  int // images in all active notes
}

// More is how many images the "Meer afbeeldingen" link asks for, or 0
// when all are shown.
func (d imagesData) More() int {
	if len(d.Images) >= d.Total {
		return 0
	}
	return len(d.Images) + imagesPerPage
}

// images shows the images of all active notes, newest first. The "count"
// parameter says how many; "Meer afbeeldingen" asks for more.
func (s *Server) images(w http.ResponseWriter, r *http.Request) {
	data, err := s.loadImages(r.Context(), shownCount(r, imagesPerPage))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "images", "Afbeeldingen", data)
}

// shownCount reads how many images or photos to show from the "count"
// parameter: at least one page.
func shownCount(r *http.Request, perPage int) int {
	count, err := strconv.Atoi(r.URL.Query().Get("count"))
	if err != nil || count < perPage {
		return perPage
	}
	return min(count, maxShown)
}

// loadImages gathers the newest count images: attachments and linked photos.
func (s *Server) loadImages(ctx context.Context, count int) (imagesData, error) {
	files, total, err := s.attachedImages(ctx, count)
	if err != nil {
		return imagesData{}, err
	}
	linked, err := s.linkedPhotos(ctx)
	if err != nil {
		return imagesData{}, err
	}
	return imagesData{Images: newestFirst(files, linked, count), Total: total + len(linked)}, nil
}

// attachedImages returns the newest count image attachments, and how many
// there are in all.
func (s *Server) attachedImages(ctx context.Context, count int) ([]imageBlock, int, error) {
	total, err := s.store.CountImages(ctx)
	if err != nil {
		return nil, 0, err
	}
	files, err := s.store.Images(ctx, count)
	if err != nil {
		return nil, 0, err
	}
	images, err := s.withNotes(ctx, files)
	return images, total, err
}

// newestFirst puts two lists of images together, newest first, and keeps
// the first count.
func newestFirst(files, linked []imageBlock, count int) []imageBlock {
	all := slices.Concat(files, linked)
	slices.SortStableFunc(all, func(a, b imageBlock) int { return b.Time.Compare(a.Time) })
	return all[:min(count, len(all))]
}

// withNotes pairs each image with its note, for the title and the link.
func (s *Server) withNotes(ctx context.Context, files []store.Attachment) ([]imageBlock, error) {
	ids := make([]int64, len(files))
	for i, file := range files {
		ids[i] = file.NoteID
	}
	notes, err := s.store.NotesByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	images := make([]imageBlock, 0, len(files))
	for _, file := range files {
		if note, ok := notes[file.NoteID]; ok {
			images = append(images, fileBlock(file, note))
		}
	}
	return images, nil
}

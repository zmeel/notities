package web

import (
	"context"
	"net/http"
	"strconv"

	"github.com/zmeel/notities/internal/store"
)

const (
	imagesPerPage  = 60   // images on the images page, and how many more each time
	maxImagesShown = 6000 // so a typed-in count cannot make one huge page
)

// imageBlock is an image together with the note it belongs to.
type imageBlock struct {
	File store.Attachment
	Note store.Note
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
	data, err := s.loadImages(r.Context(), shownImages(r))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.render(w, r, "images", "Afbeeldingen", data)
}

// shownImages reads how many images to show: a whole number of pages.
func shownImages(r *http.Request) int {
	count, err := strconv.Atoi(r.URL.Query().Get("count"))
	if err != nil || count < imagesPerPage {
		return imagesPerPage
	}
	return min(count, maxImagesShown)
}

func (s *Server) loadImages(ctx context.Context, count int) (imagesData, error) {
	total, err := s.store.CountImages(ctx)
	if err != nil {
		return imagesData{}, err
	}
	files, err := s.store.Images(ctx, count)
	if err != nil {
		return imagesData{}, err
	}
	images, err := s.withNotes(ctx, files)
	return imagesData{Images: images, Total: total}, err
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
			images = append(images, imageBlock{File: file, Note: note})
		}
	}
	return images, nil
}

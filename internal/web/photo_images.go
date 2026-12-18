package web

import (
	"context"

	"github.com/zmeel/notities/internal/photos"
	"github.com/zmeel/notities/internal/store"
)

// linkedPhotos returns the photos from the library that active notes link
// to. A photo counts once per note; its time is the last change of the
// note, because that is when the link was likely made. Without a library
// there are none: the links could not be shown.
func (s *Server) linkedPhotos(ctx context.Context) ([]imageBlock, error) {
	if s.photos == nil {
		return nil, nil
	}
	notes, err := s.store.NotesContaining(ctx, "]("+photos.URLPrefix)
	if err != nil {
		return nil, err
	}
	var images []imageBlock
	for _, note := range notes {
		for _, p := range photos.Links(note.Content) {
			images = append(images, photoBlock(p, note))
		}
	}
	return images, nil
}

// photoBlock makes the block for a linked photo. The medium version is
// sharp enough for a tile and much lighter than the large one.
func photoBlock(p string, note store.Note) imageBlock {
	address := photos.URL(p)
	return imageBlock{URL: address, Thumb: address + "?size=medium", Time: note.UpdatedAt, Note: note}
}

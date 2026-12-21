package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/zmeel/notities/internal/photos"
)

const photosPerPage = 240 // photos in a folder page, and how many more each time

// photoRoutes serve the images page and the photo library.
func (s *Server) photoRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /images", s.images)
	mux.HandleFunc("GET /photos", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, photos.URLPrefix, http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET "+photos.URLPrefix+"{path...}", s.photo)
}

// photo shows a folder of the photo library as a page, or sends a photo.
func (s *Server) photo(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSuffix(r.PathValue("path"), "/")
	if s.photos == nil {
		s.photoNotFound(w, r)
		return
	}
	folder, err := s.photos.IsFolder(p)
	switch {
	case err != nil:
		s.photoNotFound(w, r)
	case folder:
		s.photoFolder(w, r, p)
	default:
		s.sendPhoto(w, r, p)
	}
}

func (s *Server) photoNotFound(w http.ResponseWriter, r *http.Request) {
	s.showError(w, r, http.StatusNotFound, "Deze foto of map bestaat niet (meer).")
}

// sendPhoto sends a photo. Without "size" it is the large version that
// Synology made, which every browser can show, also for HEIC photos.
func (s *Server) sendPhoto(w http.ResponseWriter, r *http.Request, p string) {
	file, kind, err := s.photos.Photo(p, photoSize(r.URL.Query().Get("size")))
	if err != nil {
		s.photoNotFound(w, r)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", info.ModTime(), file)
}

func photoSize(name string) photos.Size {
	switch name {
	case "small":
		return photos.Small
	case "medium":
		return photos.Medium
	case "original":
		return photos.Original
	}
	return photos.Large
}

// photoFolder shows the folders and photos in a folder, or with a period in
// the address the photos of those days. With picker=1 only the list is
// sent, for the dialog in the editor.
func (s *Server) photoFolder(w http.ResponseWriter, r *http.Request, p string) {
	s.photoDates.Wake() // so photos of today are there when someone filters
	folder, err := s.photos.Folder(p)
	if errors.Is(err, photos.ErrNotFound) {
		s.photoNotFound(w, r)
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	filter, err := s.loadPhotoFilter(r, p)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.showPhotoFolder(w, r, newPhotoFolderData(folder, filter, shownCount(r, photosPerPage)))
}

func (s *Server) showPhotoFolder(w http.ResponseWriter, r *http.Request, data photoFolderData) {
	data.Picker = r.URL.Query().Get("picker") == "1"
	if data.Picker {
		s.execute(w, r, "photos", "photo-folder", data, http.StatusOK)
		return
	}
	s.render(w, r, "photos", data.Name(), data)
}

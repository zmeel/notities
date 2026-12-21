package web

import (
	"strings"

	"github.com/zmeel/notities/internal/photos"
)

// photoFolderData is a folder of the photo library as a page, or as the
// list in the editor's dialog, where a click on a photo puts it in the text.
type photoFolderData struct {
	photos.Folder
	Shown  []photos.Entry // the photos on this page
	More   int            // the count for "Meer foto's"; 0 when all are shown
	Filter photoFilter    // when on, its photos show instead of the folder
	Picker bool
}

func newPhotoFolderData(folder photos.Folder, filter photoFilter, count int) photoFolderData {
	d := photoFolderData{Folder: folder, Filter: filter}
	d.Shown = folder.Photos[:min(count, len(folder.Photos))]
	if len(d.Shown) < len(folder.Photos) {
		d.More = count + photosPerPage
	}
	return d
}

// Name is the name of the folder, or "Photos" for the top.
func (d photoFolderData) Name() string {
	if d.Path == "" {
		return "Photos"
	}
	return d.Path[strings.LastIndex(d.Path, "/")+1:]
}

// Parents are the folders above this one, from the top of the library.
func (d photoFolderData) Parents() []photos.Entry {
	if d.Path == "" {
		return nil
	}
	parents := []photos.Entry{{Name: "Photos", Path: ""}}
	names := strings.Split(d.Path, "/")
	for i := range names[:len(names)-1] {
		parents = append(parents, photos.Entry{Name: names[i], Path: strings.Join(names[:i+1], "/")})
	}
	return parents
}

// crumbs leads from the images page through the folders above this one.
func (d photoFolderData) crumbs() trail {
	path := trail{Steps: []crumb{{"Afbeeldingen", "/images"}}}
	for _, parent := range d.Parents() {
		path = path.then(upLink{photos.URL(parent.Path), parent.Name})
	}
	return path
}

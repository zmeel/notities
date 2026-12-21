// Package photos reads a photo library on disk, such as the folder of
// Synology Photos, without ever writing to it. Synology keeps smaller JPEG
// versions of every photo in hidden @eaDir folders. The library uses those
// for tiles and for photos in notes, so HEIC photos show in every browser
// and pages stay light.
package photos

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"strings"
	"time"
)

// Size is a version of a photo.
type Size string

// The versions Synology Photos makes of each photo.
const (
	Original Size = ""
	Small    Size = "SM" // about 240 pixels: tiles in the picker
	Medium   Size = "M"  // about 320 pixels: tiles on a page
	Large    Size = "XL" // about 1280 pixels: a photo in a note
)

// ErrNotFound means there is no such photo or folder, or the path is not
// allowed: outside the library, hidden, or not a photo.
var ErrNotFound = errors.New("photo not found")

// contentTypes are the photos the library shows, by file extension. SVG is
// left out on purpose: it can carry scripts.
var contentTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".heic": "image/heic", ".heif": "image/heif",
}

// Library is a folder of photos, opened read-only. os.Root keeps every
// path inside it, also through "..", and through symbolic links.
type Library struct {
	root *os.Root
}

// Entry is a folder or a photo in the library.
type Entry struct {
	Name string
	Path string // from the top of the library, with "/" between folders
}

// Folder is what one folder of the library holds, sorted by name.
type Folder struct {
	Path    string // "" for the top of the library
	Folders []Entry
	Photos  []Entry
}

// Open opens the library in dir.
func Open(dir string) (*Library, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open photo library %s: %w", dir, err)
	}
	return &Library{root: root}, nil
}

// Close releases the library.
func (l *Library) Close() error {
	return l.root.Close()
}

// IsPhoto reports whether a file name is a photo the library shows.
func IsPhoto(name string) bool {
	_, ok := contentTypes[strings.ToLower(path.Ext(name))]
	return ok
}

// IsFolder reports whether p is a folder; false means it is a file.
func (l *Library) IsFolder(p string) (bool, error) {
	name, err := clean(p)
	if err != nil {
		return false, err
	}
	info, err := l.root.Stat(name)
	if err != nil {
		return false, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return info.IsDir(), nil
}

// Folder lists the folders and photos in folder p. Hidden entries, such as
// Synology's @eaDir and #recycle folders, are left out.
func (l *Library) Folder(p string) (Folder, error) {
	name, err := clean(p)
	if err != nil {
		return Folder{}, err
	}
	dir, err := l.root.Open(name)
	if err != nil {
		return Folder{}, fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	defer dir.Close()
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return Folder{}, fmt.Errorf("read photo folder %q: %w", p, err)
	}
	return sortedFolder(p, entries), nil
}

func sortedFolder(p string, entries []fs.DirEntry) Folder {
	folder := Folder{Path: p}
	for _, e := range entries {
		entry := Entry{Name: e.Name(), Path: path.Join(p, e.Name())}
		switch {
		case hidden(e.Name()):
		case e.IsDir():
			folder.Folders = append(folder.Folders, entry)
		case IsPhoto(e.Name()):
			folder.Photos = append(folder.Photos, entry)
		}
	}
	slices.SortFunc(folder.Folders, byName)
	slices.SortFunc(folder.Photos, byName)
	return folder
}

func byName(a, b Entry) int {
	return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
}

// File is a photo as the disk knows it. A photo that changed has another
// size or time.
type File struct {
	Path     string
	Size     int64
	Modified time.Time
}

// Files lists every photo in the library, in all folders. complete is false
// when a folder could not be read, so photos may be missing from the list.
func (l *Library) Files(ctx context.Context) (files []File, complete bool, err error) {
	complete = true
	err = fs.WalkDir(l.root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case ctx.Err() != nil:
			return ctx.Err()
		case err != nil && p == ".":
			return fmt.Errorf("read photo library: %w", err)
		case err != nil:
			slog.Warn("read photo folder", "path", p, "error", err)
			complete = false
		case p != "." && hidden(d.Name()) && d.IsDir():
			return fs.SkipDir
		case d.Type().IsRegular() && IsPhoto(p) && !hidden(d.Name()):
			files = appendFile(files, p, d)
		}
		return nil
	})
	return files, complete, err
}

// appendFile adds a photo; one that was just removed is left out.
func appendFile(files []File, p string, d fs.DirEntry) []File {
	info, err := d.Info()
	if err != nil {
		return files
	}
	return append(files, File{Path: p, Size: info.Size(), Modified: info.ModTime()})
}

// Photo opens photo p in the given size and returns its content type.
// When Synology made no such version, the original is opened instead.
func (l *Library) Photo(p string, size Size) (*os.File, string, error) {
	name, err := clean(p)
	if err != nil || !IsPhoto(name) {
		return nil, "", fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	if size != Original {
		if file, err := l.openFile(thumbnail(name, size)); err == nil {
			return file, "image/jpeg", nil
		}
	}
	file, err := l.openFile(name)
	return file, contentTypes[strings.ToLower(path.Ext(name))], err
}

// openFile opens a regular file; a folder or anything else is not found.
func (l *Library) openFile(name string) (*os.File, error) {
	file, err := l.root.Open(name)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return file, nil
}

// thumbnail is where Synology keeps a smaller version of a photo, such as
// "Reis/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_XL.jpg".
func thumbnail(name string, size Size) string {
	return path.Join(path.Dir(name), "@eaDir", path.Base(name), "SYNOPHOTO_THUMB_"+string(size)+".jpg")
}

// clean checks a path in the library: names separated by "/", no "..",
// and nothing hidden. "" is the top of the library.
func clean(p string) (string, error) {
	if p == "" {
		return ".", nil
	}
	if !fs.ValidPath(p) || slices.ContainsFunc(strings.Split(p, "/"), hidden) {
		return "", fmt.Errorf("%w: %s", ErrNotFound, p)
	}
	return p, nil
}

// hidden reports whether a name is hidden: Synology's @eaDir and #recycle
// folders, and files and folders whose name starts with a dot.
func hidden(name string) bool {
	return name == "" || strings.ContainsAny(name[:1], ".@#")
}

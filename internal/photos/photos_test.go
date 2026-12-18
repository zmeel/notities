package photos

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// testFiles are the files of a small library like Synology Photos keeps.
var testFiles = map[string]string{
	"Wandeling 2023/IMG_1.HEIC":                               "heic",
	"Wandeling 2023/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_XL.jpg": "groot",
	"Wandeling 2023/notities.txt":                             "tekst",
	"Wandeling 2023/.verborgen.jpg":                           "x",
	"familie/b.jpg":                                           "b",
	"Weekend (oud).png":                                       "png",
	"#recycle/weg.jpg":                                        "weg",
}

// testLibrary makes the library, with a link "uitweg" to a folder with a
// photo outside it.
func testLibrary(t *testing.T) *Library {
	t.Helper()
	dir, outside := t.TempDir(), t.TempDir()
	writeFiles(t, dir, testFiles)
	writeFiles(t, outside, map[string]string{"buiten.jpg": "x"})
	if err := os.Symlink(outside, filepath.Join(dir, "uitweg")); err != nil {
		t.Fatal(err)
	}
	library, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { library.Close() })
	return library
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func names(entries []Entry) []string {
	var list []string
	for _, e := range entries {
		list = append(list, e.Name)
	}
	return list
}

func TestFolder(t *testing.T) {
	l := testLibrary(t)
	top, err := l.Folder("")
	if err != nil || !slices.Equal(names(top.Folders), []string{"familie", "Wandeling 2023"}) ||
		!slices.Equal(names(top.Photos), []string{"Weekend (oud).png"}) {
		t.Errorf("top = %+v, %v", top, err)
	}
	trip, err := l.Folder("Wandeling 2023")
	if err != nil || len(trip.Folders) != 0 || !slices.Equal(names(trip.Photos), []string{"IMG_1.HEIC"}) ||
		trip.Photos[0].Path != "Wandeling 2023/IMG_1.HEIC" {
		t.Errorf("trip = %+v, %v", trip, err)
	}
}

func TestPhotoSizes(t *testing.T) {
	l := testLibrary(t)
	tests := []struct {
		size              Size
		content, wantType string
	}{
		{Large, "groot", "image/jpeg"},
		{Small, "heic", "image/heic"}, // no small version: the original
		{Original, "heic", "image/heic"},
	}
	for _, tt := range tests {
		content, kind := readPhoto(t, l, "Wandeling 2023/IMG_1.HEIC", tt.size)
		if content != tt.content || kind != tt.wantType {
			t.Errorf("size %q: %q as %s, want %q as %s", tt.size, content, kind, tt.content, tt.wantType)
		}
	}
}

func readPhoto(t *testing.T, l *Library, p string, size Size) (content, kind string) {
	t.Helper()
	file, kind, err := l.Photo(p, size)
	if err != nil {
		t.Fatalf("Photo(%q, %q): %v", p, size, err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data), kind
}

func TestLibraryStaysInside(t *testing.T) {
	l := testLibrary(t)
	for _, p := range []string{"../etc/passwd", "/etc/passwd", "uitweg/buiten.jpg",
		"Wandeling 2023/notities.txt", "Wandeling 2023/.verborgen.jpg", "#recycle/weg.jpg",
		"Wandeling 2023/@eaDir/IMG_1.HEIC/SYNOPHOTO_THUMB_XL.jpg", "familie", "bestaat/niet.jpg"} {
		if file, _, err := l.Photo(p, Original); !errors.Is(err, ErrNotFound) {
			file.Close()
			t.Errorf("Photo(%q) = %v, want ErrNotFound", p, err)
		}
	}
	for _, p := range []string{"..", "uitweg", "#recycle", "Wandeling 2023/@eaDir"} {
		if _, err := l.Folder(p); !errors.Is(err, ErrNotFound) {
			t.Errorf("Folder(%q) = %v, want ErrNotFound", p, err)
		}
	}
}

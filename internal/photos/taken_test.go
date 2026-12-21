package photos

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// takenFormat shows a moment in the tests below.
const takenFormat = "2006-01-02 15:04:05"

// copyTestPhoto puts a photo from testdata in the folder dir. Exif.jpg and
// exif.heic were taken on 2023-07-14 at 16:05:09; plain.jpg has no EXIF.
func copyTestPhoto(t *testing.T, dir, from, to string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", from))
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{to: string(data)})
}

func TestTaken(t *testing.T) {
	dir := t.TempDir()
	x, _ := newTestIndex(t, dir)
	changed := time.Date(2026, 12, 20, 10, 0, 0, 0, time.Local)
	for _, tc := range []struct{ from, name, want string }{
		{"exif.jpg", "IMG_20200101.jpg", "2023-07-14 16:05:09"},
		{"exif.heic", "reis/IMG_1.HEIC", "2023-07-14 16:05:09"},
		{"plain.jpg", "IMG-20240229-WA0001.jpg", "2024-02-29 00:00:00"},
		{"plain.jpg", "kaal.jpg", "2026-12-20 10:00:00"},
		{"plain.jpg", "kapot.heic", "2026-12-20 10:00:00"},
	} {
		copyTestPhoto(t, dir, tc.from, tc.name)
		taken, err := x.library.Taken(tc.name, changed)
		if got := taken.Format(takenFormat); err != nil || got != tc.want {
			t.Errorf("%s: taken %s (%v), want %s", tc.name, got, err, tc.want)
		}
	}
}

func TestNameTime(t *testing.T) {
	for name, want := range map[string]string{
		"IMG_20261220_101112.jpg":                     "2026-12-20 10:11:12",
		"PXL_20261220_101112345.jpg":                  "2026-12-20 10:11:12",
		"WhatsApp Image 2026-12-20 at 10.11.12.jpeg":  "2026-12-20 10:11:12",
		"Schermafbeelding 2026-12-20 om 10.11.12.png": "2026-12-20 10:11:12",
		"2026-12-20.jpg":                              "2026-12-20 00:00:00",
		"IMG_20261220_996112.jpg":                     "2026-12-20 00:00:00",
		"IMG_20261399.jpg":                            "", "IMG_6601.HEIC": "", "120261220.jpg": "", "2026-1220.jpg": "",
	} {
		taken, ok := nameTime(name)
		if ok != (want != "") || (ok && taken.Format(takenFormat) != want) {
			t.Errorf("nameTime(%q) = %v, %v; want %q", name, taken, ok, want)
		}
	}
}

// FuzzExif feeds broken photos to the readers, which must not panic.
func FuzzExif(f *testing.F) {
	for _, name := range []string{"exif.jpg", "exif.heic", "plain.jpg"} {
		data, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(_ *testing.T, data []byte) {
		exifTime(data)
		exifTime(jpegExif(bytes.NewReader(data)))
		exifTime(heifExif(bytes.NewReader(data), int64(len(data))))
	})
}

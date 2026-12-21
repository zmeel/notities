package photos

import (
	"os"
	"path"
	"regexp"
	"strings"
	"time"
)

// nameDate finds a date in a file name, with or without a time: phones and
// WhatsApp write names like "IMG_20261220_101112.jpg", "IMG-20261220-WA0001"
// and "WhatsApp Image 2026-12-20 at 10.11.12".
var nameDate = regexp.MustCompile(`(?:^|\D)((?:19|20)\d\d)([-_.]?)(\d\d)([-_.]?)(\d\d)` +
	`(?:(?:[-_ T]| at | om )(\d\d)[-_.:]?(\d\d)[-_.:]?(\d\d)\d*)?(?:\D|$)`)

// Taken is when photo p was taken, in local time: from the EXIF block the
// camera wrote, else from the file name, else when the file was changed.
func (l *Library) Taken(p string, modified time.Time) (time.Time, error) {
	name, err := clean(p)
	if err != nil {
		return time.Time{}, err
	}
	file, err := l.openFile(name)
	if err != nil {
		return time.Time{}, err
	}
	defer file.Close()
	if taken, ok := exifTime(exifBlock(file, name)); ok {
		return taken, nil
	}
	if taken, ok := nameTime(path.Base(name)); ok {
		return taken, nil
	}
	return modified.Local(), nil
}

// exifBlock reads the EXIF block of the formats cameras and phones make.
func exifBlock(file *os.File, name string) []byte {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg":
		return jpegExif(file)
	case ".heic", ".heif", ".avif":
		if info, err := file.Stat(); err == nil {
			return heifExif(file, info.Size())
		}
	}
	return nil
}

// nameTime is the moment in a file name; without a time it is midnight.
func nameTime(name string) (time.Time, bool) {
	m := nameDate.FindStringSubmatch(name)
	if m == nil || m[2] != m[4] {
		return time.Time{}, false
	}
	day, clock := m[1]+m[3]+m[5], m[6]+m[7]+m[8]
	if taken, err := time.ParseInLocation("20060102150405", day+clock, time.Local); err == nil {
		return taken, true
	}
	taken, err := time.ParseInLocation("20060102", day, time.Local)
	return taken, err == nil
}

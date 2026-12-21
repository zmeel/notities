package photos

import (
	"encoding/binary"
	"io"
	"time"
)

// The EXIF tags that hold when a photo was taken.
const (
	tagExifIFD   = 0x8769 // where the list with the tags below starts
	tagOriginal  = 0x9003 // when the shutter was pressed
	tagDigitized = 0x9004 // when the image was stored; the same for a camera
)

// exifLayout is how EXIF writes a moment: local time, without a time zone.
const exifLayout = "2006:01:02 15:04:05"

// jpegExif returns the EXIF block of a JPEG, or nil when it has none. The
// block is in one of the segments before the image itself.
func jpegExif(file io.ReaderAt) []byte {
	const exifMark = "Exif\x00\x00"
	head := readAt(file, 2, 4)
	for pos := int64(2); len(head) == 4 && head[0] == 0xFF && head[1] != 0xDA; head = readAt(file, pos, 4) {
		length := int64(binary.BigEndian.Uint16(head[2:]))
		if head[1] == 0xE1 && string(readAt(file, pos+4, len(exifMark))) == exifMark {
			return readAt(file, pos+4+int64(len(exifMark)), int(length)-2-len(exifMark))
		}
		pos += 2 + max(length, 2)
	}
	return nil
}

// readAt reads n bytes at pos, or fewer at the end of the file.
func readAt(file io.ReaderAt, pos int64, n int) []byte {
	if n <= 0 || pos < 0 {
		return nil
	}
	data := make([]byte, n)
	got, _ := file.ReadAt(data, pos)
	return data[:got]
}

// tiff is an EXIF block: lists of tags that point at each other by their
// place in the block, in the byte order of the camera.
type tiff struct {
	data  []byte
	order binary.ByteOrder
}

// newTIFF reads the byte order at the start of an EXIF block.
func newTIFF(data []byte) tiff {
	if string(data[:2]) == "MM" {
		return tiff{data: data, order: binary.BigEndian}
	}
	return tiff{data: data, order: binary.LittleEndian}
}

// exifTime is when the photo of an EXIF block was taken.
func exifTime(data []byte) (time.Time, bool) {
	if len(data) < 8 {
		return time.Time{}, false
	}
	t := newTIFF(data)
	list, ok := t.tag(t.order.Uint32(data[4:]), tagExifIFD)
	if !ok {
		return time.Time{}, false
	}
	for _, tag := range []uint16{tagOriginal, tagDigitized} {
		if at, ok := t.tag(list, tag); ok {
			if taken, err := time.ParseInLocation(exifLayout, t.text(at, len(exifLayout)), time.Local); err == nil {
				return taken, true
			}
		}
	}
	return time.Time{}, false
}

// tag finds a tag in the list at the given place and returns its value,
// which for the tags used here is a place in the block.
func (t tiff) tag(list uint32, tag uint16) (uint32, bool) {
	const entrySize = 12
	start := int64(list) + 2
	if start > int64(len(t.data)) {
		return 0, false
	}
	count := int64(t.order.Uint16(t.data[list:]))
	for at := start; at < start+count*entrySize && at+entrySize <= int64(len(t.data)); at += entrySize {
		if t.order.Uint16(t.data[at:]) == tag {
			return t.order.Uint32(t.data[at+8:]), true
		}
	}
	return 0, false
}

// text is the text of length n at the given place, or "" outside the block.
func (t tiff) text(at uint32, n int) string {
	if int64(at)+int64(n) > int64(len(t.data)) {
		return ""
	}
	return string(t.data[at : int64(at)+int64(n)])
}

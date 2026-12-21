package photos

import (
	"bytes"
	"encoding/binary"
	"io"
)

// A HEIC, HEIF or AVIF file is a row of boxes: a size, a type of four
// letters and the content, which can be boxes again. The box "meta" lists
// the items in the file ("iinf") and where their bytes are ("iloc"); the
// EXIF block is one of those items.

const (
	maxMetaBox   = 4 << 20 // bytes; a larger list of items is no photo
	maxExifBlock = 1 << 20
	maxBoxes     = 1000 // so a broken file cannot keep the reader busy
)

// heifExif returns the EXIF block of a HEIC, HEIF or AVIF file, or nil.
func heifExif(file io.ReaderAt, size int64) []byte {
	at, length, ok := findBox(file, 0, size, "meta")
	if !ok || length > maxMetaBox {
		return nil
	}
	meta := readAt(file, at, int(length))
	items, _ := boxIn(meta, 4, "iinf") // after 4 bytes with the version
	places, _ := boxIn(meta, 4, "iloc")
	id, ok := exifItem(items)
	if !ok {
		return nil
	}
	start, count, ok := itemPlace(places, id)
	if !ok || count > maxExifBlock {
		return nil
	}
	return afterExifOffset(readAt(file, int64(start), int(count)))
}

// afterExifOffset skips to the EXIF block in its item, which starts with
// how many bytes come before the block.
func afterExifOffset(item []byte) []byte {
	if len(item) < 4 {
		return nil
	}
	skip := int64(binary.BigEndian.Uint32(item)) + 4
	if skip > int64(len(item)) {
		return nil
	}
	return item[skip:]
}

// findBox finds the first box of a kind between pos and end, and returns
// where its content starts and how long that is.
func findBox(file io.ReaderAt, pos, end int64, kind string) (at, length int64, ok bool) {
	for range maxBoxes {
		head := readAt(file, pos, 16)
		if len(head) < 8 {
			return 0, 0, false
		}
		header, size := boxSize(head, end-pos)
		if size < header || size > end-pos {
			return 0, 0, false
		}
		if string(head[4:8]) == kind {
			return pos + header, size - header, true
		}
		pos += size
	}
	return 0, 0, false
}

// boxSize reads the size of a box and of its header. A size of 1 means a
// longer size follows, and 0 that the box takes the rest.
func boxSize(head []byte, rest int64) (header, size int64) {
	switch size := binary.BigEndian.Uint32(head); {
	case size == 1 && len(head) == 16:
		return 16, int64(binary.BigEndian.Uint64(head[8:]))
	case size == 0:
		return 8, rest
	default:
		return 8, int64(size)
	}
}

// boxIn returns the content of the first box of a kind in data, from pos.
func boxIn(data []byte, pos int64, kind string) ([]byte, bool) {
	at, length, ok := findBox(bytes.NewReader(data), pos, int64(len(data)), kind)
	if !ok {
		return nil, false
	}
	return data[at : at+length], true
}

// exifItem finds the number of the EXIF item in the box "iinf".
func exifItem(items []byte) (uint64, bool) {
	c := cursor{data: items}
	version := c.number(1)
	c.number(3)
	count := c.number(sizeFor(version == 0))
	for range min(count, maxBoxes) {
		size := c.number(4)
		entry := cursor{data: c.next(size - 4)}
		entry.number(4) // the type of the box, always "infe"
		version := entry.number(1)
		entry.number(3)
		id := entry.number(sizeFor(version < 3))
		entry.number(2)
		if version >= 2 && string(entry.next(4)) == "Exif" {
			return id, true
		}
	}
	return 0, false
}

// sizeFor is the size of a number that a later version made longer.
func sizeFor(short bool) uint64 {
	if short {
		return 2
	}
	return 4
}

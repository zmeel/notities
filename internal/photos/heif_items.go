package photos

// cursor reads numbers from data one after the other. Past the end it
// gives zeros and sets short, so a reader checks once, at the end.
type cursor struct {
	data  []byte
	short bool
}

// next takes the next n bytes.
func (c *cursor) next(n uint64) []byte {
	if n > uint64(len(c.data)) {
		c.data, c.short = nil, true
		return nil
	}
	taken := c.data[:n]
	c.data = c.data[n:]
	return taken
}

// number takes a number of n bytes, the most significant first.
func (c *cursor) number(n uint64) uint64 {
	var value uint64
	for _, b := range c.next(n) {
		value = value<<8 | uint64(b)
	}
	return value
}

// itemSizes are the sizes of the numbers in the box "iloc", which each
// file chooses itself.
type itemSizes struct {
	version, offset, length, base, index uint64
}

// itemSizes takes the sizes at the start of the box "iloc".
func (c *cursor) itemSizes() itemSizes {
	version := c.number(1)
	c.number(3)
	packed := c.number(2) // four sizes of four bits
	sizes := itemSizes{version: version, offset: packed >> 12, length: packed >> 8 & 15, base: packed >> 4 & 15}
	if version > 0 {
		sizes.index = packed & 15
	}
	return sizes
}

// itemPlace finds in the box "iloc" where the bytes of an item are.
func itemPlace(places []byte, id uint64) (start, length uint64, ok bool) {
	c := cursor{data: places}
	sizes := c.itemSizes()
	count := c.number(sizeFor(sizes.version < 2))
	for range min(count, 1<<16) {
		item, start, length, inFile := c.item(sizes)
		if c.short {
			break
		}
		if item == id {
			return start, length, inFile
		}
	}
	return 0, 0, false
}

// item takes one item of "iloc". An item can be in pieces; only the first
// counts, as an EXIF block is one piece. inFile is false when the bytes
// are somewhere else than in the file itself.
func (c *cursor) item(sizes itemSizes) (id, start, length uint64, inFile bool) {
	id = c.number(sizeFor(sizes.version < 2))
	inFile = true
	if sizes.version > 0 {
		inFile = c.number(2)&15 == 0
	}
	c.number(2)
	base := c.number(sizes.base)
	for i := range min(c.number(2), maxBoxes) {
		c.number(sizes.index)
		offset, size := c.number(sizes.offset), c.number(sizes.length)
		if i == 0 {
			start, length = base+offset, size
		}
		if c.short {
			break
		}
	}
	return id, start, length, inFile
}

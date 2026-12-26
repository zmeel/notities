package filetext

import (
	"strings"

	"github.com/ledongthuc/pdf"
)

// pdfFont says which letters a text in a PDF is, and how wide they are.
type pdfFont struct {
	encoder pdf.TextEncoding // nil: only the letters say what they are
	letters map[string]string
	bytes   int             // per letter
	widths  map[int]float64 // of the letters by number, in parts of the size
	other   float64         // the width of letters that are not in widths
}

const (
	unknownWidth = 0.5
	maxLetters   = 1 << 16 // in one font
)

func newPDFFont(v pdf.Value) *pdfFont {
	f := &pdfFont{bytes: 1, letters: readLetters(v.Key("ToUnicode")), widths: map[int]float64{}, other: unknownWidth}
	if v.Key("Subtype").Name() == "Type0" {
		f.bytes = 2
		f.wideWidths(v.Key("DescendantFonts").Index(0))
	} else {
		f.simpleWidths(v)
	}
	if f.bytes == 1 || !strings.HasPrefix(v.Key("Encoding").Name(), "Identity") {
		f.encoder = (&pdf.Font{V: v}).Encoder()
	}
	return f
}

// simpleWidths reads the widths of a font with at most 256 letters.
func (f *pdfFont) simpleWidths(v pdf.Value) {
	unit := 0.001
	if m := v.Key("FontMatrix"); m.Len() == 6 { // a font of drawings has its own unit
		unit = m.Index(0).Float64()
	}
	first, widths := int(v.Key("FirstChar").Int64()), v.Key("Widths")
	for i := range min(widths.Len(), 256) {
		f.widths[first+i] = widths.Index(i).Float64() * unit
	}
}

// wideWidths reads the widths of a font with many letters: a list with
// "first [width width]" and "first last width".
func (f *pdfFont) wideWidths(v pdf.Value) {
	f.other = 1
	if width := v.Key("DW"); !width.IsNull() {
		f.other = width.Float64() / 1000
	}
	list := v.Key("W")
	for i := 0; i+1 < list.Len(); {
		first, next := int(list.Index(i).Int64()), list.Index(i+1)
		if next.Kind() == pdf.Array {
			f.addWidths(first, next)
			i += 2
			continue
		}
		for code := first; code <= min(int(next.Int64()), first+maxLetters); code++ {
			f.widths[code] = list.Index(i+2).Float64() / 1000
		}
		i += 3
	}
}

func (f *pdfFont) addWidths(first int, list pdf.Value) {
	for i := range min(list.Len(), maxLetters) {
		f.widths[first+i] = list.Index(i).Float64() / 1000
	}
}

// codes splits a text in its letters.
func (f *pdfFont) codes(raw string) []string {
	codes := make([]string, 0, len(raw)/f.bytes+1)
	for len(raw) >= f.bytes {
		codes = append(codes, raw[:f.bytes])
		raw = raw[f.bytes:]
	}
	return codes
}

func (f *pdfFont) text(raw string) string {
	var b strings.Builder
	for _, code := range f.codes(raw) {
		if letter, known := f.letters[code]; known {
			b.WriteString(letter)
		} else if f.encoder != nil {
			b.WriteString(f.encoder.Decode(code))
		}
	}
	return b.String()
}

// measure returns the width of a text, and how many letters and spaces it
// has: a page can ask for more room after those.
func (f *pdfFont) measure(raw string) (width float64, letters, spaces int) {
	for _, code := range f.codes(raw) {
		if w, known := f.widths[number(code)]; known {
			width += w
		} else {
			width += f.other
		}
		if code == " " {
			spaces++
		}
		letters++
	}
	return width, letters, spaces
}

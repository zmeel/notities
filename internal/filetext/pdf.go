package filetext

import (
	"bytes"
	"errors"
	"io"
	"os"
	"slices"

	"github.com/ledongthuc/pdf"
)

// maxPDFPages stops at some point in a file that says it has endless pages.
const maxPDFPages = 5000

// readPDF returns the text per page. A scan has no text, and gives none.
func readPDF(file *os.File, size int64) ([]Page, error) {
	doc, err := openPDF(file, size)
	if err != nil {
		return nil, err
	}
	var pages []Page
	total := 0
	for number := 1; number <= min(doc.NumPage(), maxPDFPages) && total < maxText; number++ {
		text := clean(pdfPage(doc, number))
		total += len(text)
		if text != "" {
			pages = append(pages, Page{number, text})
		}
	}
	return pages, nil
}

// openPDF opens a file. When the last change to it cannot be read, such as an
// added signature, the file from before that change will do.
func openPDF(file io.ReaderAt, size int64) (doc *pdf.Reader, err error) {
	ends, err := pdfEnds(io.NewSectionReader(file, 0, size))
	if err != nil {
		return nil, err
	}
	err = errors.New("not a pdf")
	for _, end := range ends {
		if doc, err = pdf.NewReader(pdfFile{file}, end); err == nil {
			return doc, nil
		}
	}
	return nil, err
}

// pdfFile is a PDF of any version: the library only takes the older ones,
// with nothing else on the first line, but reads the newer ones too.
type pdfFile struct{ io.ReaderAt }

func (f pdfFile) ReadAt(p []byte, offset int64) (int, error) {
	const header = "%PDF-1.7\n"
	n, err := f.ReaderAt.ReadAt(p, offset)
	if offset < int64(len(header)) && n > 0 && offset >= 0 {
		copy(p[:n], header[offset:])
	}
	return n, err
}

const (
	pdfEnd     = "%%EOF"
	maxChanges = 5 // to go back
)

// pdfEnds returns where the file ends, and where it did before each change;
// the last one first. What programs left behind the end does not count.
func pdfEnds(r io.Reader) ([]int64, error) {
	var ends []int64
	buf, kept, offset := make([]byte, 64<<10), 0, int64(0)
	for {
		n, err := io.ReadFull(r, buf[kept:])
		data := buf[:kept+n]
		for _, at := range endsIn(data) {
			ends = append(ends, offset+int64(at))
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			slices.Reverse(ends)
			return ends[:min(len(ends), maxChanges)], nil
		}
		if err != nil {
			return nil, err
		}
		kept = copy(buf, data[len(data)-len(pdfEnd)+1:]) // an end can be in two parts
		offset += int64(len(data) - kept)
	}
}

func endsIn(data []byte) []int {
	var ends []int
	for at := 0; ; {
		i := bytes.Index(data[at:], []byte(pdfEnd))
		if i < 0 {
			return ends
		}
		at += i + len(pdfEnd)
		ends = append(ends, at)
	}
}

// pdfPage returns the text of a page, as far as it can be read.
func pdfPage(doc *pdf.Reader, number int) (text string) {
	w := &pdfWalker{state: pdfState{ctm: identity(), scale: 1}, tm: identity(), line: identity()}
	defer func() {
		_ = recover() // a damaged page keeps the text up to the damage
		text = w.out.String()
	}()
	page := doc.Page(number)
	w.walk(page.V.Key("Contents"), page.Resources())
	w.fields(page.V.Key("Annots"))
	return ""
}

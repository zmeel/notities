package filetext

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

const maxXML = 100 << 20 // bytes of one part, unpacked

// office says where a kind of document keeps its text. Both kinds are a zip
// with XML files.
type office struct {
	parts  *regexp.Regexp
	text   string // the element with the text; empty: all text counts
	breaks string // the elements that keep words apart, as " p tab "
}

var (
	word = office{regexp.MustCompile(`^word/(document|footnotes|endnotes|header\d*|footer\d*)\.xml$`), "t", " p tab br cr "}
	open = office{regexp.MustCompile(`^content\.xml$`), "", " p h s tab line-break "}
)

func (o office) read(file *os.File, size int64) ([]Page, error) {
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return nil, fmt.Errorf("open a document: %w", err)
	}
	var text strings.Builder
	for _, part := range archive.File {
		if o.parts.MatchString(part.Name) && err == nil {
			err = o.readPart(part, &text)
		}
	}
	return onePage(text.String()), err
}

func (o office) readPart(part *zip.File, to *strings.Builder) error {
	r, err := part.Open()
	if err != nil {
		return fmt.Errorf("open a part of a document: %w", err)
	}
	defer r.Close()
	decoder := xml.NewDecoder(io.LimitReader(r, maxXML))
	inside := o.text == ""
	for to.Len() < maxText {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("read a document: %w", err)
		}
		inside = o.add(token, inside, to)
	}
	return nil
}

// add writes the text of one token. It returns whether what follows is text.
func (o office) add(token xml.Token, inside bool, to *strings.Builder) bool {
	switch token := token.(type) {
	case xml.StartElement:
		if strings.Contains(o.breaks, " "+token.Name.Local+" ") {
			to.WriteByte(' ')
		}
		return inside || token.Name.Local == o.text
	case xml.EndElement:
		return o.text == ""
	case xml.CharData:
		if inside {
			to.Write(token)
		}
	}
	return inside
}

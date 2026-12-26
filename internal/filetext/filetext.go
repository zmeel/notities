// Package filetext takes the text out of files, to search in. It reads them
// in a process of its own: a damaged file can take for ever or use all
// memory, and that must not stop the app.
package filetext

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Page is the text of a page. Number is 0 in a file without pages.
type Page struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
}

const maxText = 5 << 20 // bytes of text from one file

// CanRead reports whether there is a reader for files with this name.
func CanRead(filename string) bool { return readerFor(filename) != nil }

func readerFor(filename string) func(*os.File, int64) ([]Page, error) {
	switch strings.ToLower(path.Ext(filename)) {
	case ".pdf":
		return readPDF
	case ".docx":
		return word.read
	case ".odt":
		return open.read
	case ".txt", ".md", ".markdown", ".csv", ".log":
		return readPlain
	}
	return nil
}

func readPlain(file *os.File, _ int64) ([]Page, error) {
	data, err := io.ReadAll(io.LimitReader(file, maxText))
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return nil, errors.New("not a text file")
	}
	return onePage(decode(data)), nil
}

// decode reads text as UTF-8, or else as what older Windows programs write.
func decode(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	for cut := 1; cut < utf8.UTFMax && len(data) == maxText; cut++ { // the limit cut a letter in two
		if utf8.Valid(data[:maxText-cut]) {
			return string(data[:maxText-cut])
		}
	}
	letters := make([]rune, len(data))
	for i, b := range data {
		letters[i] = rune(b)
	}
	return string(letters)
}

func onePage(text string) []Page {
	if text = clean(text); text == "" {
		return nil
	}
	return []Page{{Text: text}}
}

// ligatures are letters that are drawn as one. Searching does not see
// through them.
var ligatures = strings.NewReplacer("ﬁ", "fi", "ﬂ", "fl", "ﬀ", "ff", "ﬃ", "ffi", "ﬄ", "ffl", "\u00ad", "")

// clean puts a text on one line, with single spaces.
func clean(text string) string {
	text = strings.ToValidUTF8(ligatures.Replace(text), " ")
	return strings.Join(strings.FieldsFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || r == unicode.ReplacementChar
	}), " ")
}

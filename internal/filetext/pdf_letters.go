package filetext

import (
	"encoding/hex"
	"io"
	"regexp"
	"unicode/utf16"

	"github.com/ledongthuc/pdf"
)

// The table of letters is a small program, but only its lists matter: pairs
// "<code> <text>", and ranges "<first> <last> <text>" or
// "<first> <last> [<text> <text>]".
var (
	letterLists = regexp.MustCompile(`(?s)beginbf(char|range)(.*?)endbf`)
	letterCodes = regexp.MustCompile(`<([0-9A-Fa-f\s]*)>|\[|\]`)
	notHex      = regexp.MustCompile(`\s`)
)

const maxLetterTable = 4 << 20 // bytes

// readLetters reads the table that says which text the letters of a font
// are.
func readLetters(table pdf.Value) map[string]string {
	letters := map[string]string{}
	if table.Kind() != pdf.Stream {
		return letters
	}
	data, _ := io.ReadAll(io.LimitReader(table.Reader(), maxLetterTable)) // what can be read is enough
	for _, list := range letterLists.FindAllSubmatch(data, -1) {
		codes := letterCodes.FindAllString(string(list[2]), -1)
		if string(list[1]) == "char" {
			for ; len(codes) >= 2; codes = codes[2:] {
				letters[fromHex(codes[0])] = fromUTF16(fromHex(codes[1]))
			}
			continue
		}
		for len(codes) >= 3 && len(letters) < maxLetters {
			codes = addRange(letters, fromHex(codes[0]), fromHex(codes[1]), codes[2:])
		}
	}
	return letters
}

// addRange adds the letters from first to last, and returns the codes after
// it. To starts with a list of texts, or with the text of the first letter,
// after which the others count on.
func addRange(letters map[string]string, first, last string, to []string) []string {
	start, count := number(first), min(number(last)-number(first)+1, maxLetters)
	if to[0] == "[" {
		to = to[1:]
		for i := 0; len(to) > 0 && to[0] != "]"; i, to = i+1, to[1:] {
			letters[toCode(start+i, len(first))] = fromUTF16(fromHex(to[0]))
		}
		return to[min(1, len(to)):]
	}
	if text := []rune(fromUTF16(fromHex(to[0]))); len(text) > 0 {
		for i := range count {
			letters[toCode(start+i, len(first))] = string(text)
			text[len(text)-1]++
		}
	}
	return to[1:]
}

// number reads the bytes of a letter as one number, and toCode turns it back.
func number(code string) int {
	n := 0
	for _, b := range []byte(code) {
		n = n<<8 | int(b)
	}
	return n
}

func toCode(n, length int) string {
	code := make([]byte, length)
	for i := length - 1; i >= 0; i, n = i-1, n>>8 {
		code[i] = byte(n)
	}
	return string(code)
}

func fromHex(text string) string {
	digits := notHex.ReplaceAllString(text, "")
	if len(digits) < 2 {
		return ""
	}
	digits = digits[1 : len(digits)-1]
	if len(digits)%2 != 0 {
		digits += "0"
	}
	data, _ := hex.DecodeString(digits)
	return string(data)
}

func fromUTF16(raw string) string {
	if len(raw) == 1 {
		return string(rune(raw[0]))
	}
	units := make([]uint16, len(raw)/2)
	for i := range units {
		units[i] = uint16(raw[2*i])<<8 | uint16(raw[2*i+1])
	}
	return string(utf16.Decode(units))
}

package markdown

import "strings"

// asciiPunctuation are the characters that CommonMark lets a backslash
// turn into plain text.
const asciiPunctuation = "!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~"

// EscapeText makes text that another app sent show exactly as it is. Every
// ASCII punctuation character gets a backslash, so the text cannot form a
// link, an image, emphasis or a wiki link, and web addresses in it are not
// made clickable.
func EscapeText(text string) string {
	var b strings.Builder
	for _, r := range text {
		if strings.ContainsRune(asciiPunctuation, r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

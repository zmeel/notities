package photos

import (
	"net/url"
	"regexp"
	"strings"
)

// URLPrefix starts the address of every photo and folder in the app.
const URLPrefix = "/photos/"

// photoLink finds the address in a Markdown link or image that points at
// the library, such as "](/photos/Reis/IMG_1.jpg)".
var photoLink = regexp.MustCompile(`\]\((/photos/[^)\s]+)\)`)

// URL returns the address of photo or folder p in the app. Every name is
// escaped, also "(" and ")", so the address can stand in a Markdown link.
func URL(p string) string {
	parts := strings.Split(p, "/")
	for i, part := range parts {
		parts[i] = strings.NewReplacer("(", "%28", ")", "%29").Replace(url.PathEscape(part))
	}
	return URLPrefix + strings.Join(parts, "/")
}

// Markdown returns the line that shows photo p in a note, with its name
// without extension as the description.
func Markdown(p string) string {
	name := p[strings.LastIndex(p, "/")+1:]
	if dot := strings.LastIndex(name, "."); dot > 0 {
		name = name[:dot]
	}
	return "![" + strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(name) + "](" + URL(p) + ")"
}

// PathOf returns the photo an app address points at, or false when the
// address is no photo in the library.
func PathOf(address string) (string, bool) {
	rest, ok := strings.CutPrefix(address, URLPrefix)
	rest, _, _ = strings.Cut(rest, "?")
	p, err := url.PathUnescape(rest)
	if !ok || err != nil || !IsPhoto(p) {
		return "", false
	}
	if _, err := clean(p); err != nil {
		return "", false
	}
	return p, true
}

// Links returns the photos a text links to, in order and each once.
func Links(content string) []string {
	var paths []string
	seen := make(map[string]bool)
	for _, match := range photoLink.FindAllStringSubmatch(content, -1) {
		if p, ok := PathOf(match[1]); ok && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	return paths
}

// ReplaceLinks points links to photos elsewhere: replace gets each photo
// and returns the new address, or "" to keep the link as it is.
func ReplaceLinks(content string, replace func(p string) string) string {
	return photoLink.ReplaceAllStringFunc(content, func(match string) string {
		p, ok := PathOf(photoLink.FindStringSubmatch(match)[1])
		if !ok {
			return match
		}
		if target := replace(p); target != "" {
			return "](" + target + ")"
		}
		return match
	})
}

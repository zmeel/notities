// Package linkpreview reads what a web page says about itself: the title,
// a short description, the name of the site and an image. These are the
// same tags (Open Graph, Twitter cards) that chat apps use for previews.
package linkpreview

import (
	"html"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Lengths kept of the texts of a page.
const (
	maxTitle       = 200
	maxDescription = 400
)

// Preview is what a page says about itself. Empty fields were not found.
type Preview struct {
	Title       string
	Description string
	Site        string
	ImageURL    string
}

// Parse reads the preview from the HTML of a page. Base is the address of
// the page, to resolve a relative image address and to name the site when
// the page does not.
func Parse(page []byte, base *url.URL) Preview {
	text := decode(page)
	meta := metaTags(text)
	p := Preview{
		Title:       first(meta["og:title"], meta["twitter:title"], titleTag(text)),
		Description: first(meta["og:description"], meta["twitter:description"], meta["description"]),
		Site:        first(meta["og:site_name"], SiteName(base)),
		ImageURL:    resolve(base, first(meta["og:image"], meta["og:image:url"], meta["twitter:image"])),
	}
	p.Title, p.Description = cut(p.Title, maxTitle), cut(p.Description, maxDescription)
	return p
}

// SiteName names a site after its host, without "www.".
func SiteName(address *url.URL) string {
	return strings.TrimPrefix(address.Hostname(), "www.")
}

// metaTags returns the content of the meta tags by their property or
// name, in lower case. The first tag with a name wins.
func metaTags(text string) map[string]string {
	tags := map[string]string{}
	attribute := regexp.MustCompile(`(?is)([a-z:-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
	for _, tag := range regexp.MustCompile(`(?is)<meta\s[^>]*>`).FindAllString(text, -1) {
		attrs := map[string]string{}
		for _, m := range attribute.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(m[1])] = m[2] + m[3] + m[4]
		}
		key := strings.ToLower(first(attrs["property"], attrs["name"]))
		if _, seen := tags[key]; key != "" && !seen {
			tags[key] = clean(attrs["content"])
		}
	}
	return tags
}

func titleTag(text string) string {
	m := regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`).FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return clean(m[1])
}

// decode reads the page as UTF-8. Older pages in Latin-1 are converted,
// so their accents survive.
func decode(page []byte) string {
	if utf8.Valid(page) {
		return string(page)
	}
	runes := make([]rune, len(page))
	for i, b := range page {
		runes[i] = rune(b)
	}
	return string(runes)
}

// clean turns HTML entities into text and white space into single spaces.
func clean(text string) string {
	return strings.Join(strings.Fields(html.UnescapeString(text)), " ")
}

func resolve(base *url.URL, ref string) string {
	if ref == "" {
		return ""
	}
	address, err := base.Parse(ref)
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") {
		return ""
	}
	return address.String()
}

func first(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// cut shortens text to at most limit characters, ending with "…".
func cut(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}

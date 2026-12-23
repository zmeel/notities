package linknote

import "strings"

// Find returns the link with this address, if the note has it.
func Find(content, url string) (Link, bool) {
	links, _ := Parse(content)
	for _, link := range links {
		if link.URL == url {
			return link, true
		}
	}
	return Link{}, false
}

// SetRead ticks or unticks the box of the link with this address.
func SetRead(content, url string, read bool) (string, error) {
	return replaceLine(content, url, func(link Link) []string {
		link.Read = read
		return []string{Line(link)}
	})
}

// SetTags replaces the tags of the link with this address.
func SetTags(content, url string, tags []string) (string, error) {
	return replaceLine(content, url, func(link Link) []string {
		link.Tags = tags
		return []string{Line(link)}
	})
}

// Remove takes the line of the link out of the text and returns the link.
func Remove(content, url string) (string, Link, error) {
	var removed Link
	content, err := replaceLine(content, url, func(link Link) []string {
		removed = link
		return nil
	})
	return content, removed, err
}

// Append adds the link as the last line of the text.
func Append(content string, link Link) string {
	content = strings.TrimRight(content, "\n")
	if content == "" {
		return Line(link) + "\n"
	}
	return content + "\n" + Line(link) + "\n"
}

// replaceLine replaces the first line with the link by the lines that
// change returns. Other lines keep their exact text.
func replaceLine(content, url string, change func(Link) []string) (string, error) {
	pattern := linePattern()
	lines := strings.Split(content, "\n")
	for i, line := range lines {
		if link, ok := parseLine(line, pattern); ok && link.URL == url {
			replaced := append(append(lines[:i:i], change(link)...), lines[i+1:]...)
			return strings.Join(replaced, "\n"), nil
		}
	}
	return content, ErrNotFound
}

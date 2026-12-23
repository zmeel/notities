package linknote

import (
	"slices"

	"github.com/zmeel/notities/internal/markdown"
)

// AllTags returns the tags of the link, also those inside its comment.
func (l Link) AllTags() []string {
	return slices.Concat(l.Tags, markdown.Tags(l.Comment))
}

// HasTags reports whether the link has every one of the tags.
func (l Link) HasTags(tags []string) bool {
	own := l.AllTags()
	return !slices.ContainsFunc(tags, func(tag string) bool { return !markdown.HasTag(own, tag) })
}

// Tags returns the tags of a link note: those of its links and of the other
// lines. A "#" in the title of a page is no tag.
func Tags(content string) []string {
	links, rest := Parse(content)
	tags := markdown.Tags(rest)
	for _, link := range links {
		tags = append(tags, link.AllTags()...)
	}
	return tags
}

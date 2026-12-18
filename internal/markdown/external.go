package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
)

// externalLinks makes links to other websites open in a new tab, so
// Notities stays open where you were. Links within the app, such as wiki
// links, keep opening in the same tab.
type externalLinks struct{}

// Transform marks every link with a web address as external.
func (externalLinks) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	source := reader.Source()
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering && isExternal(linkTarget(node, source)) {
			node.SetAttributeString("target", "_blank")
			node.SetAttributeString("rel", "noopener noreferrer")
		}
		return ast.WalkContinue, nil
	})
}

// linkTarget returns where a link points, or "" for a node that is no link.
func linkTarget(node ast.Node, source []byte) string {
	switch n := node.(type) {
	case *ast.Link:
		return string(n.Destination)
	case *ast.AutoLink:
		if n.AutoLinkType == ast.AutoLinkURL {
			return string(n.URL(source))
		}
	}
	return ""
}

func isExternal(target string) bool {
	target = strings.ToLower(target)
	return strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "www.")
}

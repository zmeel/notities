package markdown

import (
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

const (
	previewLines = 24   // a card shows about a dozen lines; the rest is cut off by CSS
	previewBytes = 2000 // so one very long line does not make the page heavy
)

// PreviewSource returns the start of a note as Markdown for the preview
// in a card: the body below the title, with [[wiki links]] as plain text,
// cut after whole lines. A code block that is cut off needs no closing:
// Markdown ends it at the end of the text.
func PreviewSource(title, content string) string {
	_, body := TitleAndBody(title, content)
	body = forEachWikiLink(body, func(_, _, label string) string { return escapeLabel(label) })
	all := strings.Split(strings.TrimLeft(body, "\n"), "\n")
	return strings.Join(firstLines(all), "\n")
}

// firstLines returns the lines that fit in a preview. A first line that is
// too long on its own is cut, so a note of one long paragraph still shows.
func firstLines(all []string) []string {
	size := 0
	for kept, line := range all {
		if kept == previewLines || size+len(line) > previewBytes {
			if kept == 0 {
				return []string{shorten(line, previewBytes)}
			}
			return all[:kept:kept]
		}
		size += len(line) + 1
	}
	return all
}

// previewNodes renders a note for a card, which as a whole is one link to
// the note: links show as text, so they take no clicks or tab stops;
// images are left out, as the card has its own thumbnail; and headings
// become bold lines, so they do not break the outline of the page.
type previewNodes struct{}

// RegisterFuncs tells goldmark which nodes previewNodes renders.
func (previewNodes) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindLink, wrapIn(`<span class="link">`, "</span>"))
	reg.Register(ast.KindHeading, wrapIn(`<p class="heading">`, "</p>\n"))
	reg.Register(ast.KindAutoLink, renderAutoLinkText)
	reg.Register(ast.KindImage, skipNode)
}

// wrapIn renders a node's children between open and closing.
func wrapIn(open, closing string) renderer.NodeRendererFunc {
	return func(w util.BufWriter, _ []byte, _ ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			_, _ = w.WriteString(open)
		} else {
			_, _ = w.WriteString(closing)
		}
		return ast.WalkContinue, nil
	}
}

func renderAutoLinkText(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if entering {
		_, _ = w.WriteString(`<span class="link">`)
		_, _ = w.Write(util.EscapeHTML(node.(*ast.AutoLink).Label(source)))
		_, _ = w.WriteString("</span>")
	}
	return ast.WalkContinue, nil
}

func skipNode(util.BufWriter, []byte, ast.Node, bool) (ast.WalkStatus, error) {
	return ast.WalkSkipChildren, nil
}

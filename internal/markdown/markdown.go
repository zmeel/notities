// Package markdown turns note text into HTML and reads things like titles,
// tags and task checkboxes from it.
package markdown

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/util"
)

// Renderer converts Markdown to HTML. It is safe for concurrent use.
type Renderer struct {
	md      goldmark.Markdown
	preview goldmark.Markdown // for the start of a note in a card
}

// NewRenderer returns a renderer for GitHub-flavoured Markdown (tables,
// task lists, strikethrough, autolinks). Raw HTML in notes is never passed
// through, and a single line break stays a line break, as in Memos.
func NewRenderer() *Renderer {
	preview := renderer.WithNodeRenderers(util.Prioritized(previewNodes{}, 100))
	return &Renderer{md: newGoldmark(), preview: newGoldmark(preview)}
}

func newGoldmark(options ...renderer.Option) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM, dueDays{}),
		goldmark.WithParserOptions(parser.WithASTTransformers(util.Prioritized(externalLinks{}, 100))),
		goldmark.WithRendererOptions(append(options, html.WithHardWraps(),
			renderer.WithNodeRenderers(util.Prioritized(codeBlocks{}, 100)))...),
	)
}

// Render converts Markdown to HTML that can be put in a page as is.
func (r *Renderer) Render(source string) (template.HTML, error) {
	return convert(r.md, source)
}

// RenderPreview is Render for the preview of a note in a card, which is
// one link as a whole: see previewNodes.
func (r *Renderer) RenderPreview(source string) (template.HTML, error) {
	return convert(r.preview, source)
}

func convert(md goldmark.Markdown, source string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := md.Convert([]byte(source), &buf); err != nil {
		return "", fmt.Errorf("render markdown: %w", err)
	}
	// goldmark escapes all text and drops raw HTML and dangerous link
	// targets, because the unsafe option is off. The output is trusted.
	return template.HTML(buf.String()), nil //nolint:gosec // see comment above
}

// lines splits text into lines and marks which ones are inside a fenced
// code block, where tags and tasks must be ignored.
func lines(content string) (all []string, inCode []bool) {
	all = strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	inCode = make([]bool, len(all))
	fenced := false
	for i, line := range all {
		if isFence(line) {
			fenced = !fenced
			inCode[i] = true
			continue
		}
		inCode[i] = fenced
	}
	return all, inCode
}

// isFence reports whether a line opens or closes a fenced code block.
func isFence(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 {
		return false
	}
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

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
	"github.com/yuin/goldmark/renderer/html"
)

// Renderer converts Markdown to HTML. It is safe for concurrent use.
type Renderer struct {
	md goldmark.Markdown
}

// NewRenderer returns a renderer for GitHub-flavoured Markdown (tables,
// task lists, strikethrough, autolinks). Raw HTML in notes is never passed
// through, and a single line break stays a line break, as in Memos.
func NewRenderer() *Renderer {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(html.WithHardWraps()),
	)
	return &Renderer{md: md}
}

// Render converts Markdown to HTML that can be put in a page as is.
func (r *Renderer) Render(source string) (template.HTML, error) {
	var buf bytes.Buffer
	if err := r.md.Convert([]byte(source), &buf); err != nil {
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

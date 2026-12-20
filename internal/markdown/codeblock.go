package markdown

import (
	"html"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
)

// codeBlocks renders fenced code blocks like goldmark does, with colours
// when Highlight knows the language after the backticks.
type codeBlocks struct{}

// RegisterFuncs tells goldmark which nodes codeBlocks renders.
func (codeBlocks) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, renderCodeBlock)
}

// renderCodeBlock writes a fenced code block as <pre><code>.
func renderCodeBlock(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		_, _ = w.WriteString("</code></pre>\n")
		return ast.WalkContinue, nil
	}
	block := node.(*ast.FencedCodeBlock)
	language := string(block.Language(source))
	_, _ = w.WriteString("<pre><code")
	if language != "" {
		_, _ = w.WriteString(` class="language-` + html.EscapeString(language) + `"`)
	}
	_, _ = w.WriteString(">" + codeHTML(language, codeText(block, source)))
	return ast.WalkContinue, nil
}

// codeText is the text in a code block.
func codeText(block *ast.FencedCodeBlock, source []byte) string {
	var text strings.Builder
	for i := range block.Lines().Len() {
		line := block.Lines().At(i)
		text.Write(line.Value(source))
	}
	return text.String()
}

// codeHTML is code as HTML, coloured when its language is known.
func codeHTML(language, code string) string {
	if coloured, ok := Highlight(language, code); ok {
		return coloured
	}
	return html.EscapeString(code)
}

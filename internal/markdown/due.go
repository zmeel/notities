package markdown

import (
	"time"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/zmeel/notities/internal/due"
)

// dueDays shows the day of a task, "@15-03-2027", as a label.
type dueDays struct{}

// Extend adds the reading and the showing of days to goldmark.
func (dueDays) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithInlineParsers(util.Prioritized(dueParser{}, 500)))
	md.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(dueRenderer{}, 500)))
}

// dueDay is the day in the text of a task.
type dueDay struct {
	ast.BaseInline
	day  time.Time
	done bool // the task is ticked
}

var kindDue = ast.NewNodeKind("DueDay")

func (*dueDay) Kind() ast.NodeKind { return kindDue }

func (n *dueDay) Dump(source []byte, level int) { ast.DumpHelper(n, source, level, nil, nil) }

type dueParser struct{}

func (dueParser) Trigger() []byte { return []byte{'@'} }

// Parse reads a day where OpenTasks does: the first one on the line of the
// checkbox.
func (dueParser) Parse(parent ast.Node, block text.Reader, _ parser.Context) ast.Node {
	box, isTask := parent.FirstChild().(*extast.TaskCheckBox)
	lineNumber, _ := block.Position()
	before := block.PrecendingCharacter()
	if !isTask || lineNumber != 0 || hasDueDay(parent) || !unicode.IsSpace(before) && before != '(' {
		return nil
	}
	line, _ := block.PeekLine()
	day, length := due.ReadFixed(string(line))
	if length == 0 {
		return nil
	}
	block.Advance(length)
	return &dueDay{day: day, done: box.IsChecked}
}

func hasDueDay(parent ast.Node) bool {
	for node := parent.FirstChild(); node != nil; node = node.NextSibling() {
		if node.Kind() == kindDue {
			return true
		}
	}
	return false
}

type dueRenderer struct{}

// RegisterFuncs tells goldmark which nodes dueRenderer renders.
func (dueRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindDue, renderDueDay)
}

func renderDueDay(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	n := node.(*dueDay)
	if !entering {
		return ast.WalkContinue, nil
	}
	class, now := "due", time.Now()
	if !n.done && due.Days(n.day, now) < 0 {
		class += " is-late"
	}
	_, _ = w.WriteString(`<span class="` + class + `">` + due.Label(n.day, now) + `</span>`)
	return ast.WalkContinue, nil
}

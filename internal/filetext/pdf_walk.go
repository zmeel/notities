package filetext

import (
	"maps"
	"math"
	"strings"

	"github.com/ledongthuc/pdf"
)

// matrix is [a b c d e f] of a PDF: it moves, scales and turns a point.
type matrix [6]float64

func identity() matrix { return matrix{1, 0, 0, 1, 0, 0} }

func (m matrix) mul(n matrix) matrix {
	return matrix{
		m[0]*n[0] + m[1]*n[2], m[0]*n[1] + m[1]*n[3],
		m[2]*n[0] + m[3]*n[2], m[2]*n[1] + m[3]*n[3],
		m[4]*n[0] + m[5]*n[2] + n[4], m[4]*n[1] + m[5]*n[3] + n[5],
	}
}

func shift(x, y float64) matrix { return matrix{1, 0, 0, 1, x, y} }

// pdfState is what a page can save and restore.
type pdfState struct {
	ctm                  matrix
	font                 *pdfFont
	size, scale, leading float64
	charSpace, wordSpace float64
}

// pdfWalker follows the commands that draw a page, and collects the text. A
// PDF only says where letters go: a space or a new line is often no more than
// a jump, so those come from the distance to the text before.
type pdfWalker struct {
	state     pdfState
	saved     []pdfState
	tm, line  matrix
	resources pdf.Value
	fonts     map[string]*pdfFont // of these resources
	depth     int

	out        strings.Builder
	started    bool
	endX, endY float64 // where the last text ended
}

// Limits for pages that call themselves or never close what they open.
const (
	maxFormDepth  = 8
	maxSavedState = 1000
)

// walk follows the commands of a page, or of a drawing inside one.
func (w *pdfWalker) walk(commands, resources pdf.Value) {
	if commands.IsNull() || w.depth > maxFormDepth {
		return
	}
	before, fonts := w.resources, w.fonts
	w.resources, w.fonts = resources, map[string]*pdfFont{}
	defer func() { w.resources, w.fonts = before, fonts }()
	handlers := w.handlers()
	pdf.Interpret(commands, func(stack *pdf.Stack, name string) {
		args := make(pdfArgs, stack.Len())
		for i := len(args) - 1; i >= 0; i-- {
			args[i] = stack.Pop()
		}
		if handle := handlers[name]; handle != nil && w.out.Len() < maxText {
			handle(args)
		}
	})
}

// pdfArgs are the values before a command. One that is missing counts as 0.
type pdfArgs []pdf.Value

func (a pdfArgs) at(i int) pdf.Value {
	if i < len(a) {
		return a[i]
	}
	return pdf.Value{}
}

func (a pdfArgs) number(i int) float64 { return a.at(i).Float64() }

func (a pdfArgs) matrix() matrix {
	return matrix{a.number(0), a.number(1), a.number(2), a.number(3), a.number(4), a.number(5)}
}

func (w *pdfWalker) handlers() map[string]func(pdfArgs) {
	handlers := w.textHandlers()
	maps.Copy(handlers, map[string]func(pdfArgs){
		"q":  func(pdfArgs) { w.save() },
		"Q":  func(pdfArgs) { w.restore() },
		"cm": func(a pdfArgs) { w.state.ctm = a.matrix().mul(w.state.ctm) },
		"Do": func(a pdfArgs) { w.drawing(a.at(0).Name()) },
	})
	return handlers
}

func (w *pdfWalker) textHandlers() map[string]func(pdfArgs) {
	return map[string]func(pdfArgs){
		"BT": func(pdfArgs) { w.tm, w.line = identity(), identity() },
		"Tf": func(a pdfArgs) { w.state.font, w.state.size = w.font(a.at(0).Name()), a.number(1) },
		"Tc": func(a pdfArgs) { w.state.charSpace = a.number(0) },
		"Tw": func(a pdfArgs) { w.state.wordSpace = a.number(0) },
		"Tz": func(a pdfArgs) { w.state.scale = a.number(0) / 100 },
		"TL": func(a pdfArgs) { w.state.leading = a.number(0) },
		"Tm": func(a pdfArgs) { w.tm, w.line = a.matrix(), a.matrix() },
		"Td": func(a pdfArgs) { w.move(a.number(0), a.number(1)) },
		"TD": func(a pdfArgs) { w.state.leading = -a.number(1); w.move(a.number(0), a.number(1)) },
		"T*": func(pdfArgs) { w.move(0, -w.state.leading) },
		"Tj": func(a pdfArgs) { w.show(a.at(0).RawString()) },
		"TJ": func(a pdfArgs) { w.showAll(a.at(0)) },
		"'":  func(a pdfArgs) { w.move(0, -w.state.leading); w.show(a.at(0).RawString()) },
		"\"": func(a pdfArgs) { w.move(0, -w.state.leading); w.show(a.at(2).RawString()) },
	}
}

func (w *pdfWalker) save() {
	if len(w.saved) < maxSavedState {
		w.saved = append(w.saved, w.state)
	}
}

func (w *pdfWalker) restore() {
	if n := len(w.saved) - 1; n >= 0 {
		w.state, w.saved = w.saved[n], w.saved[:n]
	}
}

// drawing walks through a drawing with a name, which can hold text too.
func (w *pdfWalker) drawing(name string) {
	if form := w.resources.Key("XObject").Key(name); form.Key("Subtype").Name() == "Form" {
		w.form(form)
	}
}

// fields walks through what is on top of a page, such as the answers in a
// form.
func (w *pdfWalker) fields(list pdf.Value) {
	for i := range list.Len() {
		if look := list.Index(i).Key("AP").Key("N"); look.Kind() == pdf.Stream {
			w.state = pdfState{ctm: identity(), scale: 1}
			w.out.WriteByte('\n')
			w.form(look)
		}
	}
}

func (w *pdfWalker) form(form pdf.Value) {
	state, tm, line := w.state, w.tm, w.line
	if m := form.Key("Matrix"); m.Len() == 6 {
		w.state.ctm = matrix{m.Index(0).Float64(), m.Index(1).Float64(), m.Index(2).Float64(),
			m.Index(3).Float64(), m.Index(4).Float64(), m.Index(5).Float64()}.mul(w.state.ctm)
	}
	resources := form.Key("Resources")
	if resources.IsNull() {
		resources = w.resources
	}
	w.depth++
	w.walk(form, resources)
	w.depth--
	w.state, w.tm, w.line = state, tm, line
}

func (w *pdfWalker) font(name string) *pdfFont {
	if f, known := w.fonts[name]; known {
		return f
	}
	f := newPDFFont(w.resources.Key("Font").Key(name))
	w.fonts[name] = f
	return f
}

func (w *pdfWalker) move(x, y float64) {
	w.line = shift(x, y).mul(w.line)
	w.tm = w.line
}

// showAll shows texts with a jump between them, in thousandths of the size.
func (w *pdfWalker) showAll(parts pdf.Value) {
	for i := range parts.Len() {
		if part := parts.Index(i); part.Kind() == pdf.String {
			w.show(part.RawString())
		} else {
			w.advance(-part.Float64() / 1000 * w.state.size)
		}
	}
}

func (w *pdfWalker) advance(x float64) { w.tm = shift(x*w.state.scale, 0).mul(w.tm) }

func (w *pdfWalker) show(raw string) {
	if w.state.font == nil || raw == "" {
		return
	}
	at := w.tm.mul(w.state.ctm)
	w.separate(at)
	w.out.WriteString(w.state.font.text(raw))
	width, letters, spaces := w.state.font.measure(raw)
	w.advance(width*w.state.size + float64(letters)*w.state.charSpace + float64(spaces)*w.state.wordSpace)
	end := w.tm.mul(w.state.ctm)
	w.started, w.endX, w.endY = true, end[4], end[5]
}

// How far apart two texts are, in parts of the letter size, before they are
// two words or two lines.
const (
	wordGap = 0.17
	lineGap = 0.5
)

// separate writes a space or a new line when the text at a place does not
// follow the text before it.
func (w *pdfWalker) separate(at matrix) {
	if !w.started {
		return
	}
	size := math.Abs(w.state.size)
	width, height := size*math.Hypot(at[0], at[1]), size*math.Hypot(at[2], at[3])
	x, y := at[4]-w.endX, at[5]-w.endY
	if length := math.Hypot(at[0], at[1]); length > 0 { // along the line, and away from it
		x, y = (x*at[0]+y*at[1])/length, (y*at[0]-x*at[1])/length
	}
	switch {
	case math.Abs(y) > lineGap*height || x < -lineGap*width:
		w.out.WriteByte('\n')
	case x > wordGap*width:
		w.out.WriteByte(' ')
	}
}

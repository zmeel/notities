package web

import (
	"fmt"
	"html/template"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// templateFuncs are the helpers templates can call.
func (s *Server) templateFuncs() template.FuncMap {
	return template.FuncMap{
		"title":        noteTitle,
		"summary":      noteSummary,
		"markdown":     s.renderMarkdown,
		"snippet":      highlightSnippet,
		"date":         shortDate,
		"datetime":     longDate,
		"crumbs":       crumbs,
		"treeData":     newTreeData,
		"noteList":     newNoteList,
		"topicOptions": topicOptions,
	}
}

// noteTitle is the title shown for a note, also when it has no text at all.
func noteTitle(note store.Note) string {
	if title := markdown.DisplayTitle(note.Title, note.Content); title != "" {
		return title
	}
	return "Naamloze notitie"
}

func noteSummary(note store.Note) string {
	return markdown.Summary(note.Title, note.Content)
}

func (s *Server) renderMarkdown(source string) template.HTML {
	html, err := s.markdown.Render(source)
	if err != nil {
		slog.Error("render markdown", "error", err)
		return template.HTML("<p>" + template.HTMLEscapeString(source) + "</p>") //nolint:gosec // escaped
	}
	return html
}

// highlightSnippet escapes a search snippet and turns the match markers
// from the store into <mark> elements.
func highlightSnippet(snippet string) template.HTML {
	escaped := template.HTMLEscapeString(snippet)
	marked := strings.NewReplacer(store.SnippetStart, "<mark>", store.SnippetEnd, "</mark>").Replace(escaped)
	return template.HTML(marked) //nolint:gosec // the text was escaped above
}

var shortMonths = [...]string{"jan", "feb", "mrt", "apr", "mei", "jun",
	"jul", "aug", "sep", "okt", "nov", "dec"}

var longMonths = [...]string{"januari", "februari", "maart", "april", "mei", "juni",
	"juli", "augustus", "september", "oktober", "november", "december"}

// shortDate formats a date like "16 dec 2026".
func shortDate(t time.Time) string {
	t = t.Local()
	return fmt.Sprintf("%d %s %d", t.Day(), shortMonths[t.Month()-1], t.Year())
}

// longDate formats a moment like "16 december 2026, 14:03".
func longDate(t time.Time) string {
	t = t.Local()
	return fmt.Sprintf("%d %s %d, %s", t.Day(), longMonths[t.Month()-1], t.Year(), t.Format("15:04"))
}

// crumb is one step in the breadcrumb trail.
type crumb struct {
	Label string
	URL   string
}

// crumbs returns the trail to a topic. With includeSelf false the topic
// itself is left out, because the page heading already shows it.
func crumbs(tree *store.Tree, topicID int64, includeSelf bool) []crumb {
	if topicID == 0 {
		return []crumb{{"Ongesorteerd", "/unsorted"}}
	}
	path := tree.Path(topicID)
	if !includeSelf && len(path) > 0 {
		path = path[:len(path)-1]
	}
	trail := make([]crumb, 0, len(path))
	for _, node := range path {
		trail = append(trail, crumb{node.Name, "/topics/" + strconv.FormatInt(node.ID, 10)})
	}
	return trail
}

// treeData feeds the recursive "topic-tree" template.
type treeData struct {
	Nodes   []*store.TopicNode
	Current int64
}

func newTreeData(nodes []*store.TopicNode, current int64) treeData {
	return treeData{Nodes: nodes, Current: current}
}

// noteList feeds the "note-list" template.
type noteList struct {
	Notes    []store.Note
	Tree     *store.Tree
	Back     string // where to return after moving notes; "" hides the move controls
	ShowPath bool   // show the topic of each note
}

func newNoteList(notes []store.Note, tree *store.Tree, back string, showPath bool) noteList {
	return noteList{Notes: notes, Tree: tree, Back: back, ShowPath: showPath}
}

// option is one entry in a <select>.
type option struct {
	Value    string
	Label    string
	Selected bool
}

// topicOptions lists all topics as an indented tree for a <select>. The
// first option, with value 0, carries noneLabel. The topic exclude and its
// subtopics are left out, so a topic cannot be moved below itself.
func topicOptions(tree *store.Tree, selected, exclude int64, noneLabel string) []option {
	options := []option{{"0", noneLabel, selected == 0}}
	for _, node := range tree.Flat() {
		if exclude != 0 && tree.IsInside(node.ID, exclude) {
			continue
		}
		label := strings.Repeat("   ", node.Depth) + node.Name
		options = append(options, option{strconv.FormatInt(node.ID, 10), label, node.ID == selected})
	}
	return options
}

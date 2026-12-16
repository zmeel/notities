package web

import (
	"fmt"
	"html/template"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

// templateFuncs are the helpers templates can call.
func (s *Server) templateFuncs() template.FuncMap {
	return template.FuncMap{
		"asset":        s.assetURL,
		"title":        noteTitle,
		"summary":      noteSummary,
		"markdown":     s.renderMarkdown,
		"snippet":      highlightSnippet,
		"date":         shortDate,
		"datetime":     longDate,
		"crumbs":       crumbs,
		"mark":         newTopicMark,
		"mainTopic":    mainTopic,
		"ago":          ago,
		"minus":        func(a, b int) int { return a - b },
		"treeData":     newTreeData,
		"treeLink":     newTreeLink,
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

// highlightSnippet removes Markdown syntax from a search snippet, escapes
// it and turns the match markers from the store into <mark> elements.
func highlightSnippet(snippet string) template.HTML {
	escaped := template.HTMLEscapeString(plainSnippet(snippet))
	marked := strings.NewReplacer(store.SnippetStart, "<mark>", store.SnippetEnd, "</mark>").Replace(escaped)
	return template.HTML(marked) //nolint:gosec // the text was escaped above
}

// plainSnippet turns the lines of a snippet into one line of plain text,
// like the summaries in note lists.
func plainSnippet(snippet string) string {
	var parts []string
	for _, line := range strings.Split(snippet, "\n") {
		if text := markdown.PlainText(line); text != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, " · ")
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

// trail is the breadcrumb above a page: the mark of the main topic and the
// steps leading to the page.
type trail struct {
	Mark  topicMark
	Steps []crumb
}

// crumbs returns the trail to a topic. With includeSelf false the topic
// itself is left out, because the page heading already shows it.
func crumbs(tree *store.Tree, topicID int64, includeSelf bool) trail {
	if topicID == 0 {
		return trail{Steps: []crumb{{"Ongesorteerd", "/unsorted"}}}
	}
	path := tree.Path(topicID)
	if !includeSelf && len(path) > 0 {
		path = path[:len(path)-1]
	}
	steps := make([]crumb, 0, len(path))
	for _, node := range path {
		steps = append(steps, crumb{node.Name, topicURL(node.ID)})
	}
	return trail{Mark: newTopicMark(tree, topicID), Steps: steps}
}

// hueCount is the number of colours for main topics, as defined in app.css.
const hueCount = 6

// topicMark is the coloured square with the first letter of a main topic.
// Everything below "Huis" shares the colour of "Huis".
type topicMark struct {
	Letter string // "" when the note or topic has no main topic
	Hue    int
}

func newTopicMark(tree *store.Tree, topicID int64) topicMark {
	root := mainTopic(tree, topicID)
	if root == nil {
		return topicMark{}
	}
	letter, _ := utf8.DecodeRuneInString(root.Name)
	return topicMark{Letter: strings.ToUpper(string(letter)), Hue: creationRank(tree, root.ID) % hueCount}
}

// mainTopic returns the top-level topic above a topic, or nil for unsorted.
func mainTopic(tree *store.Tree, topicID int64) *store.TopicNode {
	path := tree.Path(topicID)
	if len(path) == 0 {
		return nil
	}
	return path[0]
}

// creationRank counts the main topics made before this one. Colours follow
// that rank rather than the sidebar order, so a topic keeps its colour when
// the user changes the order.
func creationRank(tree *store.Tree, id int64) int {
	rank := 0
	for _, root := range tree.Roots {
		if root.ID < id {
			rank++
		}
	}
	return rank
}

// ago describes how long ago something happened, like "3 uur geleden".
func ago(t time.Time) string {
	return agoAt(t, time.Now())
}

func agoAt(t, now time.Time) string {
	elapsed := now.Sub(t)
	days := int(elapsed.Hours() / 24)
	switch {
	case elapsed < time.Minute:
		return "zojuist"
	case elapsed < time.Hour:
		return fmt.Sprintf("%d min geleden", int(elapsed.Minutes()))
	case elapsed < 24*time.Hour:
		return fmt.Sprintf("%d uur geleden", int(elapsed.Hours()))
	case days == 1:
		return "gisteren"
	case days < 7:
		return fmt.Sprintf("%d dagen geleden", days)
	}
	return shortDate(t)
}

// treeData feeds the recursive "topic-tree" template.
type treeData struct {
	Tree    *store.Tree
	Nodes   []*store.TopicNode
	Current int64
}

func newTreeData(tree *store.Tree, nodes []*store.TopicNode, current int64) treeData {
	return treeData{Tree: tree, Nodes: nodes, Current: current}
}

// Open reports whether a topic is unfolded in the sidebar: it is when the
// current page lies inside it.
func (d treeData) Open(id int64) bool {
	return d.Current != 0 && d.Tree.IsInside(d.Current, id)
}

// treeLink feeds the "tree-link" template: one topic in the sidebar.
type treeLink struct {
	Tree    *store.Tree
	Node    *store.TopicNode
	Current int64
}

func newTreeLink(tree *store.Tree, node *store.TopicNode, current int64) treeLink {
	return treeLink{Tree: tree, Node: node, Current: current}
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

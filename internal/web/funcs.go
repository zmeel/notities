package web

import (
	"cmp"
	"fmt"
	"html/template"
	"log/slog"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zmeel/notities/internal/due"
	"github.com/zmeel/notities/internal/gpx"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/photos"
	"github.com/zmeel/notities/internal/store"
)

// templateFuncs are the helpers templates can call.
func (s *Server) templateFuncs() template.FuncMap {
	funcs := template.FuncMap{
		"asset":        s.assetURL,
		"markdown":     s.renderMarkdown,
		"crumbs":       crumbs,
		"mark":         newTopicMark,
		"minus":        func(a, b int) int { return a - b },
		"add":          func(a, b int) int { return a + b },
		"treeData":     newTreeData,
		"treeLink":     newTreeLink,
		"topicOptions": topicOptions,
		"byNoteCount":  byNoteCount,
	}
	maps.Copy(funcs, panelFuncs())
	maps.Copy(funcs, textFuncs())
	maps.Copy(funcs, noteFuncs())
	maps.Copy(funcs, listFuncs())
	return funcs
}

// listFuncs feed the lists of notes and the folders of the photo library.
func listFuncs() template.FuncMap {
	return template.FuncMap{
		"noteList":    newNoteList,
		"archiveList": newArchiveList,
		"photoURL":    photos.URL,
		"photoLine":   photos.Markdown,
		"photoFolder": photoFolderOf,
	}
}

// panelFuncs feed the panels and cards of the home page and topic pages.
func panelFuncs() template.FuncMap {
	return template.FuncMap{
		"panel":      newHomePanel,
		"notesIn":    newNotesList,
		"notable":    notable,
		"subtopic":   newSubtopicPanel,
		"noteCards":  newNoteCardList,
		"linkCard":   newLinkCardData,
		"topicMatch": newTopicMatch,
	}
}

// noteFuncs help to show notes, their files and their versions.
func noteFuncs() template.FuncMap {
	return template.FuncMap{
		"fileURL":      attachmentURL,
		"fileKind":     fileKind,
		"isImage":      isImage,
		"weekDays":     func() []string { return slices.Concat(shortDays[1:], shortDays[:1]) },
		"noteTabs":     newNoteTabs,
		"pageWith":     pageWith,
		"versionTitle": func(v store.Version) string { return markdown.DisplayTitle(v.Title, v.Content) },
	}
}

// textFuncs turn notes, dates and sizes into text.
func textFuncs() template.FuncMap {
	return template.FuncMap{
		"title":    noteTitle,
		"dueLabel": func(day time.Time) string { return due.Label(day, time.Now()) },
		"daysLate": func(day time.Time) int { return max(0, -due.Days(day, time.Now())) },
		"summary":  noteSummary,
		"snippet":  highlightSnippet,
		"date":     shortDate,
		"datetime": longDate,
		"ago":      ago,
		"fileSize": fileSize,
		"number":   gpx.Number,
		"day":      func(t time.Time) int { return t.Local().Day() },
		"month":    func(t time.Time) string { return shortMonths[t.Local().Month()-1] },
		"dayLabel": dayLabel,
		"fullDay":  fullDay,
		"count":    countOf,
	}
}

// countOf writes a number with the right word: "1 notitie", "3 notities".
func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// noteTabs is the data of the tabs above a note; Current is "read" or
// "history".
type noteTabs struct {
	Note    store.Note
	Current string
}

func newNoteTabs(note store.Note, current string) noteTabs {
	return noteTabs{Note: note, Current: current}
}

// pageWith is the same page about something else, for a partial that shows
// one part of the page.
func pageWith(p *page, data any) *page {
	part := *p
	part.Data = data
	return &part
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

// dayLabel is a quiet date for lists: "vandaag", "gisteren" or "16 dec".
func dayLabel(t time.Time) string {
	return dayLabelAt(t, time.Now())
}

func dayLabelAt(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	day := func(x time.Time) time.Time { return time.Date(x.Year(), x.Month(), x.Day(), 0, 0, 0, 0, time.Local) }
	switch days := int(day(now).Sub(day(t)).Hours() / 24); days {
	case 0:
		return "vandaag"
	case 1:
		return "gisteren"
	}
	if t.Year() != now.Year() {
		return shortDate(t)
	}
	return fmt.Sprintf("%d %s", t.Day(), shortMonths[t.Month()-1])
}

var weekdays = [...]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}

// fullDay formats a day like "zondag 20 december 2026".
func fullDay(t time.Time) string {
	t = t.Local()
	return fmt.Sprintf("%s %d %s %d", weekdays[t.Weekday()], t.Day(), longMonths[t.Month()-1], t.Year())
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

// trail is the breadcrumb above a page: the steps after "Notities" that
// lead to the level above it.
type trail struct {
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
	return trail{Steps: steps}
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

// byNoteCount returns the topics with the most notes first, counting the
// notes in their subtopics too. Topics with as many notes keep their order.
func byNoteCount(nodes []*store.TopicNode) []*store.TopicNode {
	sorted := slices.Clone(nodes)
	slices.SortStableFunc(sorted, func(a, b *store.TopicNode) int {
		return cmp.Compare(b.TotalCount, a.TotalCount)
	})
	return sorted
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
	Restore  bool   // the selected notes are taken out of the archive instead
}

func newNoteList(notes []store.Note, tree *store.Tree, back string, showPath bool) noteList {
	return noteList{Notes: notes, Tree: tree, Back: back, ShowPath: showPath}
}

// newArchiveList is the list of the archive page: with the topic of each
// note, and a button to bring the selected notes back.
func newArchiveList(notes []store.Note, tree *store.Tree) noteList {
	return noteList{Notes: notes, Tree: tree, Back: archiveURL, ShowPath: true, Restore: true}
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

// fileSize writes a size the way people read it: "830 kB", "4,2 MB".
func fileSize(bytes int64) string {
	switch {
	case bytes < 1000:
		return fmt.Sprintf("%d bytes", bytes)
	case bytes < 1000*1000:
		return fmt.Sprintf("%d kB", (bytes+500)/1000)
	default:
		return strings.Replace(fmt.Sprintf("%.1f MB", float64(bytes)/1e6), ".", ",", 1)
	}
}

package web

import (
	"context"
	"errors"
	"html/template"
	"math/rand/v2"
	"net/http"
	"slices"
	"time"

	"github.com/zmeel/notities/internal/backup"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

const (
	recentOnHome  = 4   // notes under "Recent gewijzigd"
	pinnedExcerpt = 140 // characters of text under each note in "Vastgemaakt"
	imagesOnHome  = 6   // images under "Afbeeldingen"; CSS shows 4 when the panel is narrow

	// notableHeading marks a note that needs a look, such as the Fail2Ban
	// summary on a day with unusual bans; lists of notes show a label then.
	notableHeading = "Opvallend"
)

// homeData holds the blocks of the home page. A block without content is
// nil or empty, and the page leaves it out.
type homeData struct {
	Rows      [][]homeBlock // the panels to show, row by row
	Today     *todayPanel   // nil when there is no calendar
	Featured  *noteBlock
	About     aboutData
	Security  []store.Note // the notes tagged store.SecurityTag, the last changed first
	Images    []imageBlock // a different selection each day
	Pinned    []noteBlock  // every pinned note, with a short piece of text
	Recent    []store.Note
	Tasks     []taskItem // the first open tasks
	TaskCount int        // all open tasks
}

// noteBlock is a note shown with the start of its text and its first image.
// The text is either rendered Markdown (Preview) or plain text (Excerpt).
type noteBlock struct {
	Note    store.Note
	Preview template.HTML
	Excerpt string
	Image   *store.Attachment
}

// homePanel is what the template of one home page panel needs: the page,
// with the homeData in its Data, and which panel to show.
type homePanel struct {
	Page  *page
	Block homeBlock
}

func newHomePanel(p *page, block homeBlock) homePanel {
	return homePanel{Page: p, Block: block}
}

// notesList is what the template "dated-notes" needs: the page, for the
// names of the topics, and the notes to list.
type notesList struct {
	Page  *page
	Notes []store.Note
}

func newNotesList(p *page, notes []store.Note) notesList {
	return notesList{Page: p, Notes: notes}
}

// notable reports whether a note has the heading notableHeading.
func notable(n store.Note) bool {
	return markdown.HasHeading(n.Content, notableHeading)
}

// aboutData are the numbers under "Over je notities".
type aboutData struct {
	Notes, Topics, Subtopics, Unsorted, Tasks int

	Biggest    *store.TopicNode // the main topic with the most notes
	LastBackup time.Time        // zero when there is no copy
}

// home shows the main page: panels with notes, topics, numbers, an image
// and open tasks, like a wiki's main page. Which panels, and where, is set
// on the settings page.
func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	p, err := s.basePage(w, r)
	var settings appSettings
	if err == nil {
		settings, err = s.loadSettings(r.Context())
	}
	if err == nil {
		p.Data, err = s.homeData(r.Context(), p, settings.Home, time.Now())
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.execute(w, r, "home", "layout.html", p, http.StatusOK)
}

func (s *Server) homeData(ctx context.Context, p *page, layout homeLayout, now time.Time) (homeData, error) {
	day := dayNumber(now)
	d := homeData{Rows: layout.blocks()}
	var errs [6]error
	d.Featured, errs[0] = s.featuredBlock(ctx, day)
	d.Pinned, d.Recent, errs[1] = s.pinnedAndRecent(ctx)
	d.Security, errs[2] = s.store.Notes(ctx, store.NoteFilter{Tag: store.SecurityTag})
	d.Images, errs[3] = s.imagesOfTheDay(ctx, day)
	d.Tasks, d.TaskCount, errs[4] = s.homeTasks(ctx)
	d.Today, errs[5] = s.todayOnHome(ctx, now)
	d.About = s.about(p.Tree, p.Unsorted, d.TaskCount)
	return d, errors.Join(errs[:]...)
}

// dayNumber counts calendar days in local time, so that the featured note
// and the images change at midnight.
func dayNumber(t time.Time) int64 {
	year, month, day := t.Local().Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Unix() / (24 * 60 * 60)
}

func (s *Server) featuredBlock(ctx context.Context, day int64) (*noteBlock, error) {
	note, err := s.store.FeaturedNote(ctx, day)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return s.noteBlock(ctx, note)
}

func (s *Server) noteBlock(ctx context.Context, note store.Note) (*noteBlock, error) {
	block := s.cardBlock(note)
	image, err := s.store.FirstImage(ctx, note.ID)
	if errors.Is(err, store.ErrNotFound) {
		return &block, nil
	}
	if err != nil {
		return nil, err
	}
	block.Image = &image
	return &block, nil
}

// pinnedAndRecent returns the pinned notes, each with a piece of its text,
// and the most recently changed notes.
func (s *Server) pinnedAndRecent(ctx context.Context) ([]noteBlock, []store.Note, error) {
	pinned, err := s.store.Notes(ctx, store.NoteFilter{Pinned: true})
	if err != nil {
		return nil, nil, err
	}
	blocks := make([]noteBlock, len(pinned))
	for i, note := range pinned {
		blocks[i] = noteBlock{Note: note, Excerpt: markdown.Excerpt(note.Title, note.Content, pinnedExcerpt)}
	}
	recent, err := s.store.RecentNotes(ctx, recentOnHome)
	return blocks, recent, err
}

// imagesOfTheDay picks a few images for the home page, a different choice
// each day, from the attachments and the photos that notes link to.
func (s *Server) imagesOfTheDay(ctx context.Context, day int64) ([]imageBlock, error) {
	files, err := s.store.ImagesOfTheDay(ctx, day, imagesOnHome)
	if err != nil {
		return nil, err
	}
	images, err := s.withNotes(ctx, files)
	if err != nil {
		return nil, err
	}
	linked, err := s.linkedPhotos(ctx)
	return pickOfTheDay(slices.Concat(images, linked), day, imagesOnHome), err
}

// pickOfTheDay shuffles the images the same way all day and keeps count.
func pickOfTheDay(images []imageBlock, day int64, count int) []imageBlock {
	shuffle := rand.New(rand.NewPCG(uint64(day), 0))
	shuffle.Shuffle(len(images), func(i, j int) { images[i], images[j] = images[j], images[i] })
	return images[:min(count, len(images))]
}

func (s *Server) homeTasks(ctx context.Context) ([]taskItem, int, error) {
	groups, err := s.openTasks(ctx)
	items, total := firstTasks(groups, homeTaskLimit)
	return items, total, err
}

func (s *Server) about(tree *store.Tree, unsorted, tasks int) aboutData {
	a := aboutData{Notes: unsorted, Topics: len(tree.Roots), Unsorted: unsorted, Tasks: tasks}
	a.Subtopics = tree.Len() - a.Topics
	for _, root := range tree.Roots {
		a.Notes += root.TotalCount
		if a.Biggest == nil || root.TotalCount > a.Biggest.TotalCount {
			a.Biggest = root
		}
	}
	if s.cfg.BackupDir != "" {
		a.LastBackup = backup.Latest(s.cfg.BackupDir)
	}
	return a
}

package web

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/zmeel/notities/internal/backup"
	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

const (
	recentOnHome   = 4   // notes under "Recent gewijzigd", after the one under "Actueel"
	forgottenLimit = 4   // notes under "Wist je nog …"
	forgottenAfter = 90  // days without a change before a note counts as forgotten
	excerptLength  = 320 // characters of text under "Uitgelicht" and "Actueel"
)

// homeData holds the blocks of the home page. A block without content is
// nil or empty, and the page leaves it out.
type homeData struct {
	Rows      [][]homeBlock // the panels to show, row by row
	Featured  *noteBlock
	About     aboutData
	Forgotten []store.Note
	Image     *imageBlock
	Current   *noteBlock // the most recently changed note
	Recent    []store.Note
	Tasks     []taskItem // the first open tasks
	TaskCount int        // all open tasks
}

// noteBlock is a note shown with a piece of its text and its first image.
type noteBlock struct {
	Note    store.Note
	Excerpt string
	Image   *store.Attachment
}

// imageBlock is an image together with the note it belongs to.
type imageBlock struct {
	File store.Attachment
	Note store.Note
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
	before := now.AddDate(0, 0, -forgottenAfter)
	d := homeData{Rows: layout.blocks()}
	var errs [5]error
	d.Featured, errs[0] = s.featuredBlock(ctx, day)
	d.Current, d.Recent, errs[1] = s.recentBlocks(ctx, layout.Has("current"))
	d.Forgotten, errs[2] = s.store.ForgottenNotes(ctx, before, day, forgottenLimit)
	d.Image, errs[3] = s.imageBlock(ctx, day)
	d.Tasks, d.TaskCount, errs[4] = s.homeTasks(ctx)
	d.About = s.about(p.Tree, p.Unsorted, d.TaskCount)
	return d, errors.Join(errs[:]...)
}

// dayNumber counts calendar days in local time, so that the featured note,
// the image and the forgotten notes change at midnight.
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
	block := &noteBlock{Note: note, Excerpt: markdown.Excerpt(note.Title, note.Content, excerptLength)}
	image, err := s.store.FirstImage(ctx, note.ID)
	if errors.Is(err, store.ErrNotFound) {
		return block, nil
	}
	if err != nil {
		return nil, err
	}
	block.Image = &image
	return block, nil
}

// recentBlocks returns the most recently changed note with its text, and
// the notes changed before it. When "Actueel" is not shown, the list under
// "Recent gewijzigd" starts with that note itself.
func (s *Server) recentBlocks(ctx context.Context, currentShown bool) (*noteBlock, []store.Note, error) {
	notes, err := s.store.RecentNotes(ctx, recentOnHome+1)
	if err != nil || len(notes) == 0 {
		return nil, nil, err
	}
	current, err := s.noteBlock(ctx, notes[0])
	if currentShown {
		return current, notes[1:], err
	}
	return current, notes[:min(len(notes), recentOnHome)], err
}

func (s *Server) imageBlock(ctx context.Context, day int64) (*imageBlock, error) {
	file, err := s.store.ImageOfTheDay(ctx, day)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	note, err := s.store.Note(ctx, file.NoteID)
	if err != nil {
		return nil, err
	}
	return &imageBlock{File: file, Note: note}, nil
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

package vulns

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// NoteTitle is the title of the note with the report.
const NoteTitle = "Beveiligingsmeldingen"

// Settings the checker keeps between runs.
const (
	settingNote = "vulns_note"       // the id of the note
	settingSeen = "vulns_seen"       // the findings of the last check, to spot new ones
	settingDay  = "vulns_checked_on" // the day of the last check, as 2006-01-02
)

// save writes the report in its note. A changed report is a new version of
// the note; an unchanged one only gets the new time of the check. New
// findings pin the note to the home page, and no findings unpin it.
func (c Checker) save(ctx context.Context, report Report) error {
	settings, err := c.Store.Settings(ctx)
	if err != nil {
		return err
	}
	now := c.Now()
	id, err := c.writeNote(ctx, settings, report.Markdown(), now)
	if err != nil {
		return err
	}
	keys := findingKeys(report.Findings)
	if err := c.pin(ctx, id, keys, strings.Split(settings[settingSeen], "\n")); err != nil {
		return err
	}
	return c.Store.SaveSettings(ctx, map[string]string{
		settingNote: strconv.FormatInt(id, 10), settingSeen: strings.Join(keys, "\n"), settingDay: now.Format(time.DateOnly),
	})
}

// writeNote updates the note, or makes it again when it is gone.
func (c Checker) writeNote(ctx context.Context, settings map[string]string, body string, now time.Time) (int64, error) {
	text := CheckedLine(now) + "\n\n" + body
	id, _ := strconv.ParseInt(settings[settingNote], 10, 64)
	note, err := c.Store.Note(ctx, id)
	switch {
	case id == 0 || errors.Is(err, store.ErrNotFound):
		return c.Store.CreateNote(ctx, store.NoteInput{Title: NoteTitle, Content: text})
	case err != nil:
		return 0, err
	case bodyOf(note.Content) == body:
		return id, c.Store.EditContents(ctx, []int64{id}, func([]string) ([]string, error) { return []string{text}, nil })
	}
	in := store.NoteInput{Title: note.Title, Content: text, Tags: note.Tags}
	return id, c.Store.UpdateNote(ctx, id, in)
}

// bodyOf is the note without its first paragraph, the time of the check.
func bodyOf(content string) string {
	_, body, _ := strings.Cut(content, "\n\n")
	return body
}

func (c Checker) pin(ctx context.Context, id int64, keys, seen []string) error {
	if len(keys) == 0 {
		return c.Store.SetPinned(ctx, id, false)
	}
	for _, key := range keys {
		if !slices.Contains(seen, key) {
			return c.Store.SetPinned(ctx, id, true)
		}
	}
	return nil
}

// findingKeys name each finding by app, package, version and id.
func findingKeys(findings []Finding) []string {
	keys := make([]string, 0, len(findings))
	for _, f := range findings {
		keys = append(keys, fmt.Sprintf("%s|%s|%s|%s", f.Package.App, f.Package.Name, f.Package.Version, f.ID))
	}
	slices.Sort(keys)
	return keys
}

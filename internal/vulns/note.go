package vulns

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// NoteTitle is the title of the note with the report.
const NoteTitle = "Beveiligingsmeldingen"

// Settings the checker keeps between runs.
const (
	settingNote    = "vulns_note"       // the id of the note
	settingDay     = "vulns_checked_on" // the day of the last check, as 2006-01-02
	settingSources = "vulns_sources"    // the apps of the last check, as in NOTITIES_VULN_REPOS
)

// save writes the report in its note. A changed report is a new version of
// the note; an unchanged one only gets the new time of the check. The note
// ends with the security tag, so the home page shows it under "Beveiliging".
func (c Checker) save(ctx context.Context, report Report) error {
	settings, err := c.Store.Settings(ctx)
	if err != nil {
		return err
	}
	now := c.Now()
	id, err := c.writeNote(ctx, settings, report.Markdown()+store.SecurityTagLine, now)
	if err != nil {
		return err
	}
	return c.Store.SaveSettings(ctx, map[string]string{
		settingNote: strconv.FormatInt(id, 10), settingDay: now.Format(time.DateOnly),
		settingSources: sourceList(c.Sources),
	})
}

// writeNote updates the note, or makes it again when it is gone.
func (c Checker) writeNote(ctx context.Context, settings map[string]string, body string, now time.Time) (int64, error) {
	text := CheckedLine(now) + "\n\n" + body
	id, _ := strconv.ParseInt(settings[settingNote], 10, 64)
	note, err := c.Store.Note(ctx, id)
	switch {
	case id == 0 || errors.Is(err, store.ErrNotFound):
		return c.Store.CreateNote(ctx, store.NoteInput{Title: NoteTitle, Content: text, Tags: []string{store.SecurityTag}})
	case err != nil:
		return 0, err
	case bodyOf(note.Content) == body:
		return id, c.Store.EditContents(ctx, []int64{id}, func([]string) ([]string, error) { return []string{text}, nil })
	}
	in := store.NoteInput{Title: note.Title, Content: text, Tags: []string{store.SecurityTag}}
	return id, c.Store.UpdateNote(ctx, id, in)
}

// bodyOf is the note without its first paragraph, the time of the check.
func bodyOf(content string) string {
	_, body, _ := strings.Cut(content, "\n\n")
	return body
}

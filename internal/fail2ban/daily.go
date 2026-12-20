package fail2ban

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// NoteTitle is the title of the note with the summary.
const NoteTitle = "Fail2Ban"

const (
	period        = 24 * time.Hour   // the bans one summary covers
	checkInterval = 5 * time.Minute  // how often Run looks whether the summary is due
	retryInterval = time.Hour        // the wait after a failed summary
	keptDays      = 30               // days of counts kept for the trend
	settingNote   = "fail2ban_note"  // the id of the note
	settingDay    = "fail2ban_day"   // the day of the last summary, as 2006-01-02
	settingDays   = "fail2ban_daily" // the counts of earlier days, as "2006-01-02:12 ..."
)

// Notes is what the summary needs of the database; store.Store is one.
type Notes interface {
	Settings(ctx context.Context) (map[string]string, error)
	SaveSettings(ctx context.Context, values map[string]string) error
	Note(ctx context.Context, id int64) (store.Note, error)
	CreateNote(ctx context.Context, in store.NoteInput) (int64, error)
	UpdateNote(ctx context.Context, id int64, in store.NoteInput) error
	SetPinned(ctx context.Context, id int64, pinned bool) error
}

// Daily writes a summary of the bans of Fail2Ban in the note "Fail2Ban"
// once a day, from Hour on.
type Daily struct {
	Store Notes
	Path  string   // the database of Fail2Ban, fail2ban.sqlite3
	Watch []string // jails where a single ban pins the note
	Hour  int
	Now   func() time.Time
}

// Run writes the summary every day until ctx ends. A restart after Hour
// writes the day's summary at once; a failure is tried again an hour later.
func (d Daily) Run(ctx context.Context) {
	for {
		wait := checkInterval
		if err := d.WriteToday(ctx); err != nil && ctx.Err() == nil {
			slog.Error("fail2ban summary", "error", err)
			wait = retryInterval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// WriteToday writes the summary when it is due and not written yet today.
func (d Daily) WriteToday(ctx context.Context) error {
	now := d.Now()
	if now.Hour() < d.Hour {
		return nil
	}
	settings, err := d.Store.Settings(ctx)
	if err != nil {
		return err
	}
	if settings[settingDay] == now.Format(time.DateOnly) {
		return nil
	}
	return d.Write(ctx, now, settings)
}

// Write summarizes the bans of the period before now. Unusual bans pin the
// note; it stays pinned until it is unpinned by hand, so no alert goes unseen.
func (d Daily) Write(ctx context.Context, now time.Time, settings map[string]string) error {
	snap, err := Read(ctx, d.Path, now.Add(-period), now)
	if err != nil {
		return err
	}
	history := parseDays(settings[settingDays])
	summary := Summarize(snap, now.Add(-period), now, history, d.Watch)
	id, err := d.writeNote(ctx, settings[settingNote], summary.Markdown())
	if err != nil {
		return err
	}
	if len(summary.Alerts) > 0 {
		if err := d.Store.SetPinned(ctx, id, true); err != nil {
			return err
		}
	}
	slog.Info("fail2ban summary", "bans", len(snap.Bans), "alerts", len(summary.Alerts))
	return d.Store.SaveSettings(ctx, map[string]string{settingNote: strconv.FormatInt(id, 10),
		settingDay: now.Format(time.DateOnly), settingDays: formatDays(summary.Days[len(summary.Days)-1], history)})
}

// writeNote updates the note, or makes it again when it is gone.
func (d Daily) writeNote(ctx context.Context, idSetting, content string) (int64, error) {
	id, _ := strconv.ParseInt(idSetting, 10, 64)
	note, err := d.Store.Note(ctx, id)
	switch {
	case id == 0 || errors.Is(err, store.ErrNotFound):
		return d.Store.CreateNote(ctx, store.NoteInput{Title: NoteTitle, Content: content})
	case err != nil:
		return 0, err
	}
	in := store.NoteInput{TopicID: note.TopicID, Title: note.Title, Content: content, Tags: note.Tags}
	return id, d.Store.UpdateNote(ctx, id, in)
}

// parseDays reads the counts of earlier days; a broken entry is skipped.
func parseDays(text string) []DayCount {
	var days []DayCount
	for entry := range strings.FieldsSeq(text) {
		day, count, _ := strings.Cut(entry, ":")
		bans, err := strconv.Atoi(count)
		if _, dateErr := time.Parse(time.DateOnly, day); err == nil && dateErr == nil {
			days = append(days, DayCount{Day: day, Bans: bans})
		}
	}
	return days
}

// formatDays adds today to the counts and keeps the last keptDays of them.
func formatDays(today DayCount, history []DayCount) string {
	days := slices.DeleteFunc(slices.Clone(history), func(d DayCount) bool { return d.Day == today.Day })
	days = append(days, today)
	slices.SortFunc(days, func(a, b DayCount) int { return strings.Compare(a.Day, b.Day) })
	days = days[max(0, len(days)-keptDays):]
	entries := make([]string, len(days))
	for i, d := range days {
		entries[i] = fmt.Sprintf("%s:%d", d.Day, d.Bans)
	}
	return strings.Join(entries, " ")
}

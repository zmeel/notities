package vulns

import (
	"context"
	"log/slog"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// checkInterval is how often Run looks whether today's check was done, so a
// restart never skips a day and a failed check is tried again an hour later.
const checkInterval = time.Hour

// Notes is what the checker needs of the database; store.Store is one.
type Notes interface {
	Settings(ctx context.Context) (map[string]string, error)
	SaveSettings(ctx context.Context, values map[string]string) error
	Note(ctx context.Context, id int64) (store.Note, error)
	CreateNote(ctx context.Context, in store.NoteInput) (int64, error)
	UpdateNote(ctx context.Context, id int64, in store.NoteInput) error
	EditContents(ctx context.Context, ids []int64, edit func([]string) ([]string, error)) error
}

// Checker checks the packages of Notities and of the apps in Sources once a
// day, and writes the outcome in the note "Beveiligingsmeldingen".
type Checker struct {
	Store   Notes
	GitHub  GitHub
	OSV     OSV
	Sources []Source
	Self    AppPackages // the packages of this binary, from SelfPackages
	Now     func() time.Time
}

// Run checks once a day until ctx ends.
func (c Checker) Run(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		if err := c.CheckToday(ctx); err != nil && ctx.Err() == nil {
			slog.Error("vulnerability check", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// CheckToday checks unless that already happened today for the same apps, so
// an app that was just added does not wait until tomorrow.
func (c Checker) CheckToday(ctx context.Context) error {
	settings, err := c.Store.Settings(ctx)
	if err != nil {
		return err
	}
	if settings[settingDay] == c.Now().Format(time.DateOnly) && settings[settingSources] == c.checked() {
		return nil
	}
	return c.Check(ctx)
}

// checked says what a check covers. The number goes up when the note gets
// another layout, so an update shows it at once.
func (c Checker) checked() string { return "2 " + sourceList(c.Sources) }

// Check looks up all packages and updates the note. When OSV.dev cannot be
// reached the note stays as it is, and the next hour tries again.
func (c Checker) Check(ctx context.Context) error {
	report := c.collect(ctx)
	var all []Package
	for _, app := range report.Apps {
		all = append(all, app.Packages...)
	}
	findings, err := c.OSV.Find(ctx, all)
	if err != nil {
		return err
	}
	report.Findings = findings
	slog.Info("vulnerability check", "packages", len(all), "findings", len(findings), "problems", len(report.Problems))
	return c.save(ctx, report)
}

// collect reads the packages of every app. An app that cannot be read is
// reported in the note instead of stopping the check.
func (c Checker) collect(ctx context.Context) Report {
	report := Report{Apps: []AppPackages{c.Self}}
	for _, source := range c.Sources {
		app, err := c.readSource(ctx, source)
		if err != nil {
			report.Problems = append(report.Problems, source.App()+" ("+source.String()+"): "+err.Error())
			continue
		}
		report.Apps = append(report.Apps, app)
	}
	return report
}

func (c Checker) readSource(ctx context.Context, source Source) (AppPackages, error) {
	data, err := c.GitHub.Fetch(ctx, source)
	if err != nil {
		return AppPackages{}, err
	}
	return ReadPackages(source, data)
}

// Package backup keeps copies of the database next to it: one every day, and
// one before an update changes it.
package backup

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// checkInterval is how often Run looks whether today's copy exists. Checking
// hourly instead of sleeping a day means a restart never skips a day.
const checkInterval = time.Hour

// The names of the copies: one for every day, and one from before an update
// that changes the database. The names sort by age.
const (
	dailyCopies  = "notities-*.db"
	updateCopies = "voor-update-*.db"
)

// keepUpdates is how many copies from before an update stay.
const keepUpdates = 2

// Database is what a backup needs of the database; store.Store is one.
type Database interface {
	Backup(ctx context.Context, path string) error
	AttachmentHashes(ctx context.Context) (map[string]bool, error)
}

// FileStore keeps attachment files; files.Store is one.
type FileStore interface {
	RemoveUnused(keep map[string]bool, cutoff time.Time) (int, error)
}

// uploadGrace is how long a new file may wait for its attachment record
// before it counts as unused.
const uploadGrace = time.Hour

// Daily keeps one copy per day in Dir and removes all but the newest Keep.
// After each new copy it removes attachment files that neither the
// database nor any kept copy uses.
type Daily struct {
	Store Database
	Files FileStore // nil: no files to clean up
	Dir   string
	Keep  int
	Now   func() time.Time
}

// Run makes today's copy when it is missing, then checks again every hour
// until ctx ends.
func (d Daily) Run(ctx context.Context) {
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		if err := d.EnsureToday(ctx); err != nil && ctx.Err() == nil {
			slog.Error("daily backup", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// EnsureToday makes today's copy unless it exists, then removes old copies
// and unused files.
func (d Daily) EnsureToday(ctx context.Context) error {
	path := filepath.Join(d.Dir, "notities-"+d.Now().Format("2006-01-02")+".db")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := copyTo(ctx, d.Store, path); err != nil {
		return err
	}
	if err := prune(d.Dir, dailyCopies, d.Keep); err != nil {
		return err
	}
	return d.removeUnusedFiles(ctx)
}

// BeforeUpdate returns what keeps a copy in dir before an update changes the
// database. The number in the name is the version of the database.
func BeforeUpdate(dir string) store.BackupFunc {
	return func(ctx context.Context, st *store.Store, version int) error {
		path := filepath.Join(dir, fmt.Sprintf("voor-update-%04d.db", version))
		if err := copyTo(ctx, st, path); err != nil {
			return err
		}
		return prune(dir, updateCopies, keepUpdates)
	}
}

// copyTo writes the copy under a temporary name first, so a half-written
// file never looks like a backup.
func copyTo(ctx context.Context, db Database, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create backup folder: %w", err)
	}
	temporary := path + ".tmp"
	_ = os.Remove(temporary) // left over from an interrupted backup
	if err := db.Backup(ctx, temporary); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("finish backup: %w", err)
	}
	slog.Info("backup made", "path", path)
	return nil
}

// removeUnusedFiles deletes attachment files that are no longer used.
// Files that a kept copy still uses stay, so restoring a copy never
// leaves attachments without their file.
func (d Daily) removeUnusedFiles(ctx context.Context) error {
	if d.Files == nil {
		return nil
	}
	keep, err := d.usedHashes(ctx)
	if err != nil {
		return err
	}
	removed, err := d.Files.RemoveUnused(keep, d.Now().Add(-uploadGrace))
	if removed > 0 {
		slog.Info("unused attachment files removed", "count", removed)
	}
	return err
}

func (d Daily) usedHashes(ctx context.Context) (map[string]bool, error) {
	keep, err := d.Store.AttachmentHashes(ctx)
	if err != nil {
		return nil, err
	}
	daily, err := filepath.Glob(filepath.Join(d.Dir, dailyCopies))
	if err != nil {
		return nil, err
	}
	updates, err := filepath.Glob(filepath.Join(d.Dir, updateCopies))
	for _, path := range append(daily, updates...) {
		inCopy, err := store.AttachmentHashesIn(ctx, path)
		if err != nil {
			return nil, err
		}
		maps.Copy(keep, inCopy)
	}
	return keep, err
}

// prune removes the oldest copies of one kind.
func prune(dir, kind string, keep int) error {
	copies, err := filepath.Glob(filepath.Join(dir, kind))
	if err != nil {
		return err
	}
	sort.Strings(copies)
	for len(copies) > keep {
		if err := os.Remove(copies[0]); err != nil {
			return fmt.Errorf("remove old backup: %w", err)
		}
		copies = copies[1:]
	}
	return nil
}

// Latest returns when the newest daily copy in dir was made. It returns the zero
// time when there is no copy, or when dir cannot be read: the answer is
// only shown to the user, never acted on.
func Latest(dir string) time.Time {
	copies, err := filepath.Glob(filepath.Join(dir, dailyCopies))
	if err != nil || len(copies) == 0 {
		return time.Time{}
	}
	sort.Strings(copies)
	info, err := os.Stat(copies[len(copies)-1])
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}

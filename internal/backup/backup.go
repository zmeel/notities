// Package backup keeps a daily copy of the database next to it.
package backup

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// checkInterval is how often Run looks whether today's copy exists. Checking
// hourly instead of sleeping a day means a restart never skips a day.
const checkInterval = time.Hour

// Copier makes a copy of the database; store.Store is one.
type Copier interface {
	Backup(ctx context.Context, path string) error
}

// Daily keeps one copy per day in Dir and removes all but the newest Keep.
type Daily struct {
	Store Copier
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

// EnsureToday makes today's copy unless it exists, then removes old copies.
// The copy is written under a temporary name first, so a half-written file
// never looks like a backup.
func (d Daily) EnsureToday(ctx context.Context) error {
	path := filepath.Join(d.Dir, "notities-"+d.Now().Format("2006-01-02")+".db")
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		return fmt.Errorf("create backup folder: %w", err)
	}
	temporary := path + ".tmp"
	_ = os.Remove(temporary) // left over from an interrupted backup
	if err := d.Store.Backup(ctx, temporary); err != nil {
		return err
	}
	if err := os.Rename(temporary, path); err != nil {
		return fmt.Errorf("finish backup: %w", err)
	}
	slog.Info("backup made", "path", path)
	return d.prune()
}

// prune removes the oldest copies. Names contain the date, so sorting them
// sorts by age.
func (d Daily) prune() error {
	copies, err := filepath.Glob(filepath.Join(d.Dir, "notities-*.db"))
	if err != nil {
		return err
	}
	sort.Strings(copies)
	for len(copies) > d.Keep {
		if err := os.Remove(copies[0]); err != nil {
			return fmt.Errorf("remove old backup: %w", err)
		}
		copies = copies[1:]
	}
	return nil
}

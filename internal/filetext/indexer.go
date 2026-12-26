package filetext

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/zmeel/notities/internal/store"
)

const interval = time.Minute

// Files is where the attachments are; files.Store is one.
type Files interface {
	Open(hash string) (*os.File, error)
}

// Indexer keeps the text of the attachments in the database.
type Indexer struct {
	Store *store.Store
	Files Files
}

// Run reads new attachments every minute, until ctx ends.
func (x Indexer) Run(ctx context.Context) {
	for {
		if err := x.Update(ctx); err != nil && ctx.Err() == nil {
			slog.Error("read the text of attachments", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}

// Update reads the attachments that are new, one by one.
func (x Indexer) Update(ctx context.Context) error {
	if err := x.Store.DropOldFileTexts(ctx); err != nil {
		return err
	}
	unread, err := x.Store.UnreadFiles(ctx)
	if err != nil {
		return err
	}
	for _, file := range unread {
		if CanRead(file.Filename) {
			if err := x.add(ctx, file); err != nil {
				return err
			}
		}
	}
	return nil
}

// add stores the text of a file. One that cannot be read has no text: trying
// again would give the same.
func (x Indexer) add(ctx context.Context, file store.Attachment) error {
	pages, err := x.read(ctx, file)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil { // without its name: a log is no place for that
		slog.Warn("an attachment can only be found by its name", "attachment", file.ID, "error", err)
	}
	return x.Store.SaveFileText(ctx, file.SHA256, pages)
}

func (x Indexer) read(ctx context.Context, file store.Attachment) ([]store.FilePage, error) {
	f, err := x.Files.Open(file.SHA256)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	found, err := Read(ctx, f, file.Filename)
	pages := make([]store.FilePage, len(found))
	for i, page := range found {
		pages[i] = store.FilePage{Number: page.Number, Text: page.Text}
	}
	return pages, err
}

package photos

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/zmeel/notities/internal/store"
)

const (
	indexHour  = 3           // the hour of the night the list is brought up to date
	indexRest  = time.Minute // Wake does nothing so soon after the last update
	indexBatch = 100         // photos saved together, so the first ones show early
)

// Dates is what the index needs of the database; store.Store is one.
type Dates interface {
	AllPhotoDates(ctx context.Context) (map[string]store.PhotoDate, error)
	SavePhotoDates(ctx context.Context, list []store.PhotoDate) error
	DeletePhotoDates(ctx context.Context, paths []string) error
}

// Index keeps the list of when each photo in the library was taken. Only
// new and changed photos are opened, so after the first time it is quick.
type Index struct {
	library *Library
	dates   Dates
	wake    chan struct{}

	lock   sync.Mutex // guards the fields below
	status Status
	last   time.Time // when the last update ended
}

// Status tells how far an update of the list is.
type Status struct {
	Busy  bool
	Read  int // photos read so far
	Total int // photos to read; 0 while the folders are searched
}

// NewIndex makes an index; Run keeps it up to date.
func NewIndex(library *Library, dates Dates) *Index {
	return &Index{library: library, dates: dates, wake: make(chan struct{}, 1)}
}

// Status tells how far the running update is.
func (x *Index) Status() Status {
	x.lock.Lock()
	defer x.lock.Unlock()
	return x.status
}

// Wake asks Run for an update now, such as when someone looks for photos.
func (x *Index) Wake() {
	x.lock.Lock()
	defer x.lock.Unlock()
	if x.status.Busy || time.Since(x.last) < indexRest {
		return
	}
	select {
	case x.wake <- struct{}{}:
	default: // already asked
	}
}

// Run updates the list at once, every night, and after Wake, until ctx ends.
func (x *Index) Run(ctx context.Context) {
	for {
		if err := x.Update(ctx); err != nil && ctx.Err() == nil {
			slog.Error("update photo dates", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(untilHour(time.Now(), indexHour)):
		case <-x.wake:
		}
	}
}

// untilHour is how long it is until the next time the clock is at hour.
func untilHour(now time.Time, hour int) time.Duration {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next.Sub(now)
}

// Update compares the library with the list: it reads new and changed
// photos, the newest first, and drops those that are gone.
func (x *Index) Update(ctx context.Context) error {
	x.report(Status{Busy: true})
	defer x.finish()
	files, complete, err := x.library.Files(ctx)
	if err != nil {
		return err
	}
	known, err := x.dates.AllPhotoDates(ctx)
	if err != nil {
		return err
	}
	todo := changedFiles(files, known)
	if complete {
		if err := x.dates.DeletePhotoDates(ctx, goneFiles(files, known)); err != nil {
			return err
		}
	}
	return x.read(ctx, todo)
}

func (x *Index) report(status Status) {
	x.lock.Lock()
	defer x.lock.Unlock()
	x.status = status
}

func (x *Index) finish() {
	x.lock.Lock()
	defer x.lock.Unlock()
	x.status, x.last = Status{}, time.Now()
}

// changedFiles are the photos that are not on the list as they are now,
// the last changed first.
func changedFiles(files []File, known map[string]store.PhotoDate) []File {
	var changed []File
	for _, f := range files {
		was, ok := known[f.Path]
		if !ok || was.Size != f.Size || was.Modified.Unix() != f.Modified.Unix() {
			changed = append(changed, f)
		}
	}
	slices.SortFunc(changed, func(a, b File) int { return b.Modified.Compare(a.Modified) })
	return changed
}

// goneFiles are the photos on the list that the library no longer has.
func goneFiles(files []File, known map[string]store.PhotoDate) []string {
	gone := maps.Clone(known)
	for _, f := range files {
		delete(gone, f.Path)
	}
	return slices.Collect(maps.Keys(gone))
}

// read opens photos for their date and saves them in batches.
func (x *Index) read(ctx context.Context, files []File) error {
	read := 0
	for batch := range slices.Chunk(files, indexBatch) {
		x.report(Status{Busy: true, Read: read, Total: len(files)})
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := x.dates.SavePhotoDates(ctx, x.takenDates(batch)); err != nil {
			return err
		}
		read += len(batch)
	}
	if read > 0 {
		slog.Info("photo dates read", "photos", read)
	}
	return nil
}

// takenDates reads when photos were taken. One that cannot be opened is
// skipped, and tried again with the next update.
func (x *Index) takenDates(files []File) []store.PhotoDate {
	var list []store.PhotoDate
	for _, f := range files {
		taken, err := x.library.Taken(f.Path, f.Modified)
		if err != nil {
			slog.Warn("read date of photo", "error", err)
			continue
		}
		list = append(list, store.PhotoDate{Path: f.Path, Taken: taken, Size: f.Size, Modified: f.Modified})
	}
	return list
}

package web

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"time"

	"github.com/zmeel/notities/internal/photos"
	"github.com/zmeel/notities/internal/store"
)

// photoFilter is the date filter above a folder of the photo library. It
// looks in the folder and in every folder below it.
type photoFilter struct {
	Folder   string
	From, To string // days as "2026-12-20", or "" for no limit
	Days     []photoDay
	Total    int // photos in the period, also those not shown yet
	Status   photos.Status
	more     int // the count for "Meer foto's"; 0 when all are shown
}

// photoDay is a day with the photos taken on it.
type photoDay struct {
	Day    time.Time
	Photos []photos.Entry
}

// photoPeriod is a button that fills in the filter, such as "Vandaag".
type photoPeriod struct {
	Label   string
	URL     string
	Current bool
}

// newPhotoFilter reads the period from the address. A date that is none is
// left out, and a period that runs backwards is turned around.
func newPhotoFilter(folder string, query url.Values) photoFilter {
	f := photoFilter{Folder: folder, From: validDay(query.Get("from")), To: validDay(query.Get("to"))}
	if f.From != "" && f.To != "" && f.From > f.To {
		f.From, f.To = f.To, f.From
	}
	return f
}

func validDay(day string) string {
	if parseDay(day).IsZero() {
		return ""
	}
	return day
}

// parseDay is the start of a day, or the zero time for anything else.
func parseDay(day string) time.Time {
	at, err := time.ParseInLocation(time.DateOnly, day, time.Local)
	if err != nil {
		return time.Time{}
	}
	return at
}

// On reports whether a period is filled in.
func (f photoFilter) On() bool { return f.From != "" || f.To != "" }

// Periods are the buttons with a period up to today.
func (f photoFilter) Periods() []photoPeriod { return f.periodsAt(time.Now()) }

func (f photoFilter) periodsAt(now time.Time) []photoPeriod {
	today := now.Format(time.DateOnly)
	since := func(label, from string) photoPeriod {
		period := photoFilter{Folder: f.Folder, From: from, To: today}
		return photoPeriod{Label: label, URL: period.URL(), Current: f.From == from && f.To == today}
	}
	return []photoPeriod{
		since("Vandaag", today),
		since("Afgelopen 7 dagen", now.AddDate(0, 0, -6).Format(time.DateOnly)),
		since("Deze maand", now.Format("2006-01")+"-01"),
	}
}

// URL is the address of the folder with this period.
func (f photoFilter) URL() string {
	return photos.URL(f.Folder) + "?" + url.Values{"from": {f.From}, "to": {f.To}}.Encode()
}

// MoreURL shows more photos of the period, or is "" when all are shown.
func (f photoFilter) MoreURL() string {
	if f.more == 0 {
		return ""
	}
	return f.URL() + "&count=" + strconv.Itoa(f.more)
}

// loadPhotoFilter reads the period and finds the first photos in it.
func (s *Server) loadPhotoFilter(r *http.Request, folder string) (photoFilter, error) {
	f := newPhotoFilter(folder, r.URL.Query())
	if !f.On() {
		return f, nil
	}
	count := shownCount(r, photosPerPage)
	found, total, err := s.store.PhotosTaken(r.Context(), store.PhotoFilter{
		Folder: folder, From: parseDay(f.From), To: parseDay(f.To), Limit: count,
	})
	f.Days, f.Total, f.Status = photosByDay(found), total, s.photoDates.Status()
	if len(found) < total {
		f.more = count + photosPerPage
	}
	return f, err
}

// photosByDay groups photos that are sorted by when they were taken.
func photosByDay(found []store.PhotoDate) []photoDay {
	var days []photoDay
	for _, p := range found {
		day := parseDay(p.Taken.Format(time.DateOnly))
		if len(days) == 0 || !days[len(days)-1].Day.Equal(day) {
			days = append(days, photoDay{Day: day})
		}
		last := &days[len(days)-1]
		last.Photos = append(last.Photos, photos.Entry{Name: path.Base(p.Path), Path: p.Path})
	}
	return days
}

// photoFolderOf is the folder a photo is in. Phones store photos in folders
// like "2026/12"; a number alone says little, so its parent comes along.
func photoFolderOf(p string) photos.Entry {
	folder := path.Dir(p)
	if folder == "." {
		return photos.Entry{Name: "Photos"}
	}
	name := path.Base(folder)
	if _, err := strconv.Atoi(name); err == nil && name != folder {
		name = path.Base(path.Dir(folder)) + "/" + name
	}
	return photos.Entry{Name: name, Path: folder}
}

// WatchPhotos keeps the list of when photos were taken up to date until ctx
// ends. Without a photo library it does nothing.
func (s *Server) WatchPhotos(ctx context.Context) {
	if s.photoDates != nil {
		s.photoDates.Run(ctx)
	}
}

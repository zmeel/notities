// Package tiles fetches the pieces of the map from OpenStreetMap and keeps
// them for a while. That way the browser only talks to Notities, and
// OpenStreetMap is asked as little as possible. See the rules at
// https://operations.osmfoundation.org/policies/tiles/: no fetching ahead,
// and a name that says which app is asking.
package tiles

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

const (
	server    = "https://tile.openstreetmap.org"
	userAgent = "Notities (self-hosted notes app)"
	timeout   = 20 * time.Second
	atOnce    = 2 // connections
	maxTile   = 2 << 20
	maxZoom   = 19

	minFresh = 7 * 24 * time.Hour  // what OpenStreetMap asks for at least
	maxFresh = 90 * 24 * time.Hour // of what the server says
	keepOld  = 60 * 24 * time.Hour // unused tiles stay this long after that
	cleaning = 24 * time.Hour
)

// ErrNoTile means that the map has no such piece.
var ErrNoTile = errors.New("no such map tile")

var maxAge = regexp.MustCompile(`max-age=(\d{1,9})`)

// Store fetches and keeps tiles. The time of a file is when it gets old.
type Store struct {
	Dir    string
	Server string // OpenStreetMap; tests set their own
	Client *http.Client
}

// New returns a store that keeps the tiles in dir.
func New(dir string) *Store {
	client := &http.Client{Timeout: timeout, Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment, MaxConnsPerHost: atOnce, ForceAttemptHTTP2: true}}
	return &Store{Dir: dir, Server: server, Client: client}
}

// Tile returns a piece of the map, as a PNG. When a new one cannot be
// fetched, an old one will do.
func (s *Store) Tile(ctx context.Context, zoom, x, y int) ([]byte, error) {
	if zoom < 0 || zoom > maxZoom || x < 0 || y < 0 || x >= 1<<zoom || y >= 1<<zoom {
		return nil, ErrNoTile
	}
	name := fmt.Sprintf("%d/%d/%d.png", zoom, x, y)
	path := filepath.Join(s.Dir, filepath.FromSlash(name))
	kept, readErr := os.ReadFile(path)
	if info, err := os.Stat(path); err == nil && readErr == nil && time.Now().Before(info.ModTime()) {
		return kept, nil
	}
	tile, fresh, err := s.fetch(ctx, name)
	if err != nil {
		if readErr == nil {
			return kept, nil
		}
		return nil, err
	}
	return tile, save(path, tile, time.Now().Add(fresh))
}

func (s *Store) fetch(ctx context.Context, name string) ([]byte, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.Server+"/"+name, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("ask for a map tile: %w", err)
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := s.Client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch a map tile: %w", err)
	}
	defer resp.Body.Close()
	tile, err := io.ReadAll(io.LimitReader(resp.Body, maxTile))
	if err != nil {
		return nil, 0, fmt.Errorf("read a map tile: %w", err)
	}
	if resp.StatusCode != http.StatusOK || !bytes.HasPrefix(tile, []byte("\x89PNG")) {
		return nil, 0, fmt.Errorf("fetch a map tile: the server says %s", resp.Status)
	}
	return tile, freshFor(resp.Header.Get("Cache-Control")), nil
}

func freshFor(cacheControl string) time.Duration {
	seconds := 0
	if found := maxAge.FindStringSubmatch(cacheControl); found != nil {
		seconds, _ = strconv.Atoi(found[1])
	}
	return min(maxFresh, max(minFresh, time.Duration(seconds)*time.Second))
}

// save writes under a temporary name first: two requests for the same tile
// can come at the same time.
func save(path string, tile []byte, old time.Time) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create the folder of a map tile: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(path), "new-*")
	if err != nil {
		return fmt.Errorf("keep a map tile: %w", err)
	}
	defer os.Remove(temp.Name()) // fails harmlessly once the file is renamed
	_, err = temp.Write(tile)
	err = errors.Join(err, temp.Close())
	if err == nil {
		err = errors.Join(os.Chtimes(temp.Name(), old, old), os.Rename(temp.Name(), path))
	}
	if err != nil {
		return fmt.Errorf("keep a map tile: %w", err)
	}
	return nil
}

// Run removes tiles that nobody looked at for long, every day until ctx ends.
func (s *Store) Run(ctx context.Context) {
	for {
		if err := s.Clean(time.Now().Add(-keepOld)); err != nil {
			slog.Error("clean up map tiles", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(cleaning):
		}
	}
}

// Clean removes the tiles that were already old at a moment.
func (s *Store) Clean(before time.Time) error {
	return filepath.WalkDir(s.Dir, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || entry.IsDir() {
			return err
		}
		if info, err := entry.Info(); err == nil && info.ModTime().Before(before) {
			return os.Remove(path)
		}
		return nil
	})
}

package web

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/zmeel/notities/internal/gpx"
	"github.com/zmeel/notities/internal/store"
	"github.com/zmeel/notities/internal/tiles"
)

const (
	maxCachedRoutes = 30
	crowded         = 25 // places; from here on their names only show on hover
)

// routeCard is a GPX file below a note, with its map.
type routeCard struct {
	File store.Attachment
	*routeView
}

// routeView is what a page shows of a route.
type routeView struct {
	gpx.Drawing
	routeFrame
	Facts   []fact
	Profile *heightProfile // nil without heights
	Crowded bool
}

type fact struct{ Name, Value string }

// routeCache keeps the last routes by the hash of their file, as reading a
// large one takes a while. A file that is no route has nil.
type routeCache struct {
	lock  sync.Mutex
	views map[string]*routeView
}

func (c *routeCache) get(hash string) (*routeView, bool) {
	c.lock.Lock()
	defer c.lock.Unlock()
	view, known := c.views[hash]
	return view, known
}

func (c *routeCache) put(hash string, view *routeView) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.views == nil || len(c.views) >= maxCachedRoutes {
		c.views = make(map[string]*routeView)
	}
	c.views[hash] = view
}

// splitRoutes separates the routes from the other files. A GPX file that
// cannot be read stays an ordinary file.
func (s *Server) splitRoutes(all []store.Attachment) (routes []routeCard, rest []store.Attachment) {
	for _, a := range all {
		if view := s.routeOf(a); view != nil {
			routes = append(routes, routeCard{a, view})
		} else {
			rest = append(rest, a)
		}
	}
	return routes, rest
}

// routeOf returns nil when a file is no route.
func (s *Server) routeOf(a store.Attachment) *routeView {
	if !strings.EqualFold(path.Ext(a.Filename), ".gpx") {
		return nil
	}
	if view, known := s.routeViews.get(a.SHA256); known {
		return view
	}
	file, err := s.files.Open(a.SHA256)
	if err != nil {
		slog.Error("open a route", "attachment", a.ID, "error", err)
		return nil
	}
	defer file.Close()
	view, err := newRouteView(file, s.cfg.Tiles != nil)
	if err != nil {
		slog.Warn("a route cannot be read", "attachment", a.ID, "error", err)
	}
	s.routeViews.put(a.SHA256, view)
	return view
}

func newRouteView(file io.Reader, withMap bool) (*routeView, error) {
	route, err := gpx.Read(file)
	if err != nil {
		return nil, err
	}
	drawing, measures := route.Draw(), route.Measure()
	return &routeView{Drawing: drawing, routeFrame: newRouteFrame(drawing, withMap), Facts: routeFacts(measures),
		Profile: newHeightProfile(route, measures), Crowded: len(drawing.Spots) > crowded}, nil
}

func routeFacts(m gpx.Measures) []fact {
	var facts []fact
	if m.Distance > 0 {
		facts = append(facts, fact{"Afstand", distanceText(m.Distance)})
	}
	if m.HasHeight {
		facts = append(facts, fact{"Stijging", metres(m.Climb)}, fact{"Hoogste punt", metres(m.High)})
	}
	if m.Duration >= time.Minute {
		facts = append(facts, fact{"Duur", durationText(m.Duration)})
	}
	return facts
}

func metres(m float64) string { return fmt.Sprintf("%d m", int(math.Round(m))) }

// distanceText writes "850 m" or "12,4 km".
func distanceText(m float64) string {
	if m < 1000 {
		return metres(m)
	}
	return strings.Replace(fmt.Sprintf("%.1f km", m/1000), ".", ",", 1)
}

// durationText writes "48 min" or "2 u 48 min".
func durationText(d time.Duration) string {
	minutes := int(d.Round(time.Minute).Minutes())
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d u %d min", minutes/60, minutes%60)
}

// heightProfile is the line of the heights along a route.
type heightProfile struct {
	Width, Height int
	Line          string
	Low, High     string
	Distance      string
}

func newHeightProfile(route gpx.Route, m gpx.Measures) *heightProfile {
	const width, height, points = 600, 80, 301
	const flat = 20 // metres; a smaller difference does not fill the picture
	heights := route.Heights(points)
	if heights == nil {
		return nil
	}
	scale := (height - 8) / max(flat, m.High-m.Low)
	var line strings.Builder
	for i, h := range heights {
		line.WriteByte("ML"[min(i, 1)])
		x := float64(i) * width / (points - 1)
		line.WriteString(gpx.XY{X: x, Y: height - 4 - (h-m.Low)*scale}.String())
	}
	return &heightProfile{Width: width, Height: height, Line: line.String(),
		Low: metres(m.Low), High: metres(m.High), Distance: distanceText(m.Distance)}
}

// mapTile sends a piece of the map.
func (s *Server) mapTile(w http.ResponseWriter, r *http.Request) {
	tile, err := s.tileFromPath(r)
	if errors.Is(err, tiles.ErrNoTile) {
		http.NotFound(w, r)
		return
	}
	if err != nil && r.Context().Err() == nil {
		slog.Warn("map tile", "error", err)
	}
	if tile == nil {
		http.Error(w, "Dit stukje kaart is er nu niet.", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=604800")
	_, _ = w.Write(tile)
}

func (s *Server) tileFromPath(r *http.Request) ([]byte, error) {
	zoom, zoomErr := strconv.Atoi(r.PathValue("zoom"))
	x, xErr := strconv.Atoi(r.PathValue("x"))
	y, yErr := strconv.Atoi(r.PathValue("y"))
	if s.cfg.Tiles == nil || errors.Join(zoomErr, xErr, yErr) != nil {
		return nil, tiles.ErrNoTile
	}
	return s.cfg.Tiles.Tile(r.Context(), zoom, x, y)
}

package gpx

import (
	"math"
	"strconv"
	"strings"
)

// A drawing uses the pixels of the world map at this zoom level: detailed
// enough for a footpath (about 1.5 metres in the Netherlands).
const (
	Zoom     = 16
	TileSize = 256
	world    = TileSize << Zoom
	// detail is how far the line may be from the route, in pixels.
	detail = 0.7
)

// XY is a spot in a drawing.
type XY struct{ X, Y float64 }

// Spot is a place in a drawing.
type Spot struct {
	XY
	Name string
}

// Drawing is a route on the flat map. Its spots are relative to Origin, as
// browsers draw large numbers badly.
type Drawing struct {
	Origin     XY // a whole number of pixels on the world map
	Size       XY
	Path       string // for an SVG path
	Start, End XY
	HasLine    bool
	Spots      []Spot
}

// Draw makes the drawing of a route.
func (r Route) Draw() Drawing {
	d := Drawing{HasLine: len(r.Tracks) > 0}
	d.Origin, d.Size = r.bounds()
	var path strings.Builder
	for _, track := range r.Tracks {
		for _, part := range track {
			writeLine(&path, simplify(d.flatten(part)))
		}
	}
	d.Path = path.String()
	if d.HasLine {
		d.Start = d.flat(r.Tracks[0][0][0])
		d.End = d.flat(lastOf(lastOf(lastOf(r.Tracks))))
	}
	for _, place := range r.Places {
		d.Spots = append(d.Spots, Spot{d.flat(place.Point), place.Name})
	}
	return d
}

func (r Route) bounds() (origin, size XY) {
	low, high := XY{math.Inf(1), math.Inf(1)}, XY{math.Inf(-1), math.Inf(-1)}
	add := func(p Point) {
		at := onWorld(p)
		low = XY{min(low.X, at.X), min(low.Y, at.Y)}
		high = XY{max(high.X, at.X), max(high.Y, at.Y)}
	}
	for p := range r.steps() {
		add(p)
	}
	for _, place := range r.Places {
		add(place.Point)
	}
	origin = XY{math.Floor(low.X), math.Floor(low.Y)}
	return origin, XY{high.X - origin.X, high.Y - origin.Y}
}

// onWorld gives the place on the world map (Web Mercator).
func onWorld(p Point) XY {
	lat := p.Lat * math.Pi / 180
	return XY{(p.Lon + 180) / 360 * world, (1 - math.Asinh(math.Tan(lat))/math.Pi) / 2 * world}
}

func (d Drawing) flat(p Point) XY {
	at := onWorld(p)
	return XY{at.X - d.Origin.X, at.Y - d.Origin.Y}
}

func (d Drawing) flatten(part []Point) []XY {
	line := make([]XY, len(part))
	for i, p := range part {
		line[i] = d.flat(p)
	}
	return line
}

// simplify leaves out the points that make no visible difference. It works
// in pieces, so a strange file cannot take very long.
func simplify(line []XY) []XY {
	const piece = 500
	kept := line[:1:1]
	for from := 0; from < len(line)-1; from += piece {
		kept = simplifyPiece(kept, line[from:min(from+piece+1, len(line))])
	}
	return kept
}

// simplifyPiece adds what is needed after the first point of line (Douglas
// and Peucker's way).
func simplifyPiece(kept, line []XY) []XY {
	first, last := line[0], lastOf(line)
	far, at := detail, 0
	for i := 1; i < len(line)-1; i++ {
		if away := line[i].awayFrom(first, last); away > far {
			far, at = away, i
		}
	}
	if at == 0 {
		return append(kept, last)
	}
	return simplifyPiece(simplifyPiece(kept, line[:at+1]), line[at:])
}

// awayFrom is the distance to the line between a and b.
func (p XY) awayFrom(a, b XY) float64 {
	dx, dy := b.X-a.X, b.Y-a.Y
	along := 0.0
	if length := dx*dx + dy*dy; length > 0 {
		along = max(0, min(1, ((p.X-a.X)*dx+(p.Y-a.Y)*dy)/length))
	}
	return math.Hypot(p.X-a.X-along*dx, p.Y-a.Y-along*dy)
}

func writeLine(to *strings.Builder, line []XY) {
	for i, p := range line {
		to.WriteByte("ML"[min(i, 1)])
		to.WriteString(p.String())
	}
}

// String writes a spot the way SVG wants it.
func (p XY) String() string { return Number(p.X) + " " + Number(p.Y) }

// Number writes a number for SVG, with one decimal at most.
func Number(n float64) string {
	return strconv.FormatFloat(math.Round(n*10)/10, 'f', -1, 64)
}

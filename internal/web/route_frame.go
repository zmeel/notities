package web

import (
	"fmt"
	"math"

	"github.com/zmeel/notities/internal/gpx"
)

// The map as the server draws it, in pixels of the screen. With JavaScript
// the page draws it again for its own size.
const (
	frameWidth   = 720
	frameHeight  = 340
	frameMargin  = 30
	frameMaxZoom = 17
	placeText    = 13 // the size of the names of places
)

// routeFrame is the part of the map that shows a whole route.
type routeFrame struct {
	ViewBox  string
	FontSize string
	HasMap   bool
	Tiles    []routeTile
}

type routeTile struct{ URL, X, Y, Side string }

func newRouteFrame(d gpx.Drawing, withMap bool) routeFrame {
	zoom := frameZoom(d.Size)
	unit := math.Exp2(float64(gpx.Zoom - zoom)) // of the drawing, in a pixel of the screen
	corner := gpx.XY{X: d.Size.X/2 - frameWidth*unit/2, Y: d.Size.Y/2 - frameHeight*unit/2}
	size := gpx.XY{X: frameWidth * unit, Y: frameHeight * unit}
	frame := routeFrame{ViewBox: corner.String() + " " + size.String(), FontSize: gpx.Number(placeText * unit), HasMap: withMap}
	if withMap {
		frame.Tiles = frameTiles(d.Origin, corner, size, zoom)
	}
	return frame
}

// frameZoom is the closest zoom level at which everything fits.
func frameZoom(size gpx.XY) int {
	for zoom := frameMaxZoom; zoom > 0; zoom-- {
		unit := math.Exp2(float64(gpx.Zoom - zoom))
		if size.X <= (frameWidth-2*frameMargin)*unit && size.Y <= (frameHeight-2*frameMargin)*unit {
			return zoom
		}
	}
	return 0
}

// frameTiles are the pieces of the map behind a part of a drawing.
func frameTiles(origin, corner, size gpx.XY, zoom int) []routeTile {
	side, count := gpx.TileSize*math.Exp2(float64(gpx.Zoom-zoom)), math.Exp2(float64(zoom))
	first := func(at float64) float64 { return max(0, math.Floor(at/side)) }
	last := func(at float64) float64 { return min(count, math.Ceil(at/side)) }
	left, top := origin.X+corner.X, origin.Y+corner.Y
	var tiles []routeTile
	for y := first(top); y < last(top+size.Y); y++ {
		for x := first(left); x < last(left+size.X); x++ {
			tiles = append(tiles, routeTile{URL: fmt.Sprintf("/tiles/%d/%.0f/%.0f", zoom, x, y),
				X: gpx.Number(x*side - origin.X), Y: gpx.Number(y*side - origin.Y), Side: gpx.Number(side)})
		}
	}
	return tiles
}

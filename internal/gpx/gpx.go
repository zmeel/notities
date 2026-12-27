// Package gpx reads routes from GPX files, measures them and draws them.
package gpx

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// ErrEmpty means that a file has no route and no places.
var ErrEmpty = errors.New("no route in the file")

const (
	maxFile = 30 << 20 // bytes
	maxLat  = 85.05    // where the map ends
)

// Point is one spot on a route.
type Point struct {
	Lat, Lon float64
	Height   float64 // in metres; NaN when it is not known
	Time     time.Time
}

// Place is a spot with a name, such as a viewpoint.
type Place struct {
	Point
	Name string
}

// Track is a route in parts: a recording has a new part after a pause.
type Track [][]Point

// Route is what a file holds.
type Route struct {
	Tracks []Track
	Places []Place
}

type xmlPoint struct {
	Lat    string `xml:"lat,attr"`
	Lon    string `xml:"lon,attr"`
	Height string `xml:"ele"`
	Time   string `xml:"time"`
	Name   string `xml:"name"`
}

type xmlFile struct {
	Tracks []struct {
		Parts []struct {
			Points []xmlPoint `xml:"trkpt"`
		} `xml:"trkseg"`
	} `xml:"trk"`
	Planned []struct {
		Points []xmlPoint `xml:"rtept"`
	} `xml:"rte"`
	Places []xmlPoint `xml:"wpt"`
}

// Read reads a GPX file.
func Read(r io.Reader) (Route, error) {
	var file xmlFile
	decoder := xml.NewDecoder(io.LimitReader(r, maxFile))
	decoder.CharsetReader = latinReader
	decoder.Strict = false // some programs forget to write "&" as "&amp;"
	if err := decoder.Decode(&file); err != nil {
		return Route{}, fmt.Errorf("read gpx: %w", err)
	}
	route := Route{Tracks: file.tracks()}
	for _, place := range file.Places {
		if p, ok := place.point(); ok {
			route.Places = append(route.Places, Place{p, strings.TrimSpace(place.Name)})
		}
	}
	if len(route.Tracks)+len(route.Places) == 0 {
		return Route{}, ErrEmpty
	}
	return route, nil
}

// tracks returns the recorded tracks. Only without those the planned routes
// count: a file with both has the same way twice.
func (f xmlFile) tracks() []Track {
	var tracks []Track
	for _, t := range f.Tracks {
		var track Track
		for _, part := range t.Parts {
			track = track.with(part.Points)
		}
		tracks = appendTrack(tracks, track)
	}
	if len(tracks) > 0 {
		return tracks
	}
	for _, planned := range f.Planned {
		tracks = appendTrack(tracks, Track{}.with(planned.Points))
	}
	return tracks
}

func appendTrack(tracks []Track, track Track) []Track {
	if len(track) == 0 {
		return tracks
	}
	return append(tracks, track)
}

// with adds a part. One point is no line, so it needs two.
func (t Track) with(points []xmlPoint) Track {
	var part []Point
	for _, x := range points {
		if p, ok := x.point(); ok {
			part = append(part, p)
		}
	}
	if len(part) < 2 {
		return t
	}
	return append(t, part)
}

func (x xmlPoint) point() (Point, bool) {
	lat, latErr := strconv.ParseFloat(strings.TrimSpace(x.Lat), 64)
	lon, lonErr := strconv.ParseFloat(strings.TrimSpace(x.Lon), 64)
	// Written this way, NaN is refused too.
	if latErr != nil || lonErr != nil || !(math.Abs(lat) <= maxLat && math.Abs(lon) <= 180) {
		return Point{}, false
	}
	if lat == 0 && lon == 0 { // in the sea near Africa; programs write it for "not known"
		return Point{}, false
	}
	p := Point{Lat: lat, Lon: lon, Height: math.NaN()}
	if height, err := strconv.ParseFloat(strings.TrimSpace(x.Height), 64); err == nil && math.Abs(height) < 10000 {
		p.Height = height
	}
	p.Time, _ = time.Parse(time.RFC3339, strings.TrimSpace(x.Time)) // or no time
	return p, true
}

// latinReader reads the encoding of older Windows programs; encoding/xml
// only knows UTF-8.
func latinReader(charset string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "iso-8859-1", "windows-1252", "latin1", "us-ascii":
	default:
		return nil, fmt.Errorf("unknown encoding %q", charset)
	}
	data, err := io.ReadAll(r)
	letters := make([]rune, len(data))
	for i, b := range data {
		letters[i] = rune(b)
	}
	return strings.NewReader(string(letters)), err
}

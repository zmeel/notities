package gpx

import (
	"iter"
	"math"
	"slices"
	"time"
)

const (
	earthRadius = 6371008.8 // metres
	// minClimb is how much the height has to change before it counts, in
	// metres. A GPS goes up and down a little all the time.
	minClimb = 3
)

// Measures are the numbers of a route, in metres.
type Measures struct {
	Distance  float64
	Climb     float64
	Low, High float64
	HasHeight bool
	Duration  time.Duration // 0 when the file has no times
}

// Measure adds up all tracks of a route.
func (r Route) Measure() Measures {
	m := Measures{Low: math.Inf(1), High: math.Inf(-1)}
	for _, track := range r.Tracks {
		m.Climb += track.climb()
		first, last := track[0][0].Time, lastOf(lastOf(track)).Time
		if !first.IsZero() && last.After(first) {
			m.Duration += last.Sub(first)
		}
		for _, part := range track {
			m.addPart(part)
		}
	}
	m.HasHeight = m.High > m.Low // the same height everywhere means: not known
	return m
}

func (m *Measures) addPart(part []Point) {
	for i, p := range part {
		if i > 0 {
			m.Distance += distance(part[i-1], p)
		}
		if !math.IsNaN(p.Height) {
			m.Low, m.High = min(m.Low, p.Height), max(m.High, p.Height)
		}
	}
}

// climb adds up all the metres that go up.
func (t Track) climb() float64 {
	total, from := 0.0, math.NaN()
	for _, part := range t {
		for _, p := range part {
			switch {
			case math.IsNaN(p.Height):
			case math.IsNaN(from):
				from = p.Height
			case math.Abs(p.Height-from) >= minClimb:
				total += max(0, p.Height-from)
				from = p.Height
			}
		}
	}
	return total
}

// distance is the way over the globe between two points.
func distance(a, b Point) float64 {
	const radians = math.Pi / 180
	lat, lon := math.Sin((b.Lat-a.Lat)*radians/2), math.Sin((b.Lon-a.Lon)*radians/2)
	h := lat*lat + lon*lon*math.Cos(a.Lat*radians)*math.Cos(b.Lat*radians)
	return 2 * earthRadius * math.Asin(math.Sqrt(min(1, h)))
}

func lastOf[T any](list []T) T { return list[len(list)-1] }

// Heights returns n heights at equal distances along the route, from start
// to end. Without heights it returns nil.
func (r Route) Heights(n int) []float64 {
	if m := r.Measure(); m.HasHeight && m.Distance > 0 {
		return r.heights(n, m)
	}
	return nil
}

func (r Route) heights(n int, m Measures) []float64 {
	heights, step := make([]float64, 0, n), m.Distance/float64(n-1)
	done, last := 0.0, m.Low
	for p, moved := range r.steps() {
		done += moved
		if math.IsNaN(p.Height) {
			continue
		}
		for last = p.Height; len(heights) < n && float64(len(heights))*step <= done; {
			heights = append(heights, last)
		}
	}
	for len(heights) < n { // rounding, or no height at the end
		heights = append(heights, last)
	}
	return heights
}

// steps gives every point with the distance from the one before it.
func (r Route) steps() iter.Seq2[Point, float64] {
	return func(yield func(Point, float64) bool) {
		for _, part := range slices.Concat(r.Tracks...) {
			for i, p := range part {
				if !yield(p, distance(part[max(0, i-1)], p)) {
					return
				}
			}
		}
	}
}

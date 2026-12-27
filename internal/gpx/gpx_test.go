package gpx

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

const walk = `<?xml version="1.0"?><gpx xmlns="http://www.topografix.com/GPX/1/1">
<wpt lat="52.01" lon="5.005"><name> Koffie & taart </name></wpt>
<wpt lat="0" lon="0.0"><name>Hotel</name></wpt>
<rte><rtept lat="1" lon="1"/><rtept lat="2" lon="2"/></rte>
<trk><trkseg>
<trkpt lat="52" lon="5"><ele>10</ele><time>2026-05-01T10:00:00Z</time></trkpt>
<trkpt lat="52.01" lon="5"><ele>12</ele></trkpt>
<trkpt lat="x" lon="5"><ele>900</ele></trkpt>
<trkpt lat="0" lon="0"><ele>800</ele></trkpt>
</trkseg><trkseg>
<trkpt lat="52.01" lon="5.01"><ele>30</ele></trkpt>
<trkpt lat="52.02" lon="5.01"><ele>20.5</ele><time>2026-05-01T11:30:00Z</time></trkpt>
</trkseg></trk></gpx>`

func read(t *testing.T, text string) Route {
	t.Helper()
	route, err := Read(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	return route
}

func TestReadAndMeasure(t *testing.T) {
	route := read(t, walk)
	if len(route.Tracks) != 1 || len(route.Tracks[0]) != 2 || len(route.Places) != 1 || route.Places[0].Name != "Koffie & taart" {
		t.Fatalf("route = %+v, want one track in two parts and a place", route)
	}
	m := route.Measure()
	// A hundredth of a degree to the north is 1112 metres; the pause between
	// the parts does not count.
	if math.Abs(m.Distance-2224) > 1 || m.Climb != 20 || m.Low != 10 || m.High != 30 || m.Duration != 90*time.Minute {
		t.Errorf("measures = %+v", m)
	}
	if h := route.Heights(5); len(h) != 5 || h[0] != 10 || h[4] != 20.5 {
		t.Errorf("heights = %v", h)
	}
}

func TestSmallUpsAndDownsAreNoClimb(t *testing.T) {
	part := []Point{}
	for i, h := range []float64{10, 11, 10, 12, 10, 14, 13, 10, 13, 10, math.NaN(), 11} {
		part = append(part, Point{Lat: 52, Lon: 5 + float64(i)/1000, Height: h})
	}
	if m := (Route{Tracks: []Track{{part}}}).Measure(); m.Climb != 7 {
		t.Errorf("climb = %v, want 4 and 3", m.Climb)
	}
}

func TestOtherFiles(t *testing.T) {
	planned := read(t, `<gpx><rte><rtept lat="52" lon="5"/><rtept lat="52.1" lon="5"/></rte></gpx>`)
	if m := planned.Measure(); m.HasHeight || m.Duration != 0 || m.Distance < 11000 || planned.Heights(9) != nil {
		t.Errorf("a planned route: %+v", m)
	}
	latin := read(t, "<?xml version=\"1.0\" encoding=\"ISO-8859-1\"?><gpx><wpt lat=\"52\" lon=\"5\"><name>Caf\xe9</name></wpt></gpx>")
	if latin.Places[0].Name != "Café" || latin.Draw().HasLine {
		t.Errorf("only a place: %+v", latin)
	}
	for _, text := range []string{"", "no xml", "<gpx>", `<gpx><trk><trkseg><trkpt lat="NaN" lon="5"/><trkpt lat="95" lon="5"/></trkseg></trk></gpx>`} {
		if route, err := Read(strings.NewReader(text)); err == nil {
			t.Errorf("%q gave %+v", text, route)
		}
	}
	if _, err := Read(strings.NewReader("<gpx></gpx>")); !errors.Is(err, ErrEmpty) {
		t.Errorf("an empty file: %v", err)
	}
}

func TestDraw(t *testing.T) {
	d := read(t, walk).Draw()
	// Known from the way OpenStreetMap numbers its tiles.
	if x, y := int(d.Origin.X)/TileSize, int(d.Origin.Y+d.Size.Y)/TileSize; x != 33678 || y != 21647 {
		t.Errorf("starts in tile %d/%d", x, y)
	}
	if d.Start != (XY{d.Start.X, d.Size.Y}) || d.End.Y >= 1 || strings.Count(d.Path, "M") != 2 || len(d.Spots) != 1 {
		t.Errorf("drawing = %+v", d)
	}
}

func TestSimplifyStaysCloseToTheLine(t *testing.T) {
	var line []XY
	for i := range 3000 {
		line = append(line, XY{float64(i), 40 * math.Sin(float64(i)/60)})
	}
	short := simplify(line)
	if len(short) > 600 || short[0] != line[0] || lastOf(short) != lastOf(line) {
		t.Fatalf("%d points left", len(short))
	}
	for _, p := range line {
		best := math.Inf(1)
		for i := 1; i < len(short); i++ {
			best = min(best, p.awayFrom(short[i-1], short[i]))
		}
		if best > detail {
			t.Fatalf("%v is %.2f away", p, best)
		}
	}
}

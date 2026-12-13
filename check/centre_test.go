package check_test

import (
	"math"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// centreScene is four stations 1 km apart round a centre and one far
// out, each named 10 pt type 50×10 pt to the east of it: A and B's names
// 3 pt apart, a line running through C's name, D's name 40 pt from D.
func centreScene() *scene.Scene {
	s := scene.New("centre")
	s.Default = scene.Style{FontSize: 10}
	s.Canvas = geom.R(0, 0, 600, 400)
	st := func(id string, lon, lat, x, y float64, box geom.Rect) {
		s.Nodes = append(s.Nodes, &scene.Node{ID: id, Shape: scene.Circle, Positioned: true,
			Pos: geom.Pt(x, y), Size: geom.Pt(6, 6), Geo: &scene.GeoPos{Lat: lat, Lon: lon},
			XLabel: &scene.Label{Text: id, Placed: true, Box: box, Ascent: 7.7, Size: geom.Pt(box.W(), box.H())}})
	}
	// 0.009° of latitude is 1 km
	st("A", 0, 0, 100, 100, geom.R(105, 95, 50, 10))
	st("B", 0, 0.009, 100, 113, geom.R(105, 108, 50, 10))
	st("C", 0.009, 0, 200, 100, geom.R(205, 95, 50, 10))
	st("D", 0.009, 0.009, 200, 200, geom.R(245, 195, 50, 10))
	st("Far", 1, 1, 500, 350, geom.R(505, 345, 50, 10))
	s.Edges = append(s.Edges, &scene.Edge{ID: "through", Route: geom.Bezier{geom.Pt(230, 60), geom.Pt(230, 60), geom.Pt(230, 140), geom.Pt(230, 140)}})
	s.Core = &scene.Core{At: scene.GeoPos{Lat: 0.0045, Lon: 0.0045}, Radius: 1, Factor: 2}
	return s
}

func TestCentreOf(t *testing.T) {
	c := check.CentreOf(centreScene(), check.Options{})
	if c.From != "expand" || c.Nodes != 4 || c.Names != 4 {
		t.Fatalf("centre %s: want 4 nodes and names from the enlarged centre", c)
	}
	if math.Abs(c.GapPt-3) > 1e-9 || math.Abs(c.Gap-0.3) > 1e-9 || c.Overlaps != 0 {
		t.Errorf("gap %v pt %v em, overlaps %d: want 3 pt, 0.3 em, 0", c.GapPt, c.Gap, c.Overlaps)
	}
	if c.Far != 1 || math.Abs(c.FarMax-4.2) > 1e-9 {
		t.Errorf("far %d, max %v em: want 1, 4.2 (D's name 42 pt from its marker's edge)", c.Far, c.FarMax)
	}
	if c.Through != 1 {
		t.Errorf("through %d: want 1 (C)", c.Through)
	}
	if math.Abs(c.SpacingPt-13) > 1e-9 {
		t.Errorf("spacing %v pt: want 13 (A to B)", c.SpacingPt)
	}

	// Without a core: the densest core on the stations' positions.
	s := centreScene()
	s.Core = nil
	if c := check.CentreOf(s, check.Options{}); c.From != "densest" || c.Nodes != 4 {
		t.Errorf("densest: %s", c)
	}
	// The reach widens the circle: at 100 every station is in.
	s = centreScene()
	s.Knobs = map[string]float64{scene.KnobCentreReach: 200}
	if c := check.CentreOf(s, check.Options{}); c.Nodes != 5 {
		t.Errorf("reach 200: %d nodes, want 5", c.Nodes)
	}
}

func TestCentreAssertions(t *testing.T) {
	for _, tc := range []struct {
		a  string
		ok bool
	}{
		{"centre-gap:0.3em", true},
		{"centre-gap:0.31em", false},
		{"centre-gap:3", true},
		{"centre-gap:3.5pt", false},
		{"centre-spacing:1.3em", true},
		{"centre-spacing:14", false},
		{"centre-far:1", true},
		{"centre-far:0", false},
		{"centre-through:1", true},
		{"centre-through:0", false},
		{"centre-overlaps:0", true},
	} {
		out := check.Assert(centreScene(), check.Options{}, tc.a)
		if out[0].OK != tc.ok {
			t.Errorf("%s: ok %v, want %v (%v)", tc.a, out[0].OK, tc.ok, out[0].Problems)
		}
	}
	for _, a := range []string{"centre-gap", "centre-gap:wide", "centre-far:-1", "centre-through:x"} {
		out := check.Assert(centreScene(), check.Options{}, a)
		if out[0].OK || out[0].Problems[0].Code != check.CodeAssertInvalid {
			t.Errorf("%s: want assert_invalid, got %v", a, out[0].Problems)
		}
	}
}

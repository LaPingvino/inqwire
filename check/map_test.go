package check_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// mapScene is a small laid-out map: line r from a to c along y=100,
// a station x off the line, a hub of b2 and b3, and a bay of water
// (x 0..300, y 150..300) with a named part.
func mapScene() *scene.Scene {
	s := scene.New("m")
	s.Canvas = geom.R(0, 0, 400, 320)
	s.CanvasFixed = true
	st := func(id string, x, y float64) *scene.Node {
		n := &scene.Node{ID: id, Shape: scene.Circle, Pos: geom.Pt(x, y), Size: geom.Pt(7, 7), Positioned: true,
			XLabel: &scene.Label{Text: strings.ToUpper(id)}}
		s.Nodes = append(s.Nodes, n)
		return n
	}
	st("a", 50, 100)
	st("b", 150, 100)
	st("c", 250, 100)
	st("x", 350, 40)
	st("b2", 150, 60).XLabel = nil
	st("b3", 160, 60).XLabel = nil
	s.Lines = append(s.Lines, &scene.Line{ID: "r", Label: "Red", Mode: "rail", Stops: []string{"a", "b", "c"}})
	s.Edges = append(s.Edges,
		&scene.Edge{ID: "r.1", From: "a", To: "b", Line: "r"},
		&scene.Edge{ID: "r.2", From: "b", To: "c", Line: "r"})
	s.Groups = append(s.Groups, &scene.Group{ID: "h", Kind: "hub", Members: []string{"b2", "b3"},
		Label: &scene.Label{Text: "Hub"}, Bounds: geom.R(143, 53, 24, 14)})
	bay := &scene.Area{ID: "bay", Name: "Bay", Kind: "water",
		Rings: []geom.Polygon{{geom.Pt(0, 150), geom.Pt(300, 150), geom.Pt(300, 300), geom.Pt(0, 300)}}, Label: &scene.Label{Text: "Bay"}}
	cove := &scene.Area{ID: "cove", Name: "Cove", Kind: "water", Part: "bay", Anchor: &geom.Point{X: 100, Y: 200},
		Label: &scene.Label{Text: "Cove"}}
	cape := &scene.Area{ID: "cape", Name: "Cape", Kind: "land", Part: "bay", Anchor: &geom.Point{X: 350, Y: 200},
		Label: &scene.Label{Text: "Cape"}}
	s.Areas = append(s.Areas, bay, cove, cape)
	s.Legend = scene.Legend{Show: true, Corner: scene.NE}
	return s
}

func place(l *scene.Label, x, y float64) {
	l.Box, l.Placed, l.Size = geom.R(x, y, 30, 10), true, geom.Pt(30, 10)
}

func run(s *scene.Scene, asserts string) []check.Problem {
	s.Assertions = scene.ParseAssertions(asserts)
	var out []check.Problem
	for _, p := range check.Run(s, check.Options{}) {
		if strings.HasPrefix(p.Code, "assert_") {
			out = append(out, p)
		}
	}
	return out
}

func placeAll(s *scene.Scene) {
	for _, n := range s.Nodes {
		if n.XLabel != nil {
			place(n.XLabel, n.Pos.X+6, n.Pos.Y-5)
		}
	}
	place(s.Groups[0].Label, 170, 40)
	place(s.Area("bay").Label, 200, 260)
	place(s.Area("cove").Label, 90, 205)
	place(s.Area("cape").Label, 340, 205)
	s.Legend.Box = geom.R(330, 250, 60, 40)
}

func TestMapAssertionsHold(t *testing.T) {
	s := mapScene()
	placeAll(s)
	asserts := "terminus:r:A; terminus:r:C; only:B:rail; only:b:r; water:Bay; water:Cove; area:Cape; legend; legend:r; connects:h; on:r:B; not-via:r:Hub"
	if ps := run(s, asserts); len(ps) > 0 {
		t.Errorf("expected all to hold: %v", ps)
	}
}

func TestMapAssertionsFail(t *testing.T) {
	for _, c := range []struct {
		name, assert string
		breakIt      func(s *scene.Scene)
		want         string
	}{
		{"not an end", "terminus:r:B", nil, "not an end"},
		{"name floats", "terminus:r:C", func(s *scene.Scene) { place(s.Node("c").XLabel, 250, 10) }, "floats"},
		{"route stops short", "terminus:r:C", func(s *scene.Scene) {
			s.Edges[1].Route = geom.Bezier{geom.Pt(150, 100), geom.Pt(170, 100), geom.Pt(190, 100), geom.Pt(210, 100)}
		}, "does not end"},
		{"other mode", "only:B:tram", nil, "served by r (rail)"},
		{"declared mode", "only:B:rail", func(s *scene.Scene) { s.Node("b").Modes = []string{"bus"} }, "declares mode bus"},
		{"water name on land", "water:Bay", func(s *scene.Scene) { place(s.Area("bay").Label, 320, 100) }, "mostly off it"},
		{"land name at sea", "area:Cape", func(s *scene.Scene) { place(s.Area("cape").Label, 200, 200) }, "on the water"},
		{"feature swallowed", "water:Cove", func(s *scene.Scene) { s.Area("cove").Anchor = &geom.Point{X: 100, Y: 120} }, "no longer on the water"},
		{"not water", "water:Cape", nil, "not water"},
		{"legend over a station", "legend", func(s *scene.Scene) { s.Legend.Box = geom.R(320, 20, 60, 40) }, "covers node x"},
		{"legend off canvas", "legend", func(s *scene.Scene) { s.Legend.Box = geom.R(380, 250, 60, 40) }, "past the canvas"},
		{"line without legend text", "legend", func(s *scene.Scene) { s.Lines[0].Label = "" }, "no legend text"},
		{"capsule over a stray", "connects:h", func(s *scene.Scene) { s.Groups[0].Bounds = geom.R(143, 53, 24, 50) }, "also covers node b"},
		{"member outside", "connects:h", func(s *scene.Scene) { s.Node("b3").Pos = geom.Pt(200, 60) }, "outside the hub"},
		{"via the hub", "not-via:r:Hub", func(s *scene.Scene) { s.Lines[0].Stops = []string{"a", "b2", "c"} }, "stops at"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := mapScene()
			placeAll(s)
			if c.breakIt != nil {
				c.breakIt(s)
			}
			ps := run(s, c.assert)
			for _, p := range ps {
				if strings.Contains(p.Message, c.want) {
					return
				}
			}
			t.Errorf("want a failure saying %q, got %v", c.want, ps)
		})
	}
}

func TestLabelGap(t *testing.T) {
	s := mapScene()
	for _, n := range s.Nodes {
		n.XLabel = nil
	}
	s.Groups, s.Areas = nil, nil
	s.Nodes[0].XLabel = &scene.Label{Text: "Boa Esperança"}
	s.Nodes[1].XLabel = &scene.Label{Text: "Fomega"}
	place(s.Nodes[0].XLabel, 100, 20)
	place(s.Nodes[1].XLabel, 131, 20) // 1 pt to the right
	var gaps []check.Problem
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeLabelGap {
			gaps = append(gaps, p)
		}
	}
	if len(gaps) != 1 {
		t.Fatalf("want one label_gap, got %v", gaps)
	}
	place(s.Nodes[1].XLabel, 140, 20) // 10 pt apart: fine
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeLabelGap {
			t.Errorf("10 pt apart: %s", p)
		}
	}
}

func TestWaterOverStation(t *testing.T) {
	s := mapScene()
	bay := s.Area("bay")
	// The bay's real shore: y 150..300 is water; geographically lat 0..1
	// (north up) is water, so a station at lat 2 stands on land.
	bay.GeoRings = [][]scene.GeoPos{{{Lat: 0, Lon: 0}, {Lat: 0, Lon: 3}, {Lat: 1, Lon: 3}, {Lat: 1, Lon: 0}}}
	n := s.Node("a")
	n.Geo = &scene.GeoPos{Lat: 2, Lon: 1}
	n.Pos = geom.Pt(50, 200) // drawn in the bay
	found := false
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeWaterOverStation && p.Subject == "A" {
			found = true
		}
	}
	if !found {
		t.Error("a station on land drawn in the water was not reported")
	}
	n.Geo = &scene.GeoPos{Lat: 0.5, Lon: 1} // a pier: in the water by its position
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeWaterOverStation {
			t.Errorf("a pier: %s", p)
		}
	}
}

// A network name where only takes modes: the message says which mode.
func TestOnlySuggestsMode(t *testing.T) {
	s := mapScene()
	s.Lines = append(s.Lines, &scene.Line{ID: "mts1", Label: "MTS 1", Mode: "tram", Stops: []string{"a", "c"}})
	s.Nodes[0].Modes = []string{"ferry"}
	ps := run(s, "only:a:mts,ferry")
	if len(ps) != 1 || ps[0].Code != check.CodeAssertInvalid || !strings.Contains(ps[0].Message, "did you mean only:a:tram,ferry?") {
		t.Errorf("got %v", ps)
	}
	if ps := run(s, "only:a:tram,ferry,rail"); len(ps) != 0 {
		t.Errorf("known names: %v", ps)
	}
}

// A legend over a station or a label is an error, over a line a
// warning, whether or not the map asserts anything about it.
func TestLegendOverlap(t *testing.T) {
	s := mapScene()
	place(s.Node("a").XLabel, 60, 80)
	s.Legend.Box = geom.R(30, 70, 60, 50) // over station a, its label and the line
	got := map[string]bool{}
	for _, p := range check.Run(s, check.Options{}) {
		if strings.HasPrefix(p.Code, "legend_") {
			got[p.Code+" "+p.Subject] = true
		}
	}
	for _, want := range []string{"legend_overlap a", "legend_overlap A", "legend_over_line r.1"} {
		if !got[want] {
			t.Errorf("no %s; got %v", want, got)
		}
	}
	s.Legend.Box = geom.R(300, 250, 60, 40) // on the water, clear of everything
	for _, p := range check.Run(s, check.Options{}) {
		if strings.HasPrefix(p.Code, "legend_") {
			t.Errorf("free legend: %s", p)
		}
	}
}

// A name nearer another station than its own is reported.
func TestLabelAmbiguous(t *testing.T) {
	s := mapScene()
	place(s.Node("a").XLabel, 110, 85) // between a (50) and b (150), nearer b
	found := false
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeLabelAmbiguous && p.Subject == "A" {
			found = true
		}
	}
	if !found {
		t.Error("A beside b not reported")
	}
	place(s.Node("a").XLabel, 56, 85)
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeLabelAmbiguous && p.Subject == "A" {
			t.Errorf("A beside a: %s", p)
		}
	}
}

// A feature's name off its feature says what took its place: in the
// failed assertion, and, with no assertion asking, as area_label_off.
func TestAreaLabelOffSaysWhy(t *testing.T) {
	s := mapScene()
	placeAll(s)
	place(s.Area("cape").Label, 200, 200) // at sea
	opt := check.Options{Displaced: []label.Displaced{{Name: "Cape", Owner: "area cape", By: []string{"label Seixal", "edge ferry.1"}}}}
	s.Assertions = scene.ParseAssertions("area:Cape")
	found := false
	for _, p := range check.Run(s, opt) {
		if p.Code == check.CodeAssertFailed {
			found = true
			if !strings.Contains(p.Message, "on the water") || !strings.Contains(p.Message, "taken by label Seixal, edge ferry.1") {
				t.Errorf("the failure does not say why: %s", p)
			}
		}
		if p.Code == check.CodeAreaLabelOff {
			t.Errorf("asked about, yet reported again: %s", p)
		}
	}
	if !found {
		t.Error("area:Cape holds with the name at sea")
	}
	s.Assertions = nil
	found = false
	for _, p := range check.Run(s, opt) {
		if p.Code == check.CodeAreaLabelOff && p.Subject == "Cape" {
			found = true
			if p.Severity != check.Info || !strings.Contains(p.Message, "taken by label Seixal") {
				t.Errorf("want a note naming what took its place: %s", p)
			}
		}
	}
	if !found {
		t.Error("a feature's name at sea is not reported without an assertion")
	}
}

// With nothing in its way, a name off its feature says it had no room
// there; a terminus name floating says what took its place.
func TestOffAndFloatingSayWhy(t *testing.T) {
	s := mapScene()
	placeAll(s)
	place(s.Area("cape").Label, 200, 200)
	found := false
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeAreaLabelOff && strings.Contains(p.Message, "nowhere on it within reach") {
			found = true
		}
	}
	if !found {
		t.Error("a name off its feature with nothing in its way does not say it had no room")
	}
	place(s.Node("c").XLabel, 250, 10)
	s.Assertions = scene.ParseAssertions("terminus:r:C")
	opt := check.Options{Displaced: []label.Displaced{{Name: "C", Owner: "node c", By: []string{"label B"}}}}
	for _, p := range check.Run(s, opt) {
		if p.Code == check.CodeAssertFailed && strings.Contains(p.Message, "floats") {
			if !strings.Contains(p.Message, "taken by label B") {
				t.Errorf("does not say what took its place: %s", p)
			}
			return
		}
	}
	t.Error("terminus:r:C holds with its name floating")
}

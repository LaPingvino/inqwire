package check_test

import (
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// A trunk a–b–j and two branches from j, laid out with j behind b.
func junctionScene(jx, jy float64) *scene.Scene {
	s := scene.New("j")
	s.Canvas = geom.R(0, 0, 300, 300)
	for _, n := range []struct {
		id   string
		x, y float64
	}{{"a", 100, 20}, {"b", 100, 80}, {"j", jx, jy}, {"e", 180, 200}, {"w", 20, 200}} {
		s.Nodes = append(s.Nodes, &scene.Node{ID: n.id, Pos: geom.Pt(n.x, n.y), Size: geom.Pt(7, 7), Positioned: true})
	}
	add := func(id string, stops ...string) {
		s.Lines = append(s.Lines, &scene.Line{ID: id, Mode: "tram", Stops: stops})
	}
	add("one", "a", "b", "j", "e")
	add("two", "a", "b", "j", "w")
	return s
}

func shapeCodes(s *scene.Scene) map[string]int {
	out := map[string]int{}
	for _, p := range check.Run(s, check.Options{}) {
		out[p.Code]++
	}
	return out
}

func TestJunctionAndLoops(t *testing.T) {
	if c := shapeCodes(junctionScene(100, 140)); c[check.CodeJunctionOffTrunk] != 0 || c[check.CodeLineLoopsBack] != 0 {
		t.Errorf("a clean Y: %v", c)
	}
	// j above b: the trunk turns back to it, and line one (b → j → e)
	// turns back at j.
	c := shapeCodes(junctionScene(90, 40))
	if c[check.CodeJunctionOffTrunk] != 1 {
		t.Errorf("junction behind the trunk not caught: %v", c)
	}
	if c[check.CodeLineLoopsBack] == 0 {
		t.Errorf("loop not caught: %v", c)
	}
}

func TestDetour(t *testing.T) {
	s := junctionScene(100, 140)
	s.Edges = append(s.Edges, &scene.Edge{ID: "one.3", From: "j", To: "e", Line: "one",
		Route: geom.Bezier{geom.Pt(100, 140), geom.Pt(0, 140), geom.Pt(0, 300), geom.Pt(180, 200)}})
	if c := shapeCodes(s); c[check.CodeLineDetour] != 1 {
		t.Errorf("a long way round not caught: %v", c)
	}
	s.Edges[0].Route = nil // straight
	if c := shapeCodes(s); c[check.CodeLineDetour] != 0 {
		t.Errorf("a straight link: %v", c)
	}
}

// The render the MTS trial complained of, positions as drawn there: the
// trunk runs down from Ramalha to Cova da Piedade, then back up to the
// Pragal capsule, from which lines 1 and 3 part.
func TestTrialJunctionCaught(t *testing.T) {
	s := scene.New("trial")
	s.Canvas = geom.R(0, 0, 520, 640)
	for _, n := range []struct {
		id   string
		x, y float64
	}{{"ramalha", 323.5, 344.8}, {"cova", 323.5, 384.4}, {"pragal", 280.4, 325},
		{"parque", 343.74, 385.46}, {"monte", 186.4, 404.2}} {
		s.Nodes = append(s.Nodes, &scene.Node{ID: n.id, Pos: geom.Pt(n.x, n.y), Size: geom.Pt(7, 7), Positioned: true})
	}
	s.Lines = append(s.Lines,
		&scene.Line{ID: "mts1", Mode: "tram", Stops: []string{"ramalha", "cova", "pragal", "parque"}},
		&scene.Line{ID: "mts3", Mode: "tram", Stops: []string{"ramalha", "cova", "pragal", "monte"}})
	c := shapeCodes(s)
	if c[check.CodeLineLoopsBack] == 0 || c[check.CodeJunctionOffTrunk] != 1 {
		t.Errorf("the trial's Pragal should be caught twice over: %v", c)
	}
}

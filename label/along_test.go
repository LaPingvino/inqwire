package label_test

import (
	"math"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// A river running at 45°, narrower than its name is high: no straight
// place lies on it, so its name is turned to follow it, centred across
// it.
func river(along float64) (*scene.Scene, *scene.Area) {
	s := scene.New("river")
	s.Canvas = geom.R(0, 0, 300, 300)
	s.CanvasFixed = true
	s.Knobs = map[string]float64{scene.KnobAlong: along}
	at := geom.Pt(150, 150)
	r := &scene.Area{ID: "r", Name: "Riverlong", Kind: "water", Label: &scene.Label{Text: "Riverlong"}, Anchor: &at,
		Rings: []geom.Polygon{{geom.Pt(20, 26), geom.Pt(26, 20), geom.Pt(280, 274), geom.Pt(274, 280)}}}
	s.Areas = append(s.Areas, r)
	// a station beside the anchor, so the straight places there are taken
	s.Nodes = append(s.Nodes, &scene.Node{ID: "n", Shape: scene.Circle, Pos: geom.Pt(170, 135), Size: geom.Pt(6, 6),
		Positioned: true, XLabel: &scene.Label{Text: "Stop"}})
	return s, r
}

func TestNameAlongRiver(t *testing.T) {
	s, r := river(1)
	label.Solve(s, nil, label.Options{})
	l := r.Label
	if l.Angle != 45 {
		t.Fatalf("angle %v, want 45 (along the river)", l.Angle)
	}
	off, _ := label.OffArea(s, r)
	if off > 0.5 {
		t.Errorf("the turned name is %.0f%% off its river", off*100)
	}
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeLabelOverlap || p.Code == check.CodeLabelOverNode {
			t.Errorf("%s %s: %s", p.Code, p.Subject, p.Message)
		}
	}
	// the turned box is the bounding box of the turned text
	if math.Abs(l.Box.W()-l.Box.H()) > 0.01 || l.Box.W() < l.Size.X*0.7 {
		t.Errorf("box %v for text %v at 45°", l.Box, l.Size)
	}
	// along = 0: every name horizontal, and labels:horizontal holds
	s, r = river(0)
	s.Assertions = []scene.Assertion{scene.ParseAssertion("labels:horizontal")}
	label.Solve(s, nil, label.Options{})
	if r.Label.Angle != 0 {
		t.Errorf("label.along 0 turned the name %v°", r.Label.Angle)
	}
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeAssertFailed {
			t.Errorf("%s", p.Message)
		}
	}
}

func TestHorizontalAssertionSeesTurnedNames(t *testing.T) {
	s, _ := river(1)
	s.Assertions = []scene.Assertion{scene.ParseAssertion("labels:horizontal")}
	label.Solve(s, nil, label.Options{})
	failed := false
	for _, p := range check.Run(s, check.Options{}) {
		failed = failed || p.Code == check.CodeAssertFailed
	}
	if !failed {
		t.Error("labels:horizontal should fail on a turned name")
	}
}

// label.along = 2 sets an edge's name along its edge.
func TestEdgeNameAlong(t *testing.T) {
	s := scene.New("e")
	s.Knobs = map[string]float64{scene.KnobAlong: 2}
	s.Nodes = append(s.Nodes,
		&scene.Node{ID: "a", Shape: scene.Box, Pos: geom.Pt(20, 20), Size: geom.Pt(30, 16), Positioned: true},
		&scene.Node{ID: "b", Shape: scene.Box, Pos: geom.Pt(220, 136), Size: geom.Pt(30, 16), Positioned: true})
	e := &scene.Edge{ID: "a->b", From: "a", To: "b", Label: &scene.Label{Text: "a long edge name"}}
	s.Edges = append(s.Edges, e)
	s.Canvas = geom.R(0, 0, 240, 160)
	label.Solve(s, nil, label.Options{})
	if e.Label.Angle != 30 {
		t.Errorf("edge name at %v°, want 30 (the edge's direction)", e.Label.Angle)
	}
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeEdgeThroughLabel {
			t.Errorf("%s: %s", p.Subject, p.Message)
		}
	}
}

func TestTurnedOverlap(t *testing.T) {
	a := &scene.Label{Box: geom.Centered(geom.Pt(50, 50), 40, 10), Size: geom.Pt(40, 10)}
	b := *a
	b.Angle = 90
	b.Box = geom.Centered(geom.Pt(50, 50), 10, 40)
	if ov := label.Overlap(a, &b); math.Abs(ov-100) > 0.01 {
		t.Errorf("a cross of 40×10 boxes overlaps %v, want 100", ov)
	}
	c := b
	c.Box = c.Box.Translate(geom.Pt(30, 0))
	if ov := label.Overlap(a, &c); ov != 0 {
		t.Errorf("apart, overlap %v", ov)
	}
}

package check_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

func codes(ps []check.Problem) map[string][]check.Problem {
	out := map[string][]check.Problem{}
	for _, p := range ps {
		out[p.Code] = append(out[p.Code], p)
	}
	return out
}

func has(ps []check.Problem, code, subject string) bool {
	for _, p := range ps {
		if p.Code == code && (subject == "" || p.Subject == subject) {
			return true
		}
	}
	return false
}

func TestCodesRegistered(t *testing.T) {
	known := map[string]bool{}
	for _, c := range check.Codes {
		known[c.Code] = true
	}
	s := fixture.Crowded()
	res := label.Solve(s, nil, label.Options{})
	s.Assertions = scene.ParseAssertions("bogus:x; exists:Nowhere; exists")
	for _, p := range check.Run(s, check.Options{Unplaced: res.Unplaced}) {
		if !known[p.Code] {
			t.Errorf("code %q is not in check.Codes", p.Code)
		}
	}
}

func TestCrowded(t *testing.T) {
	s := fixture.Crowded()
	res := label.Solve(s, nil, label.Options{})
	ps := check.Run(s, check.Options{Unplaced: res.Unplaced})
	if !has(ps, check.CodeLabelUnplaced, "Cacilhas") {
		t.Errorf("no label_unplaced for Cacilhas in %v", ps)
	}
	if !check.Failed(ps) {
		t.Error("crowded map should fail")
	}
	// Every overlap involves a label the solver reported.
	unplaced := map[string]bool{}
	for _, u := range res.Unplaced {
		unplaced[u.Name] = true
	}
	for _, p := range codes(ps)[check.CodeLabelOverlap] {
		other := p.Message[strings.Index(p.Message, "\"")+1:]
		other = other[:strings.Index(other, "\"")]
		if !unplaced[p.Subject] && !unplaced[other] {
			t.Errorf("overlap not explained by an unplaced label: %v", p)
		}
	}
	// Problems come out in a stable order.
	again := check.Run(s, check.Options{Unplaced: res.Unplaced})
	for i := range ps {
		if ps[i] != again[i] {
			t.Fatal("problem order differs between runs")
		}
	}
}

func box(id string, x, y float64) *scene.Node {
	return &scene.Node{ID: id, Shape: scene.Box, Label: &scene.Label{Text: id}, Pos: geom.Pt(x, y), Size: geom.Pt(40, 20), Positioned: true}
}

func TestGeometric(t *testing.T) {
	s := scene.New("geo")
	s.Canvas = geom.R(0, 0, 200, 100)
	s.CanvasFixed = true
	s.Nodes = []*scene.Node{box("a", 20, 50), box("b", 180, 50), box("c", 100, 50), box("d", 110, 55), box("edge", 195, 95)}
	s.Edges = []*scene.Edge{{ID: "a->b", From: "a", To: "b"}}
	label.Solve(s, nil, label.Options{})
	// A far label and one under the edge, placed by hand.
	far := &scene.Label{Text: "far", Box: geom.R(20, 0, 20, 10), Placed: true, Dir: scene.N}
	s.Nodes[0].XLabel = far
	ps := check.Run(s, check.Options{FarFactor: 1})
	for _, want := range []struct{ code, subject string }{
		{check.CodeNodeOverlap, "c"},
		{check.CodeEdgeThroughNode, "a->b"},
		{check.CodeEdgeThroughLabel, "c"},
		{check.CodeNodeClipped, "edge"},
		{check.CodeLabelClipped, ""},
		{check.CodeLabelFar, "far"},
	} {
		if !has(ps, want.code, want.subject) {
			t.Errorf("missing %s for %q in\n%v", want.code, want.subject, ps)
		}
	}
}

func TestOverflow(t *testing.T) {
	s := scene.New("o")
	s.Nodes = []*scene.Node{{ID: "n", Shape: scene.Box, Label: &scene.Label{Text: "a rather long label"},
		Pos: geom.Pt(50, 50), Size: geom.Pt(30, 20), Positioned: true}}
	label.Solve(s, nil, label.Options{})
	if ps := check.Run(s, check.Options{}); !has(ps, check.CodeLabelOverflow, "a rather long label") {
		t.Errorf("no overflow in %v", ps)
	}
}

func TestAssertions(t *testing.T) {
	s := scene.New("a")
	s.Nodes = []*scene.Node{box("A", 20, 50), box("B", 120, 50), box("C", 220, 50), box("X", 120, 120), box("Y", 220, 120)}
	s.Nodes[1].Label.Text = "Rossio" // found by label as well as by ID
	s.Lines = []*scene.Line{{ID: "red", Stops: []string{"A", "B", "C"}}}
	s.Edges = []*scene.Edge{
		{ID: "r1", From: "A", To: "B", Line: "red"},
		{ID: "r2", From: "B", To: "C", Line: "red"},
		{ID: "via", From: "A", To: "C"}, // straight through B
	}
	s.Groups = []*scene.Group{
		{ID: "hub", Kind: "hub", Members: []string{"A", "B"}, Bounds: geom.R(0, 30, 150, 40)},
		{ID: "apart", Kind: "cluster", Members: []string{"X", "Y"}, Bounds: geom.R(90, 100, 160, 40)},
	}
	s.Assertions = scene.ParseAssertions(`
		exists:Rossio
		exists:Nowhere
		on:red:Rossio
		on:red:X
		not-via:red:X
		not-via:red:B
		not-via:via:Rossio
		not-via:Rossio
		connects:hub
		connects:apart
		on:blue:A
		frobnicate:A
		on:red`)
	label.Solve(s, nil, label.Options{})
	ps := check.Run(s, check.Options{})
	failed := map[string]bool{}
	invalid := map[string]bool{}
	for _, p := range ps {
		switch p.Code {
		case check.CodeAssertFailed:
			failed[p.Subject] = true
		case check.CodeAssertInvalid, check.CodeAssertUnknown:
			invalid[p.Subject] = true
		}
	}
	for _, a := range []string{"exists:Rossio", "on:red:Rossio", "not-via:red:X", "connects:hub"} {
		if failed[a] || invalid[a] {
			t.Errorf("%s should hold", a)
		}
	}
	for _, a := range []string{"exists:Nowhere", "on:red:X", "not-via:red:B", "not-via:via:Rossio", "not-via:Rossio", "connects:apart"} {
		if !failed[a] {
			t.Errorf("%s should fail", a)
		}
	}
	for _, a := range []string{"on:blue:A", "frobnicate:A", "on:red"} {
		if !invalid[a] {
			t.Errorf("%s should be reported as invalid", a)
		}
	}
}

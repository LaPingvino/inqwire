package label_test

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

func boxes(s *scene.Scene) []geom.Rect {
	var out []geom.Rect
	for _, l := range s.Labels() {
		out = append(out, l.Label.Box)
	}
	return out
}

func TestCrowdedFixture(t *testing.T) {
	s := fixture.Crowded()
	res := label.Solve(s, nil, label.Options{})
	t.Logf("labels %d, greedy %.1f -> %.1f after %d passes (%d moves, %d pair moves), unplaced %v",
		res.Labels, res.GreedyScore, res.Score, res.Passes, res.Moves, res.PairMoves, res.Unplaced)

	if res.Score > res.GreedyScore+1e-9 {
		t.Errorf("local search made it worse: %.2f -> %.2f", res.GreedyScore, res.Score)
	}
	unplaced := map[string]bool{}
	for _, u := range res.Unplaced {
		unplaced[u.Name] = true
	}
	if !unplaced["Cacilhas"] {
		t.Errorf("Cacilhas should be reported as unplaceable, got %v", res.Unplaced)
	}
	// Only labels in the two places built to be too tight may fail: the
	// knot on the south bank and the centre where four lines meet.
	contested := map[string]bool{"Cacilhas": true, "Almada Velha": true, "Romeira": true, "Pragal": true,
		"Baixa-Chiado": true, "Cais do Sodré": true, "Avenida": true, "Rato": true, "Martim Moniz": true}
	for _, u := range res.Unplaced {
		if !contested[u.Name] {
			t.Errorf("%s unplaced (%s), but it has room", u.Name, u.Reason)
		}
	}
	if len(res.Unplaced) > 4 {
		t.Errorf("too many unplaced labels: %v", res.Unplaced)
	}
	// No two placed labels overlap, except where one of them is reported.
	refs := s.Labels()
	for i, a := range refs {
		for _, b := range refs[i+1:] {
			ov := a.Label.Box.Overlap(b.Label.Box) / min(a.Label.Box.Area(), b.Label.Box.Area())
			if ov > 0.02 && !unplaced[a.Name()] && !unplaced[b.Name()] {
				t.Errorf("%q overlaps %q", a.Name(), b.Name())
			}
		}
	}
	// Every label of a placed station stays inside the canvas.
	for _, r := range refs {
		if !unplaced[r.Name()] && !s.Canvas.ContainsRect(r.Label.Box) {
			t.Errorf("%q leaves the canvas: %v", r.Name(), r.Label.Box)
		}
	}

	// Deterministic.
	s2 := fixture.Crowded()
	res2 := label.Solve(s2, nil, label.Options{})
	if res2.Score != res.Score {
		t.Errorf("score differs between runs: %v vs %v", res.Score, res2.Score)
	}
	b1, b2 := boxes(s), boxes(s2)
	for i := range b1 {
		if b1[i] != b2[i] {
			t.Fatalf("label %d placed differently between runs", i)
		}
	}

	// Greedy alone is no better than greedy + local search.
	g := fixture.Crowded()
	gres := label.Solve(g, nil, label.Options{GreedyOnly: true})
	if gres.Score < res.Score-1e-9 {
		t.Errorf("greedy only (%.2f) beat the full solve (%.2f)", gres.Score, res.Score)
	}
	t.Logf("greedy only: %.1f, unplaced %d", gres.Score, len(gres.Unplaced))
}

func TestHintDirection(t *testing.T) {
	s := scene.New("hint")
	s.Nodes = []*scene.Node{{ID: "a", Shape: scene.Point, Pos: geom.Pt(50, 50), Size: geom.Pt(4, 4), Positioned: true,
		XLabel: &scene.Label{Text: "West", Hint: scene.LabelHint{Dir: scene.W}}}}
	s.Canvas = geom.R(0, 0, 100, 100)
	label.Solve(s, nil, label.Options{})
	if d := s.Nodes[0].XLabel.Dir; d != scene.W {
		t.Errorf("hinted label went %q, want w", d)
	}
}

func TestEdgeLabelBesideEdge(t *testing.T) {
	s := scene.New("edge")
	s.Nodes = []*scene.Node{
		{ID: "a", Shape: scene.Box, Pos: geom.Pt(20, 50), Size: geom.Pt(20, 20), Positioned: true},
		{ID: "b", Shape: scene.Box, Pos: geom.Pt(220, 50), Size: geom.Pt(20, 20), Positioned: true},
	}
	s.Edges = []*scene.Edge{{ID: "a->b", From: "a", To: "b", Label: &scene.Label{Text: "label"}}}
	label.Solve(s, nil, label.Options{})
	l := s.Edges[0].Label
	if !l.Placed {
		t.Fatal("edge label not placed")
	}
	if l.Box.Max.Y > 50 && l.Box.Min.Y < 50 {
		t.Errorf("edge label %v sits on its edge", l.Box)
	}
	if c := l.Box.Center(); c.X < 90 || c.X > 150 {
		t.Errorf("edge label centre %v is not near the middle", c)
	}
}

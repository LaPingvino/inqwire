package label

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// The legend goes to the chosen corner when it is free, and elsewhere
// along the edge when a station or a line is there.
func TestPlaceLegend(t *testing.T) {
	s := scene.New("l")
	s.Canvas = geom.R(0, 0, 400, 300)
	s.CanvasFixed = true
	s.Default = scene.Style{FontSize: 9}
	b := PlaceLegend(s, 80, 40, scene.SW)
	if b.Min.X > LegendPad+0.01 || b.Max.Y < 300-LegendPad-0.01 {
		t.Fatalf("empty map: legend at %v, want the south-west corner", b)
	}
	// A station in the south-west corner, a line along the bottom.
	s.Nodes = append(s.Nodes,
		&scene.Node{ID: "lagos", Shape: scene.Circle, Pos: geom.Pt(30, 280), Size: geom.Pt(7, 7), Positioned: true},
		&scene.Node{ID: "faro", Shape: scene.Circle, Pos: geom.Pt(150, 280), Size: geom.Pt(7, 7), Positioned: true})
	s.Edges = append(s.Edges, &scene.Edge{ID: "e", From: "lagos", To: "faro"})
	b = PlaceLegend(s, 80, 40, scene.SW)
	for _, n := range s.Nodes {
		if n.Bounds().Overlap(b) > 0 {
			t.Errorf("legend %v covers %s", b, n.ID)
		}
	}
	if s.EdgePath(s.Edges[0]).LengthIn(b) > 0 {
		t.Errorf("legend %v covers the line", b)
	}
}

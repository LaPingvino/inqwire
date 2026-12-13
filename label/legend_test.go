package label

import (
	"fmt"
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

// A long legend on a small fixed canvas goes into columns, within the
// share of the width the style properties allow; a style can turn it
// off by allowing one column only.
func TestLegendColumns(t *testing.T) {
	s := scene.New("c")
	s.Canvas = geom.R(0, 0, 400, 150)
	s.CanvasFixed = true
	s.Default = scene.Style{FontSize: 9}
	s.Legend = scene.Legend{Show: true}
	for i := 0; i < 8; i++ {
		id := string(rune('a' + i))
		s.Lines = append(s.Lines, &scene.Line{ID: id, Label: "Line " + id, Style: scene.Style{Stroke: []string{"#E2001A", "#0057A8", "#00985F", "#F5A300", "#7B2481", "#00A3E8", "#8B5E3C", "#666666"}[i], StrokeWidth: 3}})
		s.Edges = append(s.Edges, &scene.Edge{ID: id + ".1", From: id + "1", To: id + "2", Line: id})
	}
	w, _, ok := legendSize(s, nil, s.Knob(scene.KnobLegendColumnsShare), s.Knob(scene.KnobLegendTallShare))
	if !ok || s.Legend.Columns < 2 || w > 0.6*400+2*LegendPad+1e-9 {
		t.Errorf("columns %d, width %.0f", s.Legend.Columns, w)
	}
	s.Knobs = map[string]float64{scene.KnobLegendColumnsMax: 1}
	if legendSize(s, nil, 0.6, 0.3); s.Legend.Columns != 1 {
		t.Errorf("columns-max 1: %d columns", s.Legend.Columns)
	}
}

// A group's title steps aside from an edge that runs through its middle.
func TestTitleDodgesEdges(t *testing.T) {
	build := func() *scene.Scene {
		s := scene.New("t")
		s.Default = scene.Style{FontSize: 9}
		s.Nodes = append(s.Nodes,
			&scene.Node{ID: "top", Shape: scene.Box, Pos: geom.Pt(100, -60), Size: geom.Pt(40, 20), Positioned: true},
			&scene.Node{ID: "in", Shape: scene.Box, Pos: geom.Pt(100, 60), Size: geom.Pt(40, 20), Positioned: true})
		s.Groups = append(s.Groups, &scene.Group{ID: "g", Kind: "cluster", Label: &scene.Label{Text: "Cluster"},
			Members: []string{"in"}, Bounds: geom.R(0, 0, 200, 100)})
		s.Edges = append(s.Edges, &scene.Edge{ID: "e", From: "top", To: "in"})
		Measure(s, nil)
		PlaceFixed(s)
		return s
	}
	s := build()
	if b := s.Groups[0].Label.Box; b.Min.X <= 100 && b.Max.X >= 100 {
		t.Errorf("title %v still on the edge", b)
	}
	s2 := build()
	s2.Knobs = map[string]float64{scene.KnobTitleDodge: 0}
	PlaceFixed(s2)
	if b := s2.Groups[0].Label.Box; !(b.Min.X <= 100 && b.Max.X >= 100) {
		t.Errorf("title-dodge 0: title %v moved", b)
	}
}

// A legend that covers a station or a line wherever it goes along the
// edge gets a band of its own when the canvas's height is free (a map
// fitted to a width): the canvas grows below (above for a north
// corner) and the legend sits in the band. A target with a height, or
// legend.band = 0, keeps it on the map.
func TestLegendBand(t *testing.T) {
	crowded := func(target scene.Target, knobs map[string]float64) *scene.Scene {
		s := scene.New("b")
		s.Canvas = geom.R(0, 0, 200, 100)
		s.CanvasFixed = true
		s.Target = target
		s.Knobs = knobs
		s.Default = scene.Style{FontSize: 7}
		s.Legend = scene.Legend{Show: true}
		// a station every 20 pt over the whole canvas, a line through
		// each row: no edge place is free
		for y := 10.0; y < 100; y += 20 {
			prev := ""
			for x := 10.0; x < 200; x += 20 {
				id := fmt.Sprint(x, ",", y)
				s.Nodes = append(s.Nodes, &scene.Node{ID: id, Shape: scene.Circle, Pos: geom.Pt(x, y), Size: geom.Pt(4, 4), Positioned: true})
				if prev != "" {
					s.Edges = append(s.Edges, &scene.Edge{ID: prev + id, From: prev, To: id, Line: "r"})
				}
				prev = id
			}
		}
		s.Lines = append(s.Lines, &scene.Line{ID: "r", Label: "Red", Style: scene.Style{Stroke: "#E2001A", StrokeWidth: 2}})
		return s
	}
	s := crowded(scene.Target{Width: 200, Class: scene.Pocket}, nil)
	Solve(s, nil, Options{})
	b := s.Legend.Box
	if s.Canvas.H() <= 100 || b.Min.Y < 100-1e-9 || b.Max.Y > s.Canvas.Max.Y-LegendPad+1e-9 {
		t.Errorf("free height: canvas %v, legend %v", s.Canvas, b)
	}
	if legendCovers(s, b) {
		t.Errorf("the legend in its band covers something: %v", b)
	}
	s = crowded(scene.Target{Width: 200, Class: scene.Pocket}, nil)
	s.Legend.Corner = scene.NW
	Solve(s, nil, Options{})
	if b := s.Legend.Box; s.Canvas.Min.Y >= 0 || b.Max.Y > 1e-9 {
		t.Errorf("north corner: canvas %v, legend %v", s.Canvas, b)
	}
	for _, c := range []*scene.Scene{
		crowded(scene.Target{Width: 200, Height: 100, Class: scene.Pocket}, nil),
		crowded(scene.Target{Width: 200, Class: scene.Pocket}, map[string]float64{scene.KnobLegendBand: 0}),
	} {
		Solve(c, nil, Options{})
		if c.Canvas != geom.R(0, 0, 200, 100) {
			t.Errorf("the canvas grew: %v (target %v, knobs %v)", c.Canvas, c.Target, c.Knobs)
		}
	}
}

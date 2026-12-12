package label_test

import (
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// An L-shaped lake: the centre of its box is dry land, so the name must
// find a place inside the water.
func TestAreaNameInsideConcaveArea(t *testing.T) {
	s := scene.New("lake")
	s.Canvas = geom.R(0, 0, 300, 300)
	s.CanvasFixed = true
	lake := &scene.Area{ID: "lake", Name: "Long Lake", Kind: "water", Label: &scene.Label{Text: "Long Lake"},
		Rings: []geom.Polygon{{geom.Pt(10, 10), geom.Pt(290, 10), geom.Pt(290, 60), geom.Pt(60, 60), geom.Pt(60, 290), geom.Pt(10, 290)}}}
	s.Areas = append(s.Areas, lake)
	res := label.Solve(s, nil, label.Options{})
	if len(res.Unplaced) > 0 {
		t.Fatalf("unplaced: %v", res.Unplaced)
	}
	b := lake.Label.Box
	for _, p := range []geom.Point{b.Min, b.Max, {X: b.Min.X, Y: b.Max.Y}, {X: b.Max.X, Y: b.Min.Y}} {
		if !lake.Contains(p) {
			t.Errorf("the name's box %v reaches off the water at %v", b, p)
		}
	}
}

// A long name between two close neighbours fits only on two lines.
func TestTwoLineRescue(t *testing.T) {
	build := func() *scene.Scene {
		s := scene.New("row")
		s.Canvas = geom.R(0, 0, 200, 80)
		s.CanvasFixed = true
		for i, name := range []string{"West", "Vila Franca de Xira", "East"} {
			s.Nodes = append(s.Nodes, &scene.Node{ID: string(rune('a' + i)), Shape: scene.Circle,
				Pos: geom.Pt(40+float64(i)*60, 40), Size: geom.Pt(6, 6), Positioned: true,
				XLabel: &scene.Label{Text: name}})
		}
		return s
	}
	s := build()
	res := label.Solve(s, nil, label.Options{})
	mid := s.Node("b").XLabel
	if len(res.Unplaced) > 0 {
		t.Fatalf("unplaced: %v", res.Unplaced)
	}
	if !strings.Contains(mid.Wrap, "\n") || mid.Text != "Vila Franca de Xira" {
		t.Errorf("the long name should be drawn on two lines, with its text kept: wrap %q, text %q", mid.Wrap, mid.Text)
	}
	if mid.Size.X >= 110 {
		t.Errorf("the measured size is not the wrapped one: %v", mid.Size)
	}
}

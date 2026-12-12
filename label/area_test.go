package label_test

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// shoreScene is a narrow peninsula in the sea, named by a point on its
// land, and a station west of the point whose name, on its preferred
// side, takes the very spot the peninsula's name needs. The station's
// name has room on its other side; the peninsula's name has none but
// partly on the water.
func shoreScene() (*scene.Scene, *scene.Area) {
	s := scene.New("shore")
	s.Canvas = geom.R(0, 0, 300, 200)
	s.CanvasFixed = true
	sea := &scene.Area{ID: "sea", Name: "Sea", Kind: "water",
		Rings: []geom.Polygon{
			{geom.Pt(0, 0), geom.Pt(300, 0), geom.Pt(300, 200), geom.Pt(0, 200)},
			{geom.Pt(0, 106), geom.Pt(160, 106), geom.Pt(160, 132), geom.Pt(0, 132)}, // the land
		}}
	pen := &scene.Area{ID: "pen", Name: "Barreiro peninsula", Kind: "land", Part: "sea", Label: &scene.Label{Text: "Barreiro peninsula"}}
	at := geom.Pt(118, 119)
	pen.Anchor = &at
	s.Areas = append(s.Areas, sea, pen)
	s.Nodes = []*scene.Node{
		{ID: "st", Shape: scene.Circle, Pos: geom.Pt(70, 119), Size: geom.Pt(6, 6), Positioned: true,
			XLabel: &scene.Label{Text: "Seixal", Hint: scene.LabelHint{Prefer: []scene.Compass{scene.E, scene.W}}}},
	}
	return s, pen
}

// A station's name and a feature's name want the same spot: the
// station's name steps aside, since the feature's name has nowhere else
// on its land. (The solver used to keep whichever it placed first and
// leave the other on the water: the pair search only looked at labels
// that collide, not at a name pushed off its feature.)
func TestFeatureNameKeepsItsLand(t *testing.T) {
	s, pen := shoreScene()
	res := label.Solve(s, nil, label.Options{})
	sea := s.Area("sea")
	b := pen.Label.Box
	wet := 0
	for i := 0; i < 5; i++ {
		for j := 0; j < 5; j++ {
			if sea.Contains(geom.Pt(b.Min.X+b.W()*(float64(i)+0.5)/5, b.Min.Y+b.H()*(float64(j)+0.5)/5)) {
				wet++
			}
		}
	}
	st := s.Node("st").XLabel
	t.Logf("peninsula %v (%d/25 wet), station %v %s", b, wet, st.Box, st.Dir)
	if wet > 0 {
		t.Errorf("the peninsula's name lies %d/25 on the water", wet)
	}
	if st.Box.Overlap(b) > 0 {
		t.Errorf("the names overlap")
	}
	// The station's name was moved off its preferred side, and the
	// solver says by what.
	var by []string
	for _, d := range res.Displaced {
		if d.Name == "Seixal" {
			by = d.By
		}
	}
	if len(by) != 1 || by[0] != "label Barreiro peninsula" {
		t.Errorf("the station's name should be displaced by the peninsula's name alone, got %q (%+v)", by, res.Displaced)
	}
}

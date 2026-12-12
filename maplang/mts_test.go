package maplang_test

import (
	"os"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
)

// The MTS map (testdata/mts.toml) is a real map: Muĉjo's, from the first
// real trial of InqWire. Each test here holds one thing that trial found
// wrong.

func drawMTS(t *testing.T) *maplang.Drawing {
	t.Helper()
	src, err := os.ReadFile("testdata/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// codes returns the problems with the given codes.
func codes(d *maplang.Drawing, cs ...string) []check.Problem {
	var out []check.Problem
	for _, p := range d.Problems {
		for _, c := range cs {
			if p.Code == c {
				out = append(out, p)
			}
		}
	}
	return out
}

// Labels keep apart: none overlaps, none comes nearer another than the
// minimum gap, every one is placed.
func TestMTSLabelsApart(t *testing.T) {
	d := drawMTS(t)
	for _, p := range codes(d, check.CodeLabelOverlap, check.CodeLabelGap, check.CodeLabelUnplaced, check.CodeLabelClipped) {
		t.Errorf("%s", p)
	}
	// The sublabel is a line of its own, smaller, and set further from
	// the name than the lines of one name are from each other (0.2 font
	// sizes of leading).
	c := d.Scene.Node("cacilhas").XLabel
	fs := 9.0
	space := c.SubTop - 0.77*c.SubSize - fs // name's descent to sublabel's ascent
	if c.Sub == "" || c.SubSize >= fs || space < 0.25*fs {
		t.Errorf("Cacilhas' sublabel: size %.1f, %.1f pt below the name", c.SubSize, space)
	}
}

// The Y reads as a Y: the trunk from Cacilhas runs into Pragal, where
// the lines part, and no line turns back. The given positions put Pragal
// a little behind Cova da Piedade; the layout moves it on (and says so),
// and without that the checks catch the loop.
func TestMTSJunction(t *testing.T) {
	d := drawMTS(t)
	for _, p := range codes(d, check.CodeLineLoopsBack, check.CodeJunctionOffTrunk) {
		t.Errorf("%s", p)
	}
	if len(codes(d, check.CodeUntangled)) != 1 {
		t.Errorf("want one position_untangled note, got %v", codes(d, check.CodeUntangled))
	}
	// Geographic order along the trunk and both branches.
	pos := func(id string) (float64, float64) { p := d.Scene.Node(id).Pos; return p.X, p.Y }
	_, yc := pos("cova-da-piedade")
	_, yp := pos("pragal-mts")
	_, yr := pos("ramalha")
	if !(yr < yc && yc < yp) {
		t.Errorf("trunk out of order: Ramalha %.0f, Cova da Piedade %.0f, Pragal %.0f (y down)", yr, yc, yp)
	}
	xm, _ := pos("monte-de-caparica")
	xu, _ := pos("universidade")
	xpp, ypp := pos("parque-da-paz")
	xp, _ := pos("pragal-mts")
	if !(xu < xm && xm < xp && xpp > xp && ypp > yp) {
		t.Error("the branches left Pragal the wrong way: Universidade's to the west, Corroios' to the south-east")
	}

	src, err := os.ReadFile("testdata/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := maplang.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	m.Layout.NoUntangle = true
	raw, err := maplang.DrawMap(m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(codes(raw, check.CodeLineLoopsBack, check.CodeJunctionOffTrunk)) == 0 {
		t.Errorf("drawn as given, the loop at Pragal should be caught; problems: %v", raw.Problems)
	}
}

// The Tagus is drawn along its real shore: Cacilhas and every other
// station stays on land, the river's name sits on the river.
func TestMTSWater(t *testing.T) {
	d := drawMTS(t)
	for _, p := range codes(d, check.CodeWaterOverStation, check.CodeAssertFailed) {
		t.Errorf("%s", p)
	}
	tejo := d.Scene.Area("tejo")
	if len(tejo.Rings) == 0 || !tejo.Contains(d.Scene.Node("cais-do-sodre").Pos.Add(geom.Pt(0, 40))) {
		t.Error("the river should run between Cais do Sodré and Cacilhas")
	}
}

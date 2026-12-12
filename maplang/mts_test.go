package maplang_test

import (
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/svg"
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

// drawMTSWith draws the MTS map with one change to its source.
func drawMTSWith(t *testing.T, from, to string) *maplang.Drawing {
	t.Helper()
	src, err := os.ReadFile("testdata/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), from) {
		t.Fatalf("mts.toml lacks %q", from)
	}
	d, err := maplang.Draw([]byte(strings.Replace(string(src), from, to, 1)), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// Fertagus, a two-stop context line between the hubs, runs beside the
// MTS corridor that already joins them instead of inventing a route of
// its own, and passes beside the stations it does not call at.
func TestMTSContextLine(t *testing.T) {
	d := drawMTS(t)
	for _, p := range codes(d, check.CodeLineDetour, check.CodeEdgeThroughNode) {
		t.Errorf("%s", p)
	}
	path := d.Scene.EdgePath(d.Scene.Edge("fertagus.1"))
	for _, id := range []string{"parque-da-paz", "antonio-gedeao", "laranjeiro", "santo-amaro", "casa-do-povo"} {
		n := d.Scene.Node(id)
		dist := math.Inf(1)
		for i := 1; i < len(path); i++ {
			dist = math.Min(dist, geom.SegmentDist(path[i-1], path[i], n.Pos))
		}
		if dist < n.Size.X/2 || dist > n.Size.X/2+8 {
			t.Errorf("Fertagus passes %.1f pt from %s's centre (its circle: %.1f): should run just beside it", dist, id, n.Size.X/2)
		}
	}
}

// legend = false keeps a line out of the legend and the legend
// assertion holds; context = "badge" draws no line, a badge on its
// stations' names instead.
func TestMTSLegendAndBadge(t *testing.T) {
	d := drawMTSWith(t, "name = \"Fertagus\"\n", "name = \"Fertagus\"\nlegend = false\n")
	for _, p := range codes(d, check.CodeAssertFailed) {
		t.Errorf("legend = false: %s", p)
	}
	for _, e := range d.Scene.LegendEntries() {
		if e.Text == "Fertagus" {
			t.Error("legend = false, yet Fertagus is in the legend")
		}
	}
	d = drawMTSWith(t, "name = \"Fertagus\"\n", "name = \"Fertagus\"\ncontext = \"badge\"\n")
	for _, p := range codes(d, check.CodeAssertFailed, check.CodeLabelOverlap, check.CodeLabelGap) {
		t.Errorf("badge: %s", p)
	}
	if len(d.Scene.LineEdges("fertagus")) != 0 {
		t.Error("a badge line is not drawn")
	}
	for _, h := range []string{"pragal", "corroios"} {
		if l := d.Scene.Group(h).Label; len(l.Badges) != 1 || l.Badges[0].Text != "Fertagus" || l.Badges[0].Colour != "#8E0045" {
			t.Errorf("%s: badges %v", h, l.Badges)
		}
	}
	if _, err := maplang.Read([]byte("[line.x]\nstations = [\"a\", \"b\"]\ncontext = \"loop\"\n")); err == nil || !strings.Contains(err.Error(), "line.x.context") {
		t.Errorf("a bad context value: %v", err)
	}
}

// The map's title and subtitle head the legend box; the legend draws
// every line as wide as the map does; termini and hubs stand out.
func TestMTSStyle(t *testing.T) {
	d := drawMTSWith(t, "title = \"MTS light metro\"\n", "title = \"MTS light metro\"\nsubtitle = \"Almada and Seixal\"\n")
	if d.Scene.Legend.Heading != "MTS light metro" || d.Scene.Legend.Subheading != "Almada and Seixal" {
		t.Errorf("heading %q, subheading %q", d.Scene.Legend.Heading, d.Scene.Legend.Subheading)
	}
	out := string(svg.Bytes(d.Scene, svg.Options{}))
	for _, want := range []string{">MTS light metro</text>", ">Almada and Seixal</text>"} {
		if !strings.Contains(out, want) {
			t.Errorf("the SVG lacks %q", want)
		}
	}
	for _, e := range d.Scene.LegendEntries() {
		for _, l := range d.Scene.Lines {
			if l.Label == e.Text && len(d.Scene.LineEdges(l.ID)) > 0 {
				if w := d.Scene.EdgeStyle(d.Scene.LineEdges(l.ID)[0]).StrokeWidth; w != e.Style.StrokeWidth {
					t.Errorf("%s: %v pt on the map, %v in the legend", l.ID, w, e.Style.StrokeWidth)
				}
			}
		}
	}
	for _, id := range []string{"cacilhas", "universidade"} {
		if n := d.Scene.Node(id); !strings.Contains(n.Class, "terminus") || n.Size.X <= d.Scene.Node("fomega").Size.X {
			t.Errorf("%s should be drawn as a terminus: class %q, size %v", id, n.Class, n.Size)
		}
	}
	if !strings.Contains(out, `paint-order="stroke"`) {
		t.Error("station names should have a halo")
	}
}

func TestMTSGolden(t *testing.T) {
	d := drawMTS(t)
	got := svg.Bytes(d.Scene, svg.Options{Background: "white"})
	if *update {
		if err := os.WriteFile("testdata/mts.svg", got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/mts.svg")
	if err != nil {
		t.Fatalf("%v (run go test ./maplang -update)", err)
	}
	if !fixture.SameSVG(got, want) {
		fixture.Keep("mts.svg", got)
		t.Error("mts.svg differs from the golden file (go test ./maplang -update, then look at it)")
	}
}

// Muĉjo's spec exactly as tried draws without errors. His hand-made
// water ring still draws as he gave it: no check can tell a ring that
// is wrong from one that is right, only the real shore (mts.toml) fixes
// that.
func TestMTSTrialAsGiven(t *testing.T) {
	src, err := os.ReadFile("testdata/mts-trial.toml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if check.Failed(d.Problems) {
		t.Errorf("problems: %v", d.Problems)
	}
	for _, p := range codes(d, check.CodeLabelGap, check.CodeLabelOverlap, check.CodeLineLoopsBack, check.CodeJunctionOffTrunk, check.CodeLineDetour) {
		t.Errorf("%s", p)
	}
}

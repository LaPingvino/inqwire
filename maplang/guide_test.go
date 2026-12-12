package maplang_test

import (
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/svg"
)

// Tests on the guide maps of the set (testdata/maps): each breaks or
// changes one thing in a real map and looks at what InqWire does.

func guideMap(t *testing.T, name string) string {
	t.Helper()
	src, err := os.ReadFile("testdata/maps/" + name + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

func drawGuide(t *testing.T, src string) *maplang.Drawing {
	t.Helper()
	d, err := maplang.Draw([]byte(src), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func replaced(t *testing.T, src, from, to string) string {
	t.Helper()
	if !strings.Contains(src, from) {
		t.Fatalf("map lacks %q", from)
	}
	return strings.Replace(src, from, to, 1)
}

func problemsOf(d *maplang.Drawing, code string) []check.Problem {
	var out []check.Problem
	for _, p := range d.Problems {
		if p.Code == code {
			out = append(out, p)
		}
	}
	return out
}

// The interurban legend in the south-west corner covered the Lagos dot
// and nothing said so. Now it moves to free space along the edge, and
// the check would catch it if it did not.
func TestLegendLeavesLagos(t *testing.T) {
	src := replaced(t, guideMap(t, "interurban"), `corner = "se"`, `corner = "sw"`)
	d := drawGuide(t, src)
	b := d.Scene.Legend.Box
	if b.Empty() {
		t.Fatal("no legend")
	}
	for _, n := range d.Scene.Nodes {
		if n.Bounds().Overlap(b) > 0 {
			t.Errorf("the legend covers %s", n.ID)
		}
	}
	for _, code := range []string{check.CodeLegendOverlap, check.CodeLegendOverLine} {
		for _, p := range problemsOf(d, code) {
			t.Errorf("%s", p)
		}
	}
}

// An offset is where the name goes when it is free there; when it is
// not, the name is placed as if there were none and the check says why.
func TestOffsetHonouredOrReported(t *testing.T) {
	src := guideMap(t, "lisbon-metro")
	// Alameda's offset puts the name nearer to Arroios than to Alameda.
	d := drawGuide(t, src)
	moved := problemsOf(d, check.CodeLabelMoved)
	if len(moved) != 1 || moved[0].Subject != "Alameda" || !strings.Contains(moved[0].Message, "arroios") {
		t.Errorf("Alameda: %v", moved)
	}
	// Rato, a terminus with room around it, takes the offset it is given.
	src = replaced(t, src, "at = [-9.15556, 38.71972]\nlabel = { prefer = [\"w\", \"sw\"] }", "at = [-9.15556, 38.71972]\nlabel = { offset = [-14, 10] }")
	d = drawGuide(t, src)
	n := d.Scene.Node("rato")
	c := n.XLabel.Box.Center()
	if dx, dy := c.X-n.Pos.X, c.Y-n.Pos.Y; abs(dx+14) > 0.5 || abs(dy-10) > 0.5 {
		t.Errorf("Rato's name is centred at %+.1f,%+.1f from it, want -14,+10", dx, dy)
	}
	for _, p := range problemsOf(d, check.CodeLabelMoved) {
		if p.Subject == "Rato" {
			t.Errorf("%s", p)
		}
	}
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}

// A hub is drawn as one station: its capsule, over the lines, and not
// its members' circles inside it.
func TestHubOneCapsule(t *testing.T) {
	d := drawGuide(t, guideMap(t, "mts"))
	out := string(svg.Bytes(d.Scene, svg.Options{}))
	if strings.Contains(out, `id="node-pragal-mts"`) || strings.Contains(out, `id="node-corroios-mts"`) {
		t.Error("hub members drawn as circles of their own")
	}
	capsule := strings.Index(out, `id="group-pragal"`)
	lastLine := strings.LastIndex(out, `id="edge-`)
	if capsule < 0 || capsule < lastLine {
		t.Errorf("the Pragal capsule is not drawn over the lines (capsule at %d, last line at %d)", capsule, lastLine)
	}
}

// Without the unlabelled towns he added on the real corridors, the
// triangle Lisboa–Évora–Faro drew Lisboa–Évora via Faro: a two-stop
// line whose stops other lines join was a context line by default. The
// default now needs the others' way to be nearly straight.
func TestTriangleNoDetour(t *testing.T) {
	src := guideMap(t, "interurban")
	for _, r := range [][2]string{
		{`["lisboa", "montemor", "evora"]`, `["lisboa", "evora"]`},
		{`["lisboa", "ourique", "faro"]`, `["lisboa", "faro"]`},
		{`["lisboa", "abrantes", "castelo-branco"]`, `["lisboa", "castelo-branco"]`},
	} {
		src = replaced(t, src, r[0], r[1])
	}
	d := drawGuide(t, src)
	for _, p := range problemsOf(d, check.CodeLineDetour) {
		t.Errorf("%s", p)
	}
}

// The Lisbon core at pocket size: names struck by lines, one far from
// its station, two too close. The centre grows until they fit, and says
// so; grow = false keeps the factor written.
func TestDenseCoreGrows(t *testing.T) {
	src := guideMap(t, "lisbon-suburban")
	d := drawGuide(t, src)
	for _, p := range d.Problems {
		if p.Severity != check.Info {
			t.Errorf("%s", p)
		}
	}
	if len(problemsOf(d, check.CodeExpandGrown)) != 1 {
		t.Error("no expand_grown note")
	}
	if d.Map.Layout.Expand.Factor != 2.6 {
		t.Errorf("the map's factor changed to %v", d.Map.Layout.Expand.Factor)
	}
	fixed := drawGuide(t, replaced(t, src, "factor = 2.6,", "factor = 2.6, grow = false,"))
	if len(problemsOf(fixed, check.CodeExpandGrown)) != 0 || len(problemsOf(fixed, check.CodeEdgeThroughLabel)) == 0 {
		t.Errorf("grow = false: %v", fixed.Problems)
	}
	// No name further than the displacement budget, whatever its height.
	for _, p := range problemsOf(fixed, check.CodeLabelFar) {
		t.Errorf("%s", p)
	}
}

// MTS line 2's official yellow is hard to see on white: the check notes
// it, and casing = "auto" outlines it (and line 3's lime), not line 1.
func TestLightLineCasing(t *testing.T) {
	src := guideMap(t, "mts")
	d := drawGuide(t, src)
	low := map[string]bool{}
	for _, p := range problemsOf(d, check.CodeLowContrast) {
		low[p.Subject] = true
	}
	if !low["mts2"] || !low["mts3"] || low["mts1"] {
		t.Errorf("line_low_contrast for %v", low)
	}
	d = drawGuide(t, replaced(t, src, "[map]\n", "[map]\ncasing = \"auto\"\n"))
	if n := len(problemsOf(d, check.CodeLowContrast)); n != 0 {
		t.Errorf("%d notes with casing", n)
	}
	out := string(svg.Bytes(d.Scene, svg.Options{}))
	if !strings.Contains(out, `stroke="#4d4d4d"`) {
		t.Error("no casing drawn")
	}
}

// The Universidade arm is long because it is: 2.3 km west of Pragal and
// 300 m from level, so it is drawn long and flat. expand.outer draws the
// outskirts shorter when a map wants that.
func TestOuterShortensArms(t *testing.T) {
	src := guideMap(t, "mts")
	arm := func(d *maplang.Drawing) float64 {
		return d.Scene.Node("universidade").Pos.Dist(d.Scene.Node("pragal-mts").Pos)
	}
	exp := `expand = { centre = "bento-goncalves", factor = 1.3, radius = 1.2, grow = false%s }`
	plain := drawGuide(t, replaced(t, src, "[map]\n", "[map]\n"+strings.Replace(exp, "%s", "", 1)+"\n"))
	short := drawGuide(t, replaced(t, src, "[map]\n", "[map]\n"+strings.Replace(exp, "%s", ", outer = 0.6", 1)+"\n"))
	if a, b := arm(plain), arm(short); b > 0.85*a {
		t.Errorf("outer = 0.6: arm %.0f pt, was %.0f", b, a)
	}
}

package metro_test

import (
	"math"
	"os"
	"sort"
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
)

// lisbon lays the fixture out, schematic or geographic.
func lisbon(t *testing.T, schematic bool) (*scene.Scene, metro.Result) {
	t.Helper()
	src, err := os.ReadFile("../maplang/testdata/lisbon.toml")
	if err != nil {
		t.Fatal(err)
	}
	m, err := maplang.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	m.Layout.Schematic = schematic
	res, err := metro.Layout(m.Scene, m.Layout)
	if err != nil {
		t.Fatal(err)
	}
	return m.Scene, res
}

func octilinear(d geom.Point) bool {
	a := math.Atan2(d.Y, d.X) / (math.Pi / 4)
	return math.Abs(a-math.Round(a)) < 1.0/45
}

// Every drawn piece of every line but the ferries is at a multiple of
// 45° (the rounded corners aside: pieces under 2 pt).
func TestOctilinear(t *testing.T) {
	s, res := lisbon(t, true)
	t.Logf("grid %.1f, bends %d -> %d, %d moves, mean displacement %.2f grid",
		res.Grid, res.BendsBefore, res.Bends, res.Moves, res.Displacement)
	if res.Bends > res.BendsBefore {
		t.Errorf("the optimisation added bends: %d -> %d", res.BendsBefore, res.Bends)
	}
	for _, e := range s.Edges {
		if s.Line(e.Line).Mode == "ferry" {
			continue
		}
		p := e.Route.Flatten(8)
		for i := 1; i < len(p); i++ {
			if d := p[i].Sub(p[i-1]); d.Len() > 2 && !octilinear(d) {
				t.Errorf("edge %s: a piece at %.1f°", e.ID, math.Atan2(-d.Y, d.X)*180/math.Pi)
				break
			}
		}
	}
}

func angle(a, b geom.Point) float64 {
	c := (a.X*b.X + a.Y*b.Y) / (a.Len() * b.Len())
	return math.Acos(math.Max(-1, math.Min(1, c))) * 180 / math.Pi
}

// Each stop-to-stop link keeps its geographic direction within 60°
// (a little more for hub members, which sit beside the hub's centre),
// and the order of links around each junction is the geographic one.
func TestTopologyKept(t *testing.T) {
	geo, _ := lisbon(t, false)
	sch, _ := lisbon(t, true)
	for _, e := range sch.Edges {
		if sch.Line(e.Line).Mode == "ferry" {
			continue
		}
		d1 := sch.Node(e.To).Pos.Sub(sch.Node(e.From).Pos)
		d0 := geo.Node(e.To).Pos.Sub(geo.Node(e.From).Pos)
		if a := angle(d0, d1); a > 66 {
			t.Errorf("edge %s turned %.0f° from its geographic direction", e.ID, a)
		}
	}
	order := func(s *scene.Scene, id string) []string {
		seen := map[string]bool{}
		var nb []string
		for _, e := range s.Edges {
			if s.Line(e.Line).Mode == "ferry" {
				continue
			}
			o := ""
			switch id {
			case e.From:
				o = e.To
			case e.To:
				o = e.From
			}
			if o != "" && !seen[o] {
				seen[o] = true
				nb = append(nb, o)
			}
		}
		c := s.Node(id).Pos
		sort.Slice(nb, func(i, j int) bool {
			a, b := s.Node(nb[i]).Pos.Sub(c), s.Node(nb[j]).Pos.Sub(c)
			return math.Atan2(a.Y, a.X) < math.Atan2(b.Y, b.X)
		})
		return nb
	}
	for _, n := range sch.Nodes {
		a, b := order(geo, n.ID), order(sch, n.ID)
		if len(a) < 3 {
			continue
		}
		rot := -1
		for i := range b {
			if b[i] == a[0] {
				rot = i
			}
		}
		for i := range a {
			if rot < 0 || a[i] != b[(rot+i)%len(b)] {
				t.Errorf("%s: links around it in order %v, geographically %v", n.ID, b, a)
				break
			}
		}
	}
}

// Stations stay on their side of the shore, and the named features on
// theirs: water features on the water, the peninsula on land.
func TestCoastSides(t *testing.T) {
	geo, _ := lisbon(t, false)
	sch, _ := lisbon(t, true)
	gw, sw := geo.Area("tejo"), sch.Area("tejo")
	flips := 0
	for _, n := range sch.Nodes {
		g, s := gw.Contains(geo.Node(n.ID).Pos), sw.Contains(n.Pos)
		if g != s {
			flips++
			t.Logf("%s moved from %v to %v water", n.ID, g, s)
		}
	}
	if flips > 0 {
		t.Errorf("%d stations crossed the shore", flips)
	}
	for _, a := range sch.Areas {
		if a.Part != "tejo" || a.Anchor == nil {
			continue
		}
		if in := sw.Contains(*a.Anchor); in != (a.Kind == "water") {
			t.Errorf("feature %s (%s) is on the wrong side of the shore", a.Name, a.Kind)
		}
	}
	// Corners, a rounded one counted once: pieces longer than a few
	// points, the rest is the rounding between them.
	pieces := 0
	ring := sw.Rings[0]
	for i := range ring {
		if ring[i].Dist(ring[(i+1)%len(ring)]) > 8 {
			pieces++
		}
	}
	if pieces >= len(gw.Rings[0])*2 {
		t.Errorf("the coast was not simplified: %d pieces from %d points", pieces, len(gw.Rings[0]))
	}
}

func TestPinnedAndExpand(t *testing.T) {
	src := []byte(`
[map]
width = 400
height = 300
expand = { centre = "b", factor = 2, radius = 2 }
[station.a]
at = [-9.0, 38.0]
[station.b]
at = [-8.98, 38.0]
[station.c]
at = [-8.96, 38.01]
[station.p]
pos = [50, 250]
[line.x]
stations = ["a", "b", "c", "p"]
`)
	m, err := maplang.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := metro.Layout(m.Scene, m.Layout); err != nil {
		t.Fatal(err)
	}
	if p := m.Scene.Node("p").Pos; p != geom.Pt(50, 250) {
		t.Errorf("pinned station moved to %v", p)
	}
	a, b, c := m.Scene.Node("a").Pos, m.Scene.Node("b").Pos, m.Scene.Node("c").Pos
	if !(a.X < b.X && b.X < c.X) {
		t.Errorf("west-to-east order lost: %v %v %v", a, b, c)
	}
}

func TestDeterministic(t *testing.T) {
	s1, _ := lisbon(t, true)
	s2, _ := lisbon(t, true)
	for i := range s1.Nodes {
		if s1.Nodes[i].Pos != s2.Nodes[i].Pos {
			t.Fatalf("%s: %v vs %v", s1.Nodes[i].ID, s1.Nodes[i].Pos, s2.Nodes[i].Pos)
		}
	}
}

// The climb ends well before its cap, and the shape is kept: no station
// strays far from its projected place, and no line is straightened out
// of its general direction (each line's first-to-last direction stays
// within 30° of the geographic one).
func TestShapeKept(t *testing.T) {
	geo, _ := lisbon(t, false)
	sch, res := lisbon(t, true)
	if res.Rounds >= 40 {
		t.Errorf("the climb hit its cap of rounds (%d moves)", res.Moves)
	}
	if res.MaxDisplacement > 2.5 || res.Displacement > 1 {
		t.Errorf("stations strayed: mean %.2f, max %.2f grid", res.Displacement, res.MaxDisplacement)
	}
	for _, l := range sch.Lines {
		if l.Mode == "ferry" || len(l.Stops) < 4 {
			continue
		}
		a, b := l.Stops[0], l.Stops[len(l.Stops)-1]
		d1 := sch.Node(b).Pos.Sub(sch.Node(a).Pos)
		d0 := geo.Node(b).Pos.Sub(geo.Node(a).Pos)
		if ang := angle(d0, d1); ang > 30 {
			t.Errorf("line %s turned %.0f° overall", l.ID, ang)
		}
	}
}

// A hub as the expansion's centre gives the same layout every time, and
// a hub member pinned to a drawing position stays there.
func TestHubCentreAndPinnedMember(t *testing.T) {
	src := []byte(`
[map]
width = 400
height = 300
expand = { centre = "Mid", factor = 2.5, radius = 2 }
[station.a]
at = [-9.0, 38.0]
[station.m1]
at = [-8.97, 38.0]
[station.m2]
pos = [200, 160]
[station.c]
at = [-8.94, 38.01]
[station.d]
at = [-8.97, 38.04]
[line.x]
stations = ["a", "m1", "c"]
[line.y]
stations = ["m2", "d"]
[hub.mid]
name = "Mid"
stations = ["m1", "m2"]
`)
	var first []geom.Point
	for run := 0; run < 8; run++ {
		m, err := maplang.Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := metro.Layout(m.Scene, m.Layout); err != nil {
			t.Fatal(err)
		}
		if p := m.Scene.Node("m2").Pos; p != geom.Pt(200, 160) {
			t.Fatalf("pinned hub member moved to %v", p)
		}
		var pos []geom.Point
		for _, n := range m.Scene.Nodes {
			pos = append(pos, n.Pos)
		}
		if first == nil {
			first = pos
			continue
		}
		for i := range pos {
			if pos[i] != first[i] {
				t.Fatalf("run %d: %s at %v, first run %v", run, m.Scene.Nodes[i].ID, pos[i], first[i])
			}
		}
	}
}

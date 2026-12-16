package maplang_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
	"github.com/LaPingvino/inqwire/svg"
	"github.com/LaPingvino/inqwire/text"
)

// areaFixtures are the area diagrams: a zone map from GeoJSON (real
// municipal borders) and a floor plan in plane coordinates with sectors.
var areaFixtures = []string{"testdata/areas/aml-zones.toml", "testdata/areas/office-floor.toml", "testdata/areas/aml-figure.toml", "testdata/areas/aml-land.toml"}

func readArea(t *testing.T, path string) *maplang.Map {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m, err := maplang.ReadWith(src, style.FSLookup(os.DirFS(filepath.Dir(path))))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// Reading what Write writes gives the same scene (GeoJSON regions are
// written inline), and writing that again the same bytes.
func TestAreasRoundTrip(t *testing.T) {
	for _, path := range areaFixtures {
		m1 := readArea(t, path)
		out1 := maplang.Write(m1)
		m2, err := maplang.Read(out1)
		if err != nil {
			t.Fatalf("%s: reading the written map: %v", path, err)
		}
		if !reflect.DeepEqual(m1.Scene, m2.Scene) {
			t.Errorf("%s: the scene changed in a round trip", path)
			for i := range m1.Scene.Areas {
				if i < len(m2.Scene.Areas) && !reflect.DeepEqual(m1.Scene.Areas[i], m2.Scene.Areas[i]) {
					t.Errorf("area %s: %+v\nvs %+v", m1.Scene.Areas[i].ID, *m1.Scene.Areas[i], *m2.Scene.Areas[i])
					break
				}
			}
		}
		if out2 := maplang.Write(m2); !bytes.Equal(out1, out2) {
			t.Errorf("%s: writing twice gives different bytes", path)
		}
	}
}

// The area fixtures draw with no errors: their assertions
// (groups-complete, borders-source, area-labels, sectors-tile) hold.
func TestAreasDraw(t *testing.T) {
	for _, path := range areaFixtures {
		m := readArea(t, path)
		d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Problems {
			if p.Severity == check.Error {
				t.Errorf("%s: %v", path, p)
			}
		}
	}
}

// A group is drawn as one outline of its members' outer borders: the
// AML's groups have no inner border, every member is hidden, and a
// group's name stands for them.
func TestGroupsDrawnAsOne(t *testing.T) {
	m := readArea(t, areaFixtures[0])
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := d.Scene
	groups, members := 0, 0
	for _, a := range s.Areas {
		switch {
		case len(a.Members) > 0:
			groups++
			if len(a.Rings) == 0 || a.Anchor == nil || !a.Contains(*a.Anchor) {
				t.Errorf("group %s: rings %d, anchor %v inside it", a.ID, len(a.Rings), a.Anchor)
			}
		case a.Region:
			members++
			if a.Visible() {
				t.Errorf("region %s is drawn though in group %q", a.ID, a.In)
			}
		}
	}
	if groups != 7 || members != 18 {
		t.Errorf("%d groups of %d regions, want 7 of 18", groups, members)
	}
}

// Shared borders are simplified once: two neighbours draw the same
// points along their common border, so the map has no slivers. Every
// segment of a region's ring is on its arcs, and an arc two regions use
// is the same points in both.
func TestSharedBordersAgree(t *testing.T) {
	m := readArea(t, areaFixtures[0])
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	pts := map[geom.Point]int{}
	for _, a := range d.Scene.Areas {
		if !a.Region {
			continue
		}
		seen := map[geom.Point]bool{}
		for _, r := range a.Rings {
			for _, p := range r {
				if !seen[p] {
					seen[p] = true
					pts[p]++
				}
			}
		}
	}
	shared := 0
	for _, n := range pts {
		if n > 1 {
			shared++
		}
	}
	if shared < 50 {
		t.Errorf("only %d points shared by two regions: borders simplified apart", shared)
	}
}

// The sectors of a parent tile it: the assertion fails on a sector set
// that leaves a gap (a sector's ring cut short by hand).
func TestSectorsTile(t *testing.T) {
	m := readArea(t, areaFixtures[1])
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := d.Scene
	n := 0
	for _, a := range s.Areas {
		if a.SectorOf == "open-office" {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("%d sectors of open-office, want 3", n)
	}
	for _, a := range s.Areas {
		if a.SectorOf == "open-office" {
			a.Rings[0] = a.Rings[0][:len(a.Rings[0])-1] // drop a corner
			break
		}
	}
	s.Assertions = []scene.Assertion{{Source: "sectors-tile:open-office", Kind: "sectors-tile", Args: []string{"open-office"}}}
	res := check.Run(s, check.Options{})
	found := false
	for _, p := range res {
		if p.Code == check.CodeAssertFailed && strings.Contains(p.Message, "uncovered") {
			found = true
		}
	}
	if !found {
		t.Errorf("a sector cut short passes sectors-tile: %v", res)
	}
}

// A shaping point bends a line without being a station: no node, no
// name, and the route passes through it, on a geographic and a
// schematic layout, straight or smooth.
func TestShapingPoints(t *testing.T) {
	for _, layout := range []string{"geographic", "schematic"} {
		for _, shape := range []string{"", "flowline"} {
			src := `[map]
layout = "` + layout + `"
width = 400
height = 300
[station.a]
name = "Alpha"
at = [0, 0]
[station.b]
name = "Beta"
at = [0.2, 0]
[line.f]
stations = ["a", [0.1, 0.06], "b"]
`
			if shape != "" {
				src = strings.Replace(src, "[map]\n", "[map]\nstyle = \""+shape+"\"\n", 1)
			}
			m, err := maplang.Read([]byte(src))
			if err != nil {
				t.Fatalf("%s %s: %v", layout, shape, err)
			}
			if len(m.Scene.Nodes) != 2 {
				t.Errorf("%s %s: %d nodes, want 2 (a shaping point is no station)", layout, shape, len(m.Scene.Nodes))
			}
			d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
			if err != nil {
				t.Fatal(err)
			}
			s := d.Scene
			e := s.Edges[0]
			path := s.EdgePath(e)
			a, b := s.Node("a").Pos, s.Node("b").Pos
			// the bend: the farthest point of the path from the chord
			far := 0.0
			for _, p := range path {
				far = max(far, geom.SegmentDist(a, b, p))
			}
			if far < 0.15*a.Dist(b) {
				t.Errorf("%s %s: the route keeps within %.1f pt of the chord (%.1f long): the shaping point did not bend it", layout, shape, far, a.Dist(b))
			}
			out := maplang.Write(m)
			if !strings.Contains(string(out), "[0.1, 0.06]") {
				t.Errorf("%s %s: the shaping point is not written back:\n%s", layout, shape, out)
			}
		}
	}
}

// A region too small for its name gets it on a leader from a point
// inside it, and area-labels holds.
func TestSmallRegionLeader(t *testing.T) {
	src := `[map]
layout = "geographic"
projection = "plane"
width = 300
height = 200
assert = ["area-labels"]
[area.hall]
kind = "region"
name = "Hall"
ring = [[0, 0], [20, 0], [20, 12], [0, 12]]
[area.cupboard]
kind = "region"
name = "Cleaning cupboard"
ring = [[20, 0], [21, 0], [21, 1], [20, 1]]
`
	m, err := maplang.Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Problems {
		if p.Severity == check.Error {
			t.Errorf("%v", p)
		}
	}
	a := d.Scene.Area("cupboard")
	if a.Label == nil || !a.Label.Placed || len(a.Label.Leader) < 2 {
		t.Fatalf("the cupboard's name: %+v, want it placed on a leader", a.Label)
	}
	if !a.Contains(a.Label.Leader[0]) {
		t.Errorf("the leader starts at %v, outside the cupboard", a.Label.Leader[0])
	}
}

// drawn draws a map source read with a lookup over files (nil: none).
func drawn(t *testing.T, src string, files map[string]string) *maplang.Drawing {
	t.Helper()
	var lookup maplang.Lookup
	if files != nil {
		lookup = func(name string) ([]byte, error) {
			if b, ok := files[name]; ok {
				return []byte(b), nil
			}
			return nil, os.ErrNotExist
		}
	}
	m, err := maplang.ReadWith([]byte(src), lookup)
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// failed lists the assertion failures of s's assertions.
func failed(s *scene.Scene) []string {
	var out []string
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeAssertFailed {
			out = append(out, p.Message)
		}
	}
	return out
}

// squares is a GeoJSON source of four unit squares in a row, the first
// two in zone A, the others in B.
const squares = `{"type": "FeatureCollection", "features": [
{"type": "Feature", "properties": {"id": "pa1", "name": "One", "zone": "A"}, "geometry": {"type": "Polygon", "coordinates": [[[0, 0], [1, 0], [1, 1], [0, 1], [0, 0]]]}},
{"type": "Feature", "properties": {"id": "pa2", "name": "Two", "zone": "A"}, "geometry": {"type": "Polygon", "coordinates": [[[1, 0], [2, 0], [2, 1], [1, 1], [1, 0]]]}},
{"type": "Feature", "properties": {"id": "pb1", "name": "Three", "zone": "B"}, "geometry": {"type": "Polygon", "coordinates": [[[2, 0], [3, 0], [3, 1], [2, 1], [2, 0]]]}},
{"type": "Feature", "properties": {"id": "pb2", "name": "Four", "zone": "B"}, "geometry": {"type": "Polygon", "coordinates": [[[3, 0], [4, 0], [4, 1], [3, 1], [3, 0]]]}}]}`

// group-by makes a group per value of the property; prefix gathers the
// regions whose ID begins with it.
func TestGroupByAndPrefix(t *testing.T) {
	files := map[string]string{"sq.geojson": squares}
	d := drawn(t, `[map]
layout = "geographic"
projection = "plane"
[areas.sq]
geojson = "sq.geojson"
id = "id"
group-by = "zone"
`, files)
	s := d.Scene
	for _, g := range []string{"A", "B"} {
		a := s.Area(g)
		if a == nil || len(a.Members) != 2 {
			t.Fatalf("group-by: group %s is %+v", g, a)
		}
		if len(a.Rings) != 1 {
			t.Errorf("group %s draws %d rings, want one outline", g, len(a.Rings))
		}
	}
	if got := failed(s); len(got) > 0 {
		t.Errorf("group-by: %v", got)
	}
	d = drawn(t, `[map]
layout = "geographic"
projection = "plane"
[areas.sq]
geojson = "sq.geojson"
id = "id"
[group.a]
prefix = "pa"
name = "Zone A"
`, files)
	a := d.Scene.Area("a")
	if a == nil || strings.Join(a.Members, ",") != "pa1,pa2" {
		t.Fatalf("prefix: %+v", a)
	}
	if !d.Scene.Area("pb1").Visible() || d.Scene.Area("pa1").Visible() {
		t.Error("prefix: the wrong regions are hidden in the group")
	}
}

// The region assertions fail when broken: a region in no group, a
// border drawn that is no source border, a group drawing its inner
// border, a name placed away from its region.
func TestRegionAssertionsFail(t *testing.T) {
	files := map[string]string{"sq.geojson": squares}
	src := `[map]
layout = "geographic"
projection = "plane"
assert = ["groups-complete", "borders-source", "area-labels"]
[areas.sq]
geojson = "sq.geojson"
id = "id"
[group.a]
areas = ["pa1", "pa2"]
name = "Zone A"
[group.b]
areas = ["pb1"]
name = "Zone B"
`
	d := drawn(t, src, files)
	s := d.Scene
	got := strings.Join(failed(s), "\n")
	if !strings.Contains(got, "1 regions in no group: pb2") {
		t.Errorf("groups-complete passes with pb2 in no group: %q", got)
	}
	// an invented border: a corner moved off the arcs
	g := s.Area("a")
	ring := append(geom.Polygon(nil), g.Rings[0]...)
	g.Rings[0][1] = g.Rings[0][1].Add(geom.Pt(3, 3))
	if got := strings.Join(failed(s), "\n"); !strings.Contains(got, "no source border") {
		t.Errorf("borders-source passes an invented border: %q", got)
	}
	g.Rings[0] = ring
	// the inner border: the group drawn as its members' rings
	g.Rings = append([]geom.Polygon(nil), s.Area("pa1").Rings[0], s.Area("pa2").Rings[0])
	if got := strings.Join(failed(s), "\n"); !strings.Contains(got, "border between its own members") {
		t.Errorf("borders-source passes a group drawing its inner border: %q", got)
	}
	g.Rings = []geom.Polygon{ring}
	// a name away from its group
	l := s.Area("b").Label
	l.Box = l.Box.Translate(geom.Pt(0, 200))
	if got := strings.Join(failed(s), "\n"); !strings.Contains(got, "the name of b is not inside it") {
		t.Errorf("area-labels passes a name away from its area: %q", got)
	}
}

// A connection's label is placed on a pill: its box is its text plus
// the padding, and nothing else moves it off its line.
func TestConnectionPill(t *testing.T) {
	d := drawn(t, `[map]
layout = "geographic"
projection = "plane"
width = 400
height = 200
[area.a]
kind = "region"
name = "West"
ring = [[0, 0], [10, 0], [10, 6], [0, 6]]
[area.b]
kind = "region"
name = "East"
ring = [[10, 0], [20, 0], [20, 6], [10, 6]]
[connection.ab]
from = "a"
to = "b"
label = "Z2"
`, nil)
	var e *scene.Edge
	for _, x := range d.Scene.Edges {
		if x.Line == "ab" {
			e = x
		}
	}
	if e == nil || e.Label == nil {
		t.Fatal("no connection edge with a label")
	}
	l := e.Label
	if !l.Pill || !l.Placed {
		t.Fatalf("the connection's label: pill %v, placed %v", l.Pill, l.Placed)
	}
	f := label.FontOf(d.Scene.EdgeStyle(e))
	w := text.Default.Measure("Z2", f).Width
	if l.Size.X < w+2*label.PillPadX*f.Size-0.01 || l.Size.Y < f.Size {
		t.Errorf("the pill is %v for text %.2f wide at %v pt", l.Size, w, f.Size)
	}
	for _, n := range d.Scene.Nodes {
		if !n.Anchor {
			t.Errorf("node %s drawn for a connection between areas", n.ID)
		}
	}
}

// A shaping point on an orthogonal or hexalinear layout bends the line
// on that layout's angles.
func TestShapingPointsOnTheSet(t *testing.T) {
	for _, layout := range []string{"orthogonal", "hexalinear"} {
		src := `[map]
layout = "` + layout + `"
width = 400
height = 300
assert = ["angles-in:` + layout + `"]
[station.a]
name = "Alpha"
at = [0, 0]
[station.b]
name = "Beta"
at = [0.2, 0.01]
[line.f]
stations = ["a", [0.1, 0.07], "b"]
`
		d := drawn(t, src, nil)
		if got := failed(d.Scene); len(got) > 0 {
			t.Errorf("%s: %v", layout, got)
		}
	}
}

// The area fixtures match their goldens (maplang/testdata/areas/*.svg):
// the topology, the poles, the sectors and the names are decided alike
// on every processor (CI runs arm64 too).
func TestAreasGolden(t *testing.T) {
	for _, path := range areaFixtures {
		m := readArea(t, path)
		d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{})
		if err != nil {
			t.Fatal(err)
		}
		got := svg.Bytes(d.Scene, svg.Options{Background: "white"})
		golden := strings.TrimSuffix(path, ".toml") + ".svg"
		if *update {
			if err := os.WriteFile(golden, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(golden)
		if err != nil {
			t.Fatalf("%v (run go test ./maplang -update)", err)
		}
		if !fixture.SameSVG(got, want) {
			fixture.Keep(filepath.Base(golden), got)
			t.Errorf("%s differs from the golden file (go test ./maplang -update, then look at it)", golden)
		}
	}
}

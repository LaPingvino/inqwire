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
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// areaFixtures are the area diagrams: a zone map from GeoJSON (real
// municipal borders) and a floor plan in plane coordinates with sectors.
var areaFixtures = []string{"testdata/areas/aml-zones.toml", "testdata/areas/office-floor.toml"}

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

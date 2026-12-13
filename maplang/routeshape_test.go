package maplang_test

import (
	"os"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// shapeMap has a rail line and a metro line, each turning at a stop.
const shapeMap = `
[map]
title = "shapes"
width = 300
height = 300
layout = "geographic"

[station.a]
name = "A"
at = [0, 0]
[station.b]
name = "B"
at = [0.01, 0.012]
[station.c]
name = "C"
at = [0.02, 0]
[station.d]
name = "D"
at = [0, 0.02]
[station.e]
name = "E"
at = [0.01, 0.032]
[station.f]
name = "F"
at = [0.02, 0.02]

[line.r]
name = "Rail"
mode = "rail"
stops = ["a", "b", "c"]

[line.m]
name = "Metro"
mode = "metro"
stops = ["d", "e", "f"]
`

// curved says whether an edge's route bends away from its chord.
func curved(e *scene.Edge) bool {
	r := e.Route
	if len(r) < 4 {
		return false
	}
	a, b := r[0], r[len(r)-1]
	for _, c := range r[1 : len(r)-1] {
		if geom.SegmentDist(a, b, c) > 0.5 {
			return true
		}
	}
	return false
}

// TestLineRouteShape: route-shape set on a line kind curves those lines
// only; the drawing's applies to the rest.
func TestLineRouteShape(t *testing.T) {
	for _, tc := range []struct {
		rules       string
		rail, metro bool
	}{
		{``, false, false},
		{"[rule.\"line.rail\"]\nroute-shape = \"smooth\"\n", true, false},
		{"[rule.\"*\"]\nroute-shape = \"smooth\"\n[rule.\"line.metro\"]\nroute-shape = \"polyline\"\n", true, false},
		{"[rule.\"*\"]\nroute-shape = \"smooth\"\n", true, true},
	} {
		sh, err := style.Parse([]byte("[style]\nname = \"t\"\n"+tc.rules), nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := maplang.Draw([]byte(shapeMap), maplang.Options{Style: sh})
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range d.Scene.Edges {
			want := tc.metro
			if e.Line == "r" {
				want = tc.rail
			}
			if curved(e) != want {
				t.Errorf("%q: edge %s curved %v, want %v", tc.rules, e.ID, curved(e), want)
			}
		}
	}
}

// TestSmoothKeepsTracks: on a schematic layout a smooth line keeps to
// its octilinear track (every curve leaves and meets its stops along
// the angle set), so the flowline sheet's curves cross no more than the
// tracks do; on a geographic layout lines side by side on a link share
// their ends' directions and do not cross on it.
func TestSmoothKeepsTracks(t *testing.T) {
	src, err := os.ReadFile("testdata/maps/prague-metro.toml")
	if err != nil {
		t.Fatal(err)
	}
	sh, err := style.Resolve("flowline", nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.Draw(src, maplang.Options{Style: sh})
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range check.Assert(d.Scene, check.Options{}, "angles-in:octilinear:not=ferry") {
		if !o.OK {
			t.Errorf("prague in flowline: %v", o.Problems)
		}
	}
	poly, err := style.Parse([]byte("[style]\nname = \"p\"\nextends = \"flowline\"\n[rule.\"*\"]\nroute-shape = \"polyline\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := maplang.Draw(src, maplang.Options{Style: poly})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := check.Crossings(d.Scene), check.Crossings(p.Scene); a > b {
		t.Errorf("prague in flowline crosses %d times, on its tracks %d", a, b)
	}

	// Two lines side by side from a to b, parting at b.
	const parting = `
[map]
title = "parting"
width = 300
height = 300
layout = "geographic"
[station.a]
name = "A"
at = [0, 0]
[station.b]
name = "B"
at = [0.01, 0.002]
[station.c]
name = "C"
at = [0.02, 0.012]
[station.d]
name = "D"
at = [0.02, -0.01]
[station.z]
name = "Z"
at = [-0.01, 0.006]
[line.x]
name = "X"
stops = ["z", "a", "b", "c"]
[line.y]
name = "Y"
stops = ["a", "b", "d"]
`
	g, err := maplang.Draw([]byte(parting), maplang.Options{Style: sh})
	if err != nil {
		t.Fatal(err)
	}
	if n := check.Crossings(g.Scene); n != 0 {
		t.Errorf("lines side by side cross %d times", n)
	}
}

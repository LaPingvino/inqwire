package maplang_test

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

func geoArea(rings [][]scene.GeoPos) float64 {
	ps := make([]geom.Polygon, len(rings))
	for i, r := range rings {
		for _, g := range r {
			ps[i] = append(ps[i], geom.Pt(g.Lon, g.Lat))
		}
	}
	a := 0.0
	for i, r := range ps {
		if len(r) < 3 {
			continue
		}
		in := 0
		for j, o := range ps {
			if i != j && o.Contains(r[0]) {
				in++
			}
		}
		if in%2 == 0 {
			a += r.Area()
		} else {
			a -= r.Area()
		}
	}
	return a
}

// The AML on land: every region under the Tagus is cut to its land
// part, the cut borders still shared (every region assertion holds),
// the others untouched; clip = false keeps them whole. -v logs each
// municipality's land share.
func TestLandClip(t *testing.T) {
	land := readArea(t, "testdata/areas/aml-land.toml")
	src, err := os.ReadFile("testdata/areas/aml-land.toml")
	if err != nil {
		t.Fatal(err)
	}
	whole, err := maplang.ReadWith([]byte(strings.Replace(string(src), `id = "name"`, "id = \"name\"\nclip = false", 1)),
		style.FSLookup(os.DirFS(filepath.Dir("testdata/areas/aml-land.toml"))))
	if err != nil {
		t.Fatal(err)
	}
	cut := map[string]bool{}
	for _, a := range land.Scene.Areas {
		if !a.Region || len(a.Members) > 0 || a.SectorOf != "" {
			continue
		}
		w := whole.Scene.Area(a.ID)
		share := geoArea(a.GeoRings) / geoArea(w.GeoRings)
		t.Logf("%-22s land share %.3f", a.ID, share)
		if share > 1+1e-9 || share < 0.3 {
			t.Errorf("%s: land share %.3f", a.ID, share)
		}
		if share < 1-1e-6 {
			cut[a.ID] = true
		}
	}
	for _, id := range []string{"Lisboa", "Almada", "Seixal", "Barreiro", "Moita", "Montijo", "Alcochete", "Vila Franca de Xira"} {
		if !cut[id] {
			t.Errorf("%s not cut by the Tagus", id)
		}
	}
	for _, id := range []string{"Sintra", "Mafra", "Sesimbra", "Palmela"} {
		if cut[id] {
			t.Errorf("%s cut, but the Tagus does not reach it", id)
		}
	}
	d, err := maplang.DrawMapContext(context.Background(), land, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Problems {
		if p.Severity == check.Error {
			t.Errorf("%s", p)
		}
	}
	for _, o := range check.AssertList(d.Scene, check.Options{Unplaced: d.Solve.Unplaced}, d.Scene.Assertions) {
		if !o.OK {
			t.Errorf("%s fails: %v", o.Source, o.Problems)
		}
	}
	// written: the land part, marked clip = false, read back the same
	out := maplang.Write(land)
	back, err := maplang.Read(out)
	if err != nil {
		t.Fatal(err)
	}
	if a, b := back.Scene.Area("Lisboa"), land.Scene.Area("Lisboa"); math.Abs(geoArea(a.GeoRings)-geoArea(b.GeoRings)) > 1e-12 {
		t.Errorf("Lisboa written and read: %v against %v", geoArea(a.GeoRings), geoArea(b.GeoRings))
	}
	if again := string(maplang.Write(back)); again != string(out) {
		a, b := strings.Split(string(out), "\n"), strings.Split(again, "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Errorf("written twice differs at line %d: %q | %q", i+1, a[i], b[i])
				break
			}
		}
	}
}

// Inline regions in plane coordinates: the water cuts the one that
// reaches into it, clip = false keeps the other whole.
func TestLandClipPlane(t *testing.T) {
	src := `[map]
projection = "plane"
layout = "geographic"

[water.pond]
ring = [[4, 4], [12, 4], [12, 12], [4, 12]]

[area.a]
kind = "region"
ring = [[0, 0], [6, 0], [6, 6], [0, 6]]

[area.b]
kind = "region"
clip = false
ring = [[6, 0], [12, 0], [12, 6], [6, 6]]
`
	m, err := maplang.Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if a := geoArea(m.Scene.Area("a").GeoRings); math.Abs(a-32) > 1e-9 {
		t.Errorf("a: area %v, want 36 less the 2 × 2 corner in the pond = 32", a)
	}
	if b := geoArea(m.Scene.Area("b").GeoRings); math.Abs(b-36) > 1e-9 {
		t.Errorf("b (clip = false): area %v, want 36", b)
	}
	if !strings.Contains(string(maplang.Write(m)), "clip = false") {
		t.Errorf("clip = false not written")
	}
}

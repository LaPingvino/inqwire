package maplang_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/svg"
)

func readBoxes(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile("testdata/aml-boxes.toml")
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// The coverage diagram with boxes: no station dots, every box inside
// the canvas and clear of the others, its text inside it, and the
// containment it asserts holds.
func TestBoxesDiagram(t *testing.T) {
	d := drawGuide(t, readBoxes(t))
	for _, p := range d.Problems {
		t.Errorf("%s", p)
	}
	if len(d.Scene.Nodes) != 0 {
		t.Errorf("%d station dots", len(d.Scene.Nodes))
	}
	var boxes int
	for i, g := range d.Scene.Groups {
		if g.Kind != "box" {
			continue
		}
		boxes++
		if !d.Scene.Canvas.ContainsRect(g.Bounds) {
			t.Errorf("box %s at %v runs off the canvas", g.ID, g.Bounds)
		}
		if !g.Bounds.ContainsRect(g.Body.Box) || !g.Bounds.ContainsRect(g.Label.Box) {
			t.Errorf("box %s: text outside", g.ID)
		}
		for _, o := range d.Scene.Groups[i+1:] {
			if o.Kind == "box" && o.Bounds.Overlap(g.Bounds) > 0 {
				t.Errorf("boxes %s and %s overlap", g.ID, o.ID)
			}
		}
	}
	if boxes != 5 {
		t.Errorf("%d boxes", boxes)
	}
	out := string(svg.Bytes(d.Scene, svg.Options{}))
	for _, want := range []string{">Barreiro<", ">Área 4<", ">18 municipalities · one navegante pass for every operator<", ">Carris Metropolitana operating areas<"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in the drawing", want)
		}
	}
}

// in: fails when the item is in another box, or not there at all.
func TestInAssertion(t *testing.T) {
	src := readBoxes(t)
	for _, c := range []struct{ from, to, subject, code string }{
		{`"in:Barreiro:Área 4"`, `"in:Barreiro:Área 1"`, "in:Barreiro:Área 1", check.CodeAssertFailed},
		{`"in:Cascais:Área 1"`, `"in:Cacilhas:Área 1"`, "in:Cacilhas:Área 1", check.CodeAssertInvalid},
		{`"in:Lisboa:Lisboa"`, `"in:Lisboa:Área 9"`, "in:Lisboa:Área 9", check.CodeAssertInvalid},
		{`assert = ["in:Setúbal"]`, `assert = ["in:Sintra"]`, "in:Sintra:area4", check.CodeAssertFailed},
	} {
		d := drawGuide(t, replaced(t, src, c.from, c.to))
		found := false
		for _, p := range d.Problems {
			found = found || (p.Subject == c.subject && p.Code == c.code)
		}
		if !found {
			t.Errorf("%s: no %s; %v", c.subject, c.code, d.Problems)
		}
	}
	// A station inside an area: Pragal on the land, not in the Tagus.
	mts := guideMap(t, "mts")
	d := drawGuide(t, replaced(t, mts, `assert = ["legend",`, `assert = ["in:Cacilhas:Rio Tejo", "legend",`))
	if len(problemsOf(d, check.CodeAssertFailed)) != 1 {
		t.Errorf("in:Cacilhas:Rio Tejo: %v", problemsOf(d, check.CodeAssertFailed))
	}
}

func TestBoxesRoundTrip(t *testing.T) {
	m1, err := maplang.Read([]byte(readBoxes(t)))
	if err != nil {
		t.Fatal(err)
	}
	out := maplang.Write(m1)
	m2, err := maplang.Read(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !reflect.DeepEqual(m1, m2) {
		t.Errorf("the map changed in a round trip:\n%s", out)
	}
}

// A note on the map (the Andante fare-zone boundary he could not carry)
// and a footnote under the legend.
func TestNotes(t *testing.T) {
	src := guideMap(t, "cp-porto")
	src = replaced(t, src, "[map]\n", "[map]\nnotes = [\"Marco line continues as the Douro line to Régua\"]\n")
	src += "\n[note.andante]\ntext = \"Andante boundary\"\nat = [-8.47, 41.20]\n"
	d := drawGuide(t, src)
	for _, p := range d.Problems {
		if p.Severity == check.Error {
			t.Errorf("%s", p)
		}
	}
	n := d.Scene.Area("andante")
	if n == nil || n.Label == nil || !n.Label.Placed || n.Anchor == nil {
		t.Fatal("note not placed")
	}
	if d := n.Label.Box.DistToPoint(*n.Anchor); d > 20 {
		t.Errorf("note %.1f pt from its place", d)
	}
	out := string(svg.Bytes(d.Scene, svg.Options{}))
	if !strings.Contains(out, ">Andante boundary<") || !strings.Contains(out, ">Marco line continues as the Douro line to Régua<") {
		t.Error("note or footnote not drawn")
	}
	m, err := maplang.Read([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if m2, err := maplang.Read(maplang.Write(m)); err != nil || !reflect.DeepEqual(m.Scene, m2.Scene) {
		t.Errorf("notes do not round-trip (%v)", err)
	}
}

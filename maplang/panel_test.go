package maplang_test

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
)

const figureFixture = "testdata/areas/aml-figure.toml"

// The AML zone map as a figure: Lisboa enlarged in a free part of the
// map (the sea), linked to it, and Arrábida's sectors enlarged below
// it. One sheet: the figure prints at its target, both
// panels inside it, the inset over no land, no station and no name of
// the main drawing; one type for all three drawings.
func TestFigure(t *testing.T) {
	m := readArea(t, figureFixture)
	if len(m.Panels) != 2 {
		t.Fatalf("panels: %d", len(m.Panels))
	}
	d, err := maplang.DrawMapContext(context.Background(), m, maplang.Options{Target: scene.Target{Width: 520, Height: 620, Class: scene.Page}})
	if err != nil {
		t.Fatal(err)
	}
	f := d.Scene.Figure
	if f == nil || len(f.Panels) != 2 {
		t.Fatalf("no figure: %+v", f)
	}
	w, h := d.Scene.PrintSize()
	if w > 520+0.5 || h > 620+0.5 {
		t.Errorf("the figure prints %.1f × %.1f, over its 520 × 620 target", w, h)
	}
	inset, beside := d.Scene.Panel("lisboa"), d.Scene.Panel("arrabida")
	if inset == nil || !inset.Inside || inset.Outline.Empty() || len(inset.Leader) != 2 {
		t.Errorf("the inset: %+v", inset)
	}
	if beside == nil || beside.Inside || beside.Box.Min.Y < d.Scene.Canvas.Max.Y || beside.Outline.Empty() {
		t.Errorf("the panel beside: %+v (main canvas %v)", beside, d.Scene.Canvas)
	}
	for _, p := range f.Panels {
		if !f.Canvas.ContainsRect(p.Box) || !p.Caption.Empty() && !f.Canvas.ContainsRect(p.Caption) {
			t.Errorf("panel %s at %v, outside the figure %v", p.ID, p.Box, f.Canvas)
		}
		if p.Caption.Empty() {
			t.Errorf("panel %s has no caption", p.ID)
		}
		if k := p.Scale(); math.Abs(k-1) > 1e-6 {
			t.Errorf("panel %s is scaled %v in its box: drawn for it, it is not", p.ID, k)
		}
	}
	// the inset covers no land, station or name of the main drawing
	for _, pr := range d.Problems {
		if pr.Code == check.CodePanelCovers {
			t.Errorf("%s", pr)
		}
	}
	for _, a := range d.Scene.Areas {
		if a.Region && a.In == "" && len(a.Rings) > 0 && a.Bounds().Intersect(inset.Box).Area() > 0 {
			for _, r := range a.Rings {
				if r.CoverOf(inset.Box, 8) > 0.01 {
					t.Errorf("the inset covers %s", a.ID)
				}
			}
		}
	}
	// one type
	fonts := map[float64]bool{d.Scene.Default.FontSize: true}
	for _, p := range f.Panels {
		fonts[p.Scene.Default.FontSize] = true
		if p.Scene.FitReport == nil {
			t.Errorf("panel %s not fitted", p.ID)
		}
	}
	if len(fonts) != 1 {
		t.Errorf("the drawings print at %v", fonts)
	}
	// the main drawing leaves Arrábida's sectors to the inset, which
	// holds their assertion
	for _, a := range d.Scene.Areas {
		if a.SectorOf == "arrabida" {
			t.Errorf("sector %s drawn on the main map too", a.ID)
		}
	}
	n := 0
	for _, a := range beside.Scene.Areas {
		if a.SectorOf == "arrabida" {
			n++
		}
	}
	if n != 3 {
		t.Errorf("the Arrábida panel draws %d sectors, want 3", n)
	}
	held := false
	for _, a := range beside.Scene.Assertions {
		held = held || a.Source == "sectors-tile:arrabida"
	}
	if !held {
		t.Errorf("the Arrábida panel does not hold sectors-tile:arrabida: %v", beside.Scene.Assertions)
	}
	for _, pr := range d.Problems {
		if pr.Severity == check.Error {
			t.Errorf("%s", pr)
		}
	}
	// SVG: the panels' ids are their own
	b := string(svg.Bytes(d.Scene, svg.Options{Background: "white"}))
	for _, want := range []string{`id="panel-arrabida"`, `id="panel-lisboa"`, `id="outline-lisboa"`, `id="panel-lisboa-area-lisboa"`, `clip-path="url(#panel-arrabida-canvas)"`} {
		if !strings.Contains(b, want) {
			t.Errorf("the SVG has no %s", want)
		}
	}
	if strings.Count(b, `id="canvas"`) != 1 {
		t.Errorf("the SVG defines the canvas clip %d times", strings.Count(b, `id="canvas"`))
	}
}

// A map with panels writes them back, and reads to the same panels.
func TestFigureRoundTrip(t *testing.T) {
	m := readArea(t, figureFixture)
	src := maplang.Write(m)
	if !strings.Contains(string(src), "[panel.arrabida]") || !strings.Contains(string(src), `place = "below"`) {
		t.Fatalf("panels not written:\n%s", src)
	}
	m2, err := maplang.Read(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(m2.Panels) != 2 || m2.Panels[0].Of != "lisboa" || m2.Panels[1].Size != 0.3 {
		t.Errorf("read back: %+v %+v", m2.Panels[0], m2.Panels[1])
	}
	if string(maplang.Write(m2)) != string(src) {
		t.Errorf("written twice differs")
	}
}

// Panels name what exists.
func TestPanelErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"[panel.x]\ntitle = \"x\"\n", "a panel shows something"},
		{"[panel.x]\nof = \"nowhere\"\n", "no area or group nowhere"},
		{"[panel.x]\nareas = [\"nowhere\"]\n", "no area, group or sector nowhere"},
		{"[panel.x]\nareas = [\"a\"]\nplace = \"inside\"\n", `wants "auto"`},
		{"[panel.x]\nareas = [\"a\"]\nsize = 0.9\n", "under 0.8"},
	} {
		src := "[area.a]\nkind = \"region\"\nring = [[0, 0], [1, 0], [1, 1]]\n" + c.src
		if _, err := maplang.Read([]byte(src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.src, err, c.want)
		}
	}
}

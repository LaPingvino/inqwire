package inqwire_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// Paint moves nothing (docs/STYLES.md): for every paint property, every
// fixture drawn with the property changed lays out exactly as without
// it, at the fixture's own size and fitted to a pocket frame: every
// node, route, group, area, label box, leader and the legend in the same
// place to the last bit, the same names left out. The properties come
// from style.Props, so a new paint property is tested without being
// listed here, and a paint property that starts to move things fails.

// paintValues are changes that would matter if paint were read before
// layout: every line one colour (lines drawn alike share a legend
// entry), wide outlines, dashes, halos that would need room.
var paintValues = map[style.Type]string{
	style.TColour:  `"#ff00ff"`,
	style.TLength:  `5`,
	style.TNumber:  `2`,
	style.TLengths: `[1, 1]`,
}

func paintSheet(t *testing.T, name string) *style.Sheet {
	t.Helper()
	var p style.Prop
	for _, x := range style.Props {
		if x.Name == name {
			p = x
		}
	}
	v, ok := paintValues[p.Type]
	if !ok {
		t.Fatalf("no test value for paint property %s of type %s: add one to paintValues", name, p.Type)
	}
	if name == "casing" {
		v = `"#00ff00"` // a colour on lines, and on the drawing "every light line"
	}
	sh, err := style.Parse([]byte(fmt.Sprintf("[rule.\"*\"]\n%s = %s\n", name, v)), nil)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// paintFixtures are every real fixture: the maps of the set, the
// synthetic maps, and the DOT diagrams.
func paintFixtures(t *testing.T) []string {
	var out []string
	for _, g := range []string{"maplang/testdata/maps/*.toml", "maplang/testdata/*.toml", "gv/testdata/diagrams/*.dot"} {
		m, err := filepath.Glob(g)
		if err != nil {
			t.Fatal(err)
		}
		sort.Strings(m)
		out = append(out, m...)
	}
	return out
}

// layoutOf is everything a drawing's layout decides, written out
// exactly (floats by their bits' shortest decimal).
func layoutOf(r *inqwire.Result) string {
	var b strings.Builder
	f := func(x float64) string { return strconv.FormatFloat(x, 'g', -1, 64) }
	pt := func(p geom.Point) string { return f(p.X) + "," + f(p.Y) }
	rc := func(r geom.Rect) string { return pt(r.Min) + "/" + pt(r.Max) }
	s := r.Scene
	fmt.Fprintf(&b, "canvas %s scale %s\n", rc(s.Canvas), f(s.Scale))
	for _, n := range s.Nodes {
		fmt.Fprintf(&b, "node %s %s %s %s\n", n.ID, pt(n.Pos), pt(n.Size), n.Shape)
	}
	for _, e := range s.Edges {
		fmt.Fprintf(&b, "edge %s", e.ID)
		for _, p := range e.Route {
			b.WriteString(" " + pt(p))
		}
		b.WriteString("\n")
	}
	for _, g := range s.Groups {
		fmt.Fprintf(&b, "group %s %s\n", g.ID, rc(g.Bounds))
	}
	for _, a := range s.Areas {
		fmt.Fprintf(&b, "area %s", a.ID)
		for _, ring := range a.Rings {
			for _, p := range ring {
				b.WriteString(" " + pt(p))
			}
			b.WriteString(" |")
		}
		b.WriteString("\n")
	}
	for _, l := range s.Labels() {
		fmt.Fprintf(&b, "label %s %v %s %s %v", l.Name(), l.Label.Placed, rc(l.Label.Box), l.Label.Dir, l.Label.Angle)
		for _, p := range l.Label.Leader {
			b.WriteString(" " + pt(p))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "legend %s %d\n", rc(s.Legend.Box), s.Legend.Columns)
	for _, e := range s.LegendEntries() {
		fmt.Fprintf(&b, "entry %s %v\n", e.Text, e.Lines)
	}
	if r.Fit != nil {
		fmt.Fprintf(&b, "fit %v %v font %s\n", r.Fit.Gave, r.Fit.Dropped, f(r.Fit.Font))
	}
	return b.String()
}

func drawFixture(t *testing.T, path string, target scene.Target, sh *style.Sheet) string {
	t.Helper()
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := inqwire.Draw(context.Background(), src, inqwire.Options{DOT: gv.Engine{}, Target: target, Style: sh})
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return layoutOf(r)
}

func firstDiff(a, b string) string {
	al, bl := strings.Split(a, "\n"), strings.Split(b, "\n")
	for i := range al {
		if i >= len(bl) || al[i] != bl[i] {
			other := ""
			if i < len(bl) {
				other = bl[i]
			}
			return fmt.Sprintf("without: %s\n\twith:    %s", al[i], other)
		}
	}
	return "the drawing with it has more lines"
}

// gvMu serialises Graphviz: its WebAssembly module is not safe for
// concurrent layouts.
var gvMu sync.Mutex

// baseline draws a fixture once per target, with no sheet.
type baseline struct {
	once sync.Once
	out  string
}

func drawLocked(t *testing.T, path string, target scene.Target, sh *style.Sheet) string {
	if strings.HasSuffix(path, ".dot") {
		gvMu.Lock()
		defer gvMu.Unlock()
	}
	return drawFixture(t, path, target, sh)
}

// TestPaintMovesNothing draws every fixture at its own size once per
// paint property with that property changed, and fitted to a pocket
// frame once with every paint property changed together, and holds
// each to the drawing without them.
func TestPaintMovesNothing(t *testing.T) {
	props := style.PaintProps()
	if len(props) == 0 {
		t.Fatal("no paint properties")
	}
	var all strings.Builder
	for _, p := range props {
		sh := paintSheet(t, p) // checks a test value exists
		_ = sh
		v := paintValues[propType(p)]
		if p == "casing" {
			v = `"#00ff00"`
		}
		fmt.Fprintf(&all, "%s = %s\n", p, v)
	}
	every, err := style.Parse([]byte("[rule.\"*\"]\n"+all.String()), nil)
	if err != nil {
		t.Fatal(err)
	}
	pocket := scene.Target{Width: 300, Class: scene.Pocket}
	for _, path := range paintFixtures(t) {
		name := filepath.Base(path)
		var own baseline
		for _, p := range props {
			sh := paintSheet(t, p)
			t.Run(name+"/"+p, func(t *testing.T) {
				if testing.Short() && heavy(path) {
					t.Skip("a large map: run without -short")
				}
				t.Parallel()
				own.once.Do(func() { own.out = drawLocked(t, path, scene.Target{}, nil) })
				if got := drawLocked(t, path, scene.Target{}, sh); got != own.out {
					t.Errorf("paint property %s moved the layout:\n\t%s", p, firstDiff(own.out, got))
				}
			})
		}
		t.Run(name+"/pocket-every-paint", func(t *testing.T) {
			if testing.Short() && heavy(path) {
				t.Skip("a large map: run without -short")
			}
			t.Parallel()
			base := drawLocked(t, path, pocket, nil)
			if got := drawLocked(t, path, pocket, every); got != base {
				t.Errorf("paint moved the pocket layout:\n\t%s", firstDiff(base, got))
			}
		})
	}
}

func propType(name string) style.Type {
	for _, p := range style.Props {
		if p.Name == name {
			return p.Type
		}
	}
	return ""
}

// heavy are the fixtures that take seconds to draw.
func heavy(path string) bool {
	for _, h := range []string{"berlin", "helsinki", "norway", "lindau", "toronto", "arch-git", "go-nethttp"} {
		if strings.Contains(path, h) {
			return true
		}
	}
	return false
}

// TestPaintInvisibleToLayout holds, for every paint property and every
// fixture, that the scene the layout reads is exactly the same with the
// property as without it: the sheet's layout phase writes nothing of
// it. Cheap, so it also runs with -short.
func TestPaintInvisibleToLayout(t *testing.T) {
	for _, path := range paintFixtures(t) {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		read := func() *scene.Scene {
			if strings.HasSuffix(path, ".dot") {
				gvMu.Lock()
				defer gvMu.Unlock()
				s, err := gv.Parse(context.Background(), src)
				if err != nil {
					t.Fatal(err)
				}
				return s
			}
			m, err := maplang.Read(src)
			if err != nil {
				t.Fatal(err)
			}
			return m.Scene
		}
		base := read()
		empty, _ := style.Parse(nil, nil)
		empty.Apply(base, style.PhaseLayout, style.Context{})
		for _, p := range style.PaintProps() {
			s := read()
			paintSheet(t, p).Apply(s, style.PhaseLayout, style.Context{})
			if !reflect.DeepEqual(base, s) {
				t.Errorf("%s: paint property %s reaches the layout's input", filepath.Base(path), p)
			}
		}
	}
}

// The comparison is not blind: a layout-shaping change does move
// things on the same fixture.
func TestLayoutShapingMoves(t *testing.T) {
	path := "maplang/testdata/maps/porto.toml"
	base := drawFixture(t, path, scene.Target{}, nil)
	sh, err := style.Parse([]byte("[rule.line]\nline-width = 9\n[rule.station]\nmarker-size = 12\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if drawFixture(t, path, scene.Target{}, sh) == base {
		t.Error("wider lines and larger stations moved nothing: the paint test compares nothing")
	}
}

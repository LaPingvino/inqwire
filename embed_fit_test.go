package inqwire_test

import (
	"bytes"
	"context"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
	"github.com/LaPingvino/inqwire/text"
)

// families records the families a Measurer is asked for.
type families struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (f *families) Measure(s string, font text.Font) text.Extent {
	f.mu.Lock()
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	f.seen[font.Family] = true
	f.mu.Unlock()
	return text.Default.Measure(s, font)
}

const house = "Inter, sans-serif"

// A host's house font is what text prints and measures in when the
// source names none, through every fitting step; a font the source
// names stays.
func TestFamily(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name   string
		src    string
		target scene.Target
		knobs  map[string]float64
	}{
		{"map", smallMap, scene.Target{}, nil},
		// type so large that fitting gives way: every step a fresh read
		// (the legend kept on the map, where it crowds the names)
		{"map fitted", smallMap, scene.Target{Width: 90}, map[string]float64{"size.pocket.font": 16, scene.KnobLegendBand: 0}},
		{"dot", smallDOT, scene.Target{Width: 300}, nil},
	} {
		m := &families{}
		r, err := inqwire.Draw(ctx, []byte(c.src), inqwire.Options{DOT: gv.Engine{}, Measurer: m, Family: house, Target: c.target, Knobs: c.knobs})
		if err != nil {
			t.Fatal(err)
		}
		if c.name == "map fitted" && (r.Fit == nil || len(r.Fit.Gave) == 0) {
			t.Errorf("%s: nothing gave (%+v); the case tests nothing", c.name, r.Fit)
		}
		if !m.seen[house] || len(m.seen) != 1 {
			t.Errorf("%s: measured in %v, want only %q", c.name, m.seen, house)
		}
		out := svg.Bytes(r.Scene, svg.Options{})
		if !bytes.Contains(out, []byte(`font-family="`+house+`"`)) || bytes.Contains(out, []byte("Helvetica")) {
			t.Errorf("%s: the SVG does not print in the house font", c.name)
		}
	}
	r, err := inqwire.Draw(ctx, []byte(`digraph g { a [fontname="Courier"]; a -> b; }`), inqwire.Options{DOT: gv.Engine{}, Family: house})
	if err != nil {
		t.Fatal(err)
	}
	out := string(svg.Bytes(r.Scene, svg.Options{}))
	if !strings.Contains(out, `font-family="Courier"`) || !strings.Contains(out, `font-family="`+house+`"`) {
		t.Errorf("a node's own font was not kept beside the house font:\n%s", out)
	}
}

// unlimited lifts every limit on a diagram's size: no max-font in any
// class, any height.
var unlimited = map[string]float64{"size.pocket.max-font": 0, "size.page.max-font": 0, "size.poster.max-font": 0, scene.KnobTallAspect: 0}

// with is k and one more property.
func with(k map[string]float64, name string, v float64) map[string]float64 {
	out := map[string]float64{name: v}
	for n, x := range k {
		out[n] = x
	}
	return out
}

// A small diagram in a wide target grows no further than fit.grow and
// fit.max-type allow, and says so.
func TestGrowLimit(t *testing.T) {
	ctx := context.Background()
	draw := func(k map[string]float64) *inqwire.Result {
		r, err := inqwire.Draw(ctx, []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 800}, Knobs: k})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// By default the type grows to the class's max-font, no further.
	def := draw(nil)
	if def.Fit.Held != "max-type" || math.Abs(def.Fit.Font-12) > 1e-9 {
		t.Errorf("default: %+v, want type held at the page class's 12 pt", def.Fit)
	}
	free := draw(unlimited)
	if free.Fit.Scale <= 1.5 || free.Fit.Held != "" {
		t.Fatalf("unlimited: %+v; the case tests nothing", free.Fit)
	}
	if math.Abs(free.Fit.PrintWidth-800) > 0.01 {
		t.Errorf("unlimited: prints %v wide, want the target's 800", free.Fit.PrintWidth)
	}
	g := draw(with(unlimited, scene.KnobGrow, 1))
	if g.Fit.Scale != 1 || g.Fit.Held != "grow" || g.Fit.PrintWidth >= 800 || !strings.Contains(g.Fit.String(), "grow limit") {
		t.Errorf("grow 1: %+v", g.Fit)
	}
	mt := draw(with(unlimited, scene.KnobMaxType, 16))
	if math.Abs(mt.Fit.Font-16) > 1e-9 || mt.Fit.Held != "max-type" || math.Abs(mt.Size.Font-16) > 1e-9 {
		t.Errorf("max-type 16: fit %+v, size %+v", mt.Fit, mt.Size)
	}
	// A map's type is no larger than max-type either.
	r, err := inqwire.Draw(ctx, []byte(smallMap), inqwire.Options{Target: scene.Target{Width: 800}, Knobs: map[string]float64{scene.KnobMaxType: 7}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fit.Font != 7 {
		t.Errorf("map, max-type 7: type %v", r.Fit.Font)
	}
}

var rootSize = regexp.MustCompile(`<svg[^>]* width="([0-9.]+)" height="([0-9.]+)" viewBox="([-0-9.]+) ([-0-9.]+) ([0-9.]+) ([0-9.]+)"`)

func root(t *testing.T, b []byte) (w, h, vw, vh float64) {
	t.Helper()
	m := rootSize.FindSubmatch(b)
	if m == nil {
		t.Fatalf("no root size in %.200s", b)
	}
	f := func(i int) float64 { v, _ := strconv.ParseFloat(string(m[i]), 64); return v }
	return f(1), f(2), f(5), f(6)
}

// The size printed is the SVG's, margin included, within the target;
// a margin of 0 is none.
func TestPrintSize(t *testing.T) {
	ctx := context.Background()
	for _, margin := range []float64{-1, 0, 10} {
		k := unlimited
		if margin >= 0 {
			k = with(unlimited, scene.KnobMargin, margin)
		}
		r, err := inqwire.Draw(ctx, []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 300, Height: 120}, Knobs: k})
		if err != nil {
			t.Fatal(err)
		}
		w, h, vw, vh := root(t, svg.Bytes(r.Scene, svg.Options{}))
		if math.Abs(w-r.Size.PrintWidth) > 0.01 || math.Abs(h-r.Size.PrintHeight) > 0.01 ||
			r.Fit.PrintWidth != r.Size.PrintWidth || r.Fit.PrintHeight != r.Size.PrintHeight {
			t.Errorf("margin %v: SVG %v × %v, size %+v, fit %+v", margin, w, h, r.Size, r.Fit)
		}
		if r.Size.PrintWidth > 300.01 || r.Size.PrintHeight > 120.01 {
			t.Errorf("margin %v: prints %v × %v, past the 300 × 120 target", margin, r.Size.PrintWidth, r.Size.PrintHeight)
		}
		if math.Abs(r.Size.PrintHeight-120) > 0.01 && math.Abs(r.Size.PrintWidth-300) > 0.01 {
			t.Errorf("margin %v: prints %v × %v, filling neither side", margin, r.Size.PrintWidth, r.Size.PrintHeight)
		}
		b := r.Scene.Bounds().Union(r.Scene.Canvas)
		if margin == 0 && (math.Abs(vw-b.W()) > 0.01 || math.Abs(vh-b.H()) > 0.01) {
			t.Errorf("margin 0: viewBox %v × %v, the drawing %v × %v", vw, vh, b.W(), b.H())
		}
	}
	// A map prints its canvas: the target.
	r, err := inqwire.Draw(ctx, []byte(smallMap), inqwire.Options{Target: scene.Target{Width: 300}})
	if err != nil {
		t.Fatal(err)
	}
	if w, _, _, _ := root(t, svg.Bytes(r.Scene, svg.Options{})); w != 300 || r.Size.PrintWidth != 300 {
		t.Errorf("map: SVG %v wide, prints %v, want 300", w, r.Size.PrintWidth)
	}
}

// A host that shrinks the drawing afterwards records it; the report and
// the problems then speak of the drawing as printed.
func TestScaleBy(t *testing.T) {
	r, err := inqwire.Draw(context.Background(), []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 300}, Knobs: unlimited})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Fit.Fits {
		t.Fatalf("does not fit before: %+v", r.Fit)
	}
	font, scale := r.Fit.Font, r.Fit.Scale
	k := r.ShrinkTo(150, 0)
	if k >= 1 || math.Abs(r.Size.PrintWidth-150) > 0.01 || math.Abs(r.Fit.HostScale-k) > 1e-12 {
		t.Fatalf("shrunk %v: size %+v, fit %+v", k, r.Size, r.Fit)
	}
	if math.Abs(r.Fit.Font-font*k) > 1e-9 || math.Abs(r.Fit.Scale-scale*k) > 1e-9 || r.Scene.Scale != r.Fit.Scale {
		t.Errorf("shrunk %v: fit %+v (type was %v, scale %v)", k, r.Fit, font, scale)
	}
	w, _, _, _ := root(t, svg.Bytes(r.Scene, svg.Options{}))
	if math.Abs(w-150) > 0.01 {
		t.Errorf("the SVG prints %v wide after ShrinkTo(150)", w)
	}
	if r.ShrinkTo(500, 0) != 1 {
		t.Error("ShrinkTo grew the drawing")
	}
	r.ScaleBy(0.2)
	codes := map[string]int{}
	for _, p := range r.Problems {
		codes[p.Code]++
	}
	if r.Fit.Fits || codes["fit_floor"] != 1 || codes["text_too_small"] != 1 || codes["fit"] != 1 || !strings.Contains(r.Fit.String(), "the host scaled it by") ||
		strings.Contains(r.Fit.String(), "nothing had to give;") {
		t.Errorf("under the floor: fit %+v, problems %v", r.Fit, codes)
	}
}

// A drawing made at its own size and shrunk by the host is judged
// against the floor of the size class it then prints at.
func TestScaleByWithoutTarget(t *testing.T) {
	r, err := inqwire.Draw(context.Background(), []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fit != nil {
		t.Fatalf("a fit without a target: %v", r.Fit)
	}
	r.ScaleBy(0.3)
	codes := map[string]int{}
	for _, p := range r.Problems {
		codes[p.Code]++
	}
	if r.Fit == nil || r.Fit.Class != scene.Pocket || r.Fit.HostScale != 0.3 || math.Abs(r.Fit.Font-14*0.3) > 1e-9 || r.Fit.Fits ||
		codes["fit_floor"] != 1 || codes["text_too_small"] != 1 {
		t.Errorf("fit %v, problems %v", r.Fit, codes)
	}
}

// A drawing without a target that already fits its room still gets a fit
// report from ShrinkTo, judged at the class of its printed width.
func TestShrinkToFitsWithoutTarget(t *testing.T) {
	r, err := inqwire.Draw(context.Background(), []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}})
	if err != nil {
		t.Fatal(err)
	}
	if k := r.ShrinkTo(1e6, 1e6); k != 1 {
		t.Fatalf("shrank by %v in a huge room", k)
	}
	if r.Fit == nil || r.Fit.HostScale != 1 || math.Abs(r.Fit.Font-14) > 1e-9 || !r.Fit.Fits {
		t.Errorf("fit %v", r.Fit)
	}
}

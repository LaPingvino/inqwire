package inqwire_test

import (
	"context"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
)

// errorCount counts a result's errors.
func errorCount(r *inqwire.Result) int {
	n := 0
	for _, p := range r.Problems {
		if p.Severity == check.Error {
			n++
		}
	}
	return n
}

// The first user's MTS in a 306 pt column with a height cap: at 220 pt
// it drew 176 × 220 with 6 errors, at 210 pt it collapsed to 101 × 126
// (a band refused at a narrow width took the legend onto the stations)
// with 60. Now the narrowing never goes below the width at which the
// map without its band meets the cap, and a frame of the column's width
// and the cap is drawn when nothing narrower fits or what fits has
// errors: the printed height meets the cap and the errors do not jump.
func TestCapNoCliff(t *testing.T) {
	if testing.Short() {
		t.Skip("draws each map at many caps")
	}
	give := []scene.GiveStep{scene.GiveMinorLabels, scene.GiveDetail, scene.GiveSpacing, scene.GiveType}
	caps := map[string][]float64{"mts": {300, 290, 280, 270, 260, 250, 240, 230, 220, 210, 200, 190, 180},
		"interurban": {300, 240, 180}, "porto": {300, 240, 180}}
	for _, name := range []string{"mts", "interurban", "porto"} {
		src, err := os.ReadFile("maplang/testdata/maps/" + name + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		last := -1
		for _, c := range caps[name] {
			opt := inqwire.Options{Target: scene.Target{Width: 306, Height: c, Class: scene.Pocket}, Fit: inqwire.FitWidth,
				Give: give, Knobs: map[string]float64{scene.KnobMinType: 7}}
			r, err := inqwire.Draw(context.Background(), src, opt)
			if err != nil {
				t.Fatal(err)
			}
			h := r.Size.PrintHeight
			if h > c+0.01 || h < c-math.Max(2, c*0.01)*3 {
				t.Errorf("%s, cap %v: prints %.2f × %.2f (%v)", name, c, r.Size.PrintWidth, h, r.Fit)
			}
			if r.Fit.Font < 7-1e-9 {
				t.Errorf("%s, cap %v: type %.2f under the floor (%v)", name, c, r.Fit.Font, r.Fit)
			}
			if r.Fit.FreeHeight <= c || !strings.Contains(r.Fit.String(), " pt tall at ") {
				t.Errorf("%s, cap %v: the report does not say the height it had free: %v", name, c, r.Fit)
			}
			e := errorCount(r)
			if name == "mts" && e > 3 {
				t.Errorf("mts, cap %v: %d errors (%v)", c, e, r.Fit)
			}
			if last >= 0 && e > last+6 {
				t.Errorf("%s, cap %v: errors jump %d → %d (%v)", name, c, last, e, r.Fit)
			}
			last = e
		}
	}
}

// The first user's MTS with min-type 12: giving minor-labels left the
// same names without a place as nothing given, so it was undone,
// though it drew with fewer errors (no names clipped or overlapping).
// The give pass keeps the attempt with the fewest errors first.
func TestGiveKeepsFewerErrors(t *testing.T) {
	src, err := os.ReadFile("maplang/testdata/maps/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	give := []scene.GiveStep{scene.GiveMinorLabels, scene.GiveDetail, scene.GiveSpacing, scene.GiveType}
	opt := inqwire.Options{Target: scene.Target{Width: 306, Class: scene.Pocket}, Give: give,
		Knobs: map[string]float64{scene.KnobMinType: 12}}
	r, err := inqwire.Draw(context.Background(), src, opt)
	if err != nil {
		t.Fatal(err)
	}
	none := opt
	none.Give = []scene.GiveStep{}
	r0, err := inqwire.Draw(context.Background(), src, none)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Fit.Gave) == 0 || errorCount(r) >= errorCount(r0) {
		t.Errorf("kept %v with %d errors; nothing given has %d", r.Fit, errorCount(r), errorCount(r0))
	}
}

// A DOT diagram under a height cap: when the cap holds its scale, the
// report says so and the height it had free; Ask takes a Prior drawn
// under a cap that did not bind when asked under another that does not
// either, and answers as without it.
func TestDOTCapReport(t *testing.T) {
	src, err := os.ReadFile("gv/testdata/diagrams/tcp-states.dot")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	opt := func(h float64) inqwire.Options {
		// wide enough for its class's type: no reflow reads the cap
		return inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 600, Height: h, Class: scene.Pocket}, Fit: inqwire.FitWidth}
	}
	free, err := inqwire.Draw(ctx, src, opt(3000))
	if err != nil {
		t.Fatal(err)
	}
	if f := free.Fit; f.FreeHeight != 0 || strings.Contains(f.String(), "bound") || f.Reflow != "" {
		t.Errorf("a cap that does not bind: %v", f)
	}
	c := math.Floor(free.Size.PrintHeight * 0.9)
	bound, err := inqwire.Draw(ctx, src, opt(c))
	if err != nil {
		t.Fatal(err)
	}
	if f := bound.Fit; math.Abs(f.FreeHeight-free.Size.PrintHeight) > 0.01 || bound.Size.PrintHeight > c+0.01 || !strings.Contains(f.String(), "(the cap bound it: ") {
		t.Errorf("a binding cap of %v: %v, prints %v (free %v)", c, f, bound.Size, free.Size)
	}
	cold, err := inqwire.Ask(ctx, src, opt(2500))
	if err != nil {
		t.Fatal(err)
	}
	o := opt(2500)
	o.Ask.Prior = free
	before := inqwire.DOTLayouts()
	warm, err := inqwire.Ask(ctx, src, o)
	if err != nil {
		t.Fatal(err)
	}
	used := inqwire.DOTLayouts() - before
	before = inqwire.DOTLayouts()
	if _, err := inqwire.Ask(ctx, src, opt(2500)); err != nil {
		t.Fatal(err)
	}
	if fresh := inqwire.DOTLayouts() - before; used >= fresh || fmt.Sprint(cold) != fmt.Sprint(warm) {
		t.Errorf("a prior from a cap that did not bind: %d layouts, %d without; %v, %v", used, fresh, warm.Steps, cold.Steps)
	}
	// a prior whose cap bound is not taken
	o.Ask.Prior = bound
	if n, err := inqwire.Ask(ctx, src, o); err != nil || fmt.Sprint(n) != fmt.Sprint(cold) {
		t.Errorf("with a bound prior %v, without %v (%v)", n, cold, err)
	}
}

// porto in a 306 pt column under a 300 pt cap: a 136 pt wide drawing
// whose legend is clear but that leaves names without a place beat the
// frame of the cap with none, by the rule "a legend clear of the map
// first". A narrowed drawing that loses names the frame places is
// compared with it by errors, the unplaced names among them: the frame
// is kept, with no errors.
func TestCapNamesBeforeLegend(t *testing.T) {
	if testing.Short() {
		t.Skip("draws a map at several widths")
	}
	src, err := os.ReadFile("maplang/testdata/maps/porto.toml")
	if err != nil {
		t.Fatal(err)
	}
	give := []scene.GiveStep{scene.GiveMinorLabels, scene.GiveDetail, scene.GiveSpacing, scene.GiveType}
	opt := inqwire.Options{Target: scene.Target{Width: 306, Height: 300, Class: scene.Pocket}, Fit: inqwire.FitWidth,
		Give: give, Knobs: map[string]float64{scene.KnobMinType: 7}}
	r, err := inqwire.Draw(context.Background(), src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Fit.Framed || errorCount(r) != 0 || len(r.Fit.Unplaced) != 0 {
		t.Errorf("porto at a 300 pt cap: %d errors, framed %v (%v)", errorCount(r), r.Fit.Framed, r.Fit)
	}
}

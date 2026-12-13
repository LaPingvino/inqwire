package inqwire_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// Asked first, a diagram says the frame it needs with nothing given and
// after each give step; drawn in that frame, it fits so.
func TestAskDOT(t *testing.T) {
	src, err := os.ReadFile("gv/testdata/diagrams/tcp-states.dot")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pocket := scene.Target{Width: 300, Class: scene.Pocket}
	n, err := inqwire.Ask(ctx, src, inqwire.Options{DOT: gv.Engine{}, Target: pocket})
	if err != nil {
		t.Fatal(err)
	}
	if n.Class != scene.Pocket || n.Font != 7 || n.MinType != 5.5 || len(n.Steps) < 2 {
		t.Fatalf("needs %+v", n)
	}
	first, last := n.Steps[0], n.Steps[len(n.Steps)-1]
	if len(first.Gave) != 0 || !first.Found || first.Font != 7 || last.Font != 5.5 || last.Gave[len(last.Gave)-1] != scene.GiveType {
		t.Errorf("steps %v", n.Steps)
	}
	for i := 1; i < len(n.Steps); i++ {
		if n.Steps[i].Width > n.Steps[i-1].Width+1e-9 {
			t.Errorf("step %d needs more than the one before: %v", i, n.Steps)
		}
	}
	// Drawn in the frame each asks, it prints at the type the need says.
	for _, x := range []inqwire.Need{first, last} {
		r, err := inqwire.Draw(ctx, src, inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: x.Width, Height: x.Height, Class: scene.Pocket}})
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(r.Fit.Font-x.Font) > 0.05 || !r.Fit.Fits || r.Fit.PrintWidth > x.Width+0.01 {
			t.Errorf("drawn in %v: %v", x, r.Fit)
		}
	}
}

// A map is drawn at a range of widths: the smallest at which it fits
// with nothing given is a frame it fits in so.
func TestAskMap(t *testing.T) {
	ctx := context.Background()
	n, err := inqwire.Ask(ctx, []byte(smallMap), inqwire.Options{Target: scene.Target{Width: 300}})
	if err != nil {
		t.Fatal(err)
	}
	if n.Format != inqwire.Map || n.Class != scene.Pocket || len(n.Steps) == 0 || !n.Steps[0].Found || n.Steps[0].Width >= 300 {
		t.Fatalf("needs %+v", n)
	}
	x := n.Steps[0]
	r, err := inqwire.Draw(ctx, []byte(smallMap), inqwire.Options{Target: scene.Target{Width: x.Width, Class: scene.Pocket}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Fit.Fits || len(r.Fit.Gave) != 0 || r.Size.PrintWidth != x.Width {
		t.Errorf("drawn in %v: %v", x, r.Fit)
	}
}

// The first user's guide map in a 306 pt pocket column with min-type 7
// (his InQuire probe): min-type is a hard floor for every label,
// sublabels included, so no text prints under it, and Ask agrees with
// Draw: a frame Draw fits with nothing given is never smaller than what
// Ask says the map needs with nothing given.
func TestAskAgreesWithDrawMTS(t *testing.T) {
	ctx := context.Background()
	src, err := os.ReadFile("maplang/testdata/maps/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	opt := inqwire.Options{Target: scene.Target{Width: 306, Class: scene.Pocket}, Knobs: map[string]float64{scene.KnobMinType: 7}}
	r, err := inqwire.Draw(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r.Fit == nil {
		t.Fatal("no fit report")
	}
	if r.Fit.Smallest < 7-1e-9 {
		t.Errorf("smallest text %v pt under the 7 pt floor: %v", r.Fit.Smallest, r.Fit)
	}
	for _, p := range r.Problems {
		if p.Code == check.CodeTextTooSmall {
			t.Errorf("%s %s", p.Code, p.Message)
		}
	}
	// The same floor written in the map.
	written := strings.Replace(string(src), "[map]\n", "[map]\nmin-type = 7\n", 1)
	rw, err := inqwire.Draw(ctx, []byte(written), inqwire.Options{Target: opt.Target})
	if err != nil {
		t.Fatal(err)
	}
	if rw.Fit == nil || rw.Fit.MinType != 7 || rw.Fit.Smallest < 7-1e-9 {
		t.Errorf("[map] min-type = 7: %v", rw.Fit)
	}
	n, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Steps) == 0 || len(n.Steps[0].Gave) != 0 {
		t.Fatalf("needs %+v", n)
	}
	t.Logf("draw: %v; ask: %v", r.Fit, n.Steps)
	if x := n.Steps[0]; len(r.Fit.Gave) == 0 && r.Fit.Fits && (!x.Found || x.Width > r.Size.PrintWidth+1e-9) {
		t.Errorf("Draw fits %v × %v pt with nothing given; Ask needs %v", r.Size.PrintWidth, r.Size.PrintHeight, x)
	}
}

func guideSrc(t *testing.T, name string) []byte {
	t.Helper()
	src, err := os.ReadFile("maplang/testdata/maps/" + name + ".toml")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func pocketGuide(t *testing.T) *style.Sheet {
	t.Helper()
	sh, err := style.Resolve("pocket-guide", nil)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// Each give step's need depends only on whether the map fits having
// given that step's prefix of the give order: Ask with a shorter order
// answers what a longer one answers first (Give = {} the nothing-given
// need), and a frame of each need's width is one Draw fits in having
// given no more, at the need's size and type.
func TestAskPrefixAgrees(t *testing.T) {
	ctx := context.Background()
	maps := []string{"interurban", "mts"}
	if testing.Short() {
		maps = maps[:1]
	}
	for _, name := range maps {
		t.Run(name, func(t *testing.T) {
			src := guideSrc(t, name)
			opt := inqwire.Options{Target: scene.Target{Width: 252, Class: scene.Pocket}, Style: pocketGuide(t)}
			full, err := inqwire.Ask(ctx, src, opt)
			if err != nil {
				t.Fatal(err)
			}
			give := pocketGuide(t).Fit.Give
			for k := 0; k <= len(give); k++ {
				o := opt
				o.Give = append([]scene.GiveStep{}, give[:k]...)
				n, err := inqwire.Ask(ctx, src, o)
				if err != nil {
					t.Fatal(err)
				}
				var want []inqwire.Need
				for _, x := range full.Steps {
					if len(x.Gave) <= k {
						want = append(want, x)
					}
				}
				if fmt.Sprint(n.Steps) != fmt.Sprint(want) {
					t.Errorf("give %v: %v; the full order's first: %v", o.Give, n.Steps, want)
				}
			}
			for _, x := range full.Steps {
				if !x.Found {
					continue
				}
				// a map prints as wide as its target
				r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: x.Width, Class: scene.Pocket}, Style: opt.Style})
				if err != nil {
					t.Fatal(err)
				}
				f := r.Fit
				if !f.Fits || len(f.Gave) > 0 && !within(f.Gave, x.Gave) || r.Size.PrintWidth != x.Width || r.Size.PrintHeight != x.Height || f.Font != x.Font {
					t.Errorf("drawn in %v: %v", x, f)
				}
			}
		})
	}
}

// within reports whether every step of gave is in allowed.
func within(gave, allowed []scene.GiveStep) bool {
	ok := map[scene.GiveStep]bool{}
	for _, g := range allowed {
		ok[g] = true
	}
	for _, g := range gave {
		if !ok[g] {
			return false
		}
	}
	return true
}

// Ask's answer does not depend on how many widths it draws at once, and
// a prior Draw for the target spares its width without changing the
// answer (even shrunk by the host afterwards); a prior drawn with other
// options is not used.
func TestAskWorkersAndPrior(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "interurban")
	opt := inqwire.Options{Target: scene.Target{Width: 252, Class: scene.Pocket}, Style: pocketGuide(t)}
	opt.Ask.Workers = 1
	one, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ask.Workers = 8
	many, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if needsText(one) != needsText(many) {
		t.Errorf("one at a time %v, eight %v", one.Steps, many.Steps)
	}
	r, err := inqwire.Draw(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	r.ShrinkTo(200, 0)
	opt.Ask.Prior = r
	opt.Style = pocketGuide(t) // resolved again, as a host's second call does
	before := inqwire.AskDraws()
	withPrior, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if needsText(withPrior) != needsText(many) {
		t.Errorf("with a prior %v, without %v", withPrior.Steps, many.Steps)
	}
	used := inqwire.AskDraws() - before
	opt.Ask.Prior = nil
	before = inqwire.AskDraws()
	if _, err := inqwire.Ask(ctx, src, opt); err != nil {
		t.Fatal(err)
	}
	if fresh := inqwire.AskDraws() - before; used != fresh-1 {
		t.Errorf("with the prior %d widths drawn, without %d: the prior was not used", used, fresh)
	}
	// A prior of another target is not taken for this one.
	other, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 180, Class: scene.Pocket}, Style: opt.Style})
	if err != nil {
		t.Fatal(err)
	}
	opt.Ask.Prior = other
	if n, err := inqwire.Ask(ctx, src, opt); err != nil || needsText(n) != needsText(many) {
		t.Errorf("with another target's prior %v (%v), without %v", n, err, many.Steps)
	}
}

// Ask stops when its context is done, with the context's error, also
// in the middle of a drawing.
func TestAskCancelled(t *testing.T) {
	src := guideSrc(t, "lisbon-metro")
	opt := inqwire.Options{Target: scene.Target{Width: 252, Class: scene.Pocket}, Style: pocketGuide(t)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := inqwire.Ask(ctx, src, opt); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled before: %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	t0 := time.Now()
	if _, err := inqwire.Ask(ctx, src, opt); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timed out: %v", err)
	}
	if d := time.Since(t0); d > 2*time.Second {
		t.Errorf("took %v to stop", d)
	}
	if _, err := inqwire.Draw(ctx, src, opt); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Draw with a done context: %v", err)
	}
}

// A min-type above the class's type (the first user's MTS at 306 pt,
// min-type 12) is a hard floor the map is laid out at from the start,
// giving way from there; Ask's needs are at that type. The fit note
// and fit_floor say what each count counts: names left out by giving
// way, and names still without a place, the latter named, as many as
// label_unplaced lines.
func TestFloorAboveClassType(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "mts")
	give := []scene.GiveStep{scene.GiveMinorLabels, scene.GiveDetail, scene.GiveSpacing, scene.GiveType}
	opt := inqwire.Options{Target: scene.Target{Width: 306, Class: scene.Pocket}, Give: give, Knobs: map[string]float64{scene.KnobMinType: 12}}
	r, err := inqwire.Draw(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	f := r.Fit
	if f.Font != 12 || f.Smallest < 12-1e-9 || strings.Contains(f.String(), "under the") {
		t.Errorf("fit %v", f)
	}
	var unplaced []string
	floor := ""
	for _, p := range r.Problems {
		switch p.Code {
		case check.CodeLabelUnplaced:
			unplaced = append(unplaced, p.Subject)
		case check.CodeFitFloor:
			floor = p.Message
		}
	}
	if len(unplaced) != len(f.Unplaced) {
		t.Errorf("%d label_unplaced, the fit report says %v", len(unplaced), f.Unplaced)
	}
	count := fmt.Sprintf("%d names find no place", len(unplaced))
	if len(unplaced) == 1 {
		count = "1 name finds no place"
	}
	if len(unplaced) > 0 && !strings.Contains(floor, count) {
		t.Errorf("fit_floor %q for %v", floor, unplaced)
	}
	for _, u := range unplaced {
		if !strings.Contains(floor, u) || !strings.Contains(f.String(), u) {
			t.Errorf("%s not named: %q / %q", u, floor, f)
		}
	}
	if len(f.Dropped) > 0 && !strings.Contains(f.String(), fmt.Sprintf("%d left out by giving way", len(f.Dropped))) {
		t.Errorf("dropped not counted: %v", f)
	}
	opt.Ask.Prior = r
	n, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if n.Font != 12 {
		t.Errorf("Ask's ordinary type %v", n.Font)
	}
	for _, x := range n.Steps {
		if x.Found && x.Font != 12 {
			t.Errorf("need at %v pt type: %v", x.Font, n.Steps)
		}
	}
}

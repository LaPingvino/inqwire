package inqwire_test

import (
	"context"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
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

package inqwire_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// The guide's maps, as a pocket guide draws them (InQuire's nine).
var guideMaps = []string{"mts", "lisbon-metro", "porto", "cp", "interurban", "lisbon-suburban", "aml", "amp", "cp-porto"}

// pocketFrames are column boxes a pocket guide fits maps into: a
// pocket page's column (105 × 148 mm) and narrower and wider ones.
var pocketFrames = []scene.Target{
	{Width: 160, Height: 250, Class: scene.Pocket},
	{Width: 189.64, Height: 294.48, Class: scene.Pocket},
	{Width: 252, Height: 391, Class: scene.Pocket},
}

// No station runs off the canvas in a pocket frame: the schematic keeps
// each station's whole marker (a hub's members spread along it) on the
// canvas, also where the give step spacing has narrowed the margin to
// less than half a grid cell (node_clipped on porto, cp and mts at a
// pocket page's column, InQuire 0.22).
func TestNoNodeClippedInPocketFrames(t *testing.T) {
	sh, err := style.Resolve("pocket-guide", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range guideMaps {
		for _, fr := range pocketFrames {
			t.Run(fmt.Sprintf("%s/%gx%g", name, fr.Width, fr.Height), func(t *testing.T) {
				t.Parallel()
				src, err := os.ReadFile(maps + name + ".toml")
				if err != nil {
					t.Fatal(err)
				}
				r, err := inqwire.Draw(context.Background(), src, inqwire.Options{Target: fr, Style: sh, Fit: inqwire.FitFrame})
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range r.Problems {
					if p.Code == check.CodeNodeClipped {
						t.Errorf("%s: %s", p.Subject, p.Message)
					}
				}
			})
		}
	}
}

// A width fit with a height cap: a map taller than the cap at the
// target's width is drawn narrower, its height still free, so it keeps
// its proportions and its legend band (cp, interurban and cp-porto at
// a pocket page's column, where a frame fit covers stations with the
// legend; cp-porto's legend, wider than the narrowed map, breaks its
// long entry over lines to keep its band); a
// map the cap does not bind draws exactly as a plain width fit.
func TestWidthFitHeightCap(t *testing.T) {
	ctx := context.Background()
	sh := pocketGuide(t)
	col := scene.Target{Width: 189.64, Height: 294.48, Class: scene.Pocket}
	for _, name := range []string{"cp", "interurban", "cp-porto", "porto"} {
		src := guideSrc(t, name)
		r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: col, Style: sh, Fit: inqwire.FitWidth})
		if err != nil {
			t.Fatal(err)
		}
		f := r.Fit
		// porto narrowed leaves names off the ends of its lines; framed
		// in the cap, with its legend still clear, it draws better
		if f == nil || f.MaxHeight != col.Height || (f.Narrowed != col.Width) != (name == "porto" && f.Framed) || r.Size.PrintHeight > col.Height+0.01 ||
			r.Size.PrintWidth > col.Width || f.Class != scene.Pocket || f.HostScale != 0 {
			t.Errorf("%s: %v", name, f)
		}
		if r.Size.PrintHeight < col.Height-col.Height*0.01-2 {
			t.Errorf("%s: %.2f pt tall under a %.2f pt cap: narrowed further than it needs", name, r.Size.PrintHeight, col.Height)
		}
		for _, o := range r.Assertions {
			if o.Source == "legend-clear" && !o.OK {
				t.Errorf("%s: the legend covers what it should not under a cap: %v", name, o.Problems)
			}
		}
		for _, p := range r.Problems {
			// a narrowed width is an arbitrary one: nothing set flush
			// with the edge there may count as past it
			if p.Code == check.CodeLabelClipped || p.Code == check.CodeNodeClipped {
				t.Errorf("%s: %s %s: %s", name, p.Code, p.Subject, p.Message)
			}
		}
		if name == "cp-porto" && r.Scene.Legend.Wrapped == nil {
			t.Errorf("cp-porto: the legend's long entry is not broken")
		}
		if !strings.Contains(f.String(), "at most 294.48 pt tall (narrowed: ") && !strings.Contains(f.String(), "at most 294.48 pt tall (framed: ") {
			t.Errorf("%s: the fit note does not say the cap: %s", name, f)
		}
	}
	// Not binding: a plain width fit.
	src := guideSrc(t, "mts")
	free, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 300, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth})
	if err != nil {
		t.Fatal(err)
	}
	capped, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 300, Height: 1000, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth})
	if err != nil {
		t.Fatal(err)
	}
	if capped.Size != free.Size || fmt.Sprint(capped.Problems) != fmt.Sprint(free.Problems) || capped.Fit.Narrowed != 0 || capped.Fit.MaxHeight != 1000 {
		t.Errorf("a cap that does not bind changed the drawing: %v, free %v", capped.Fit, free.Fit)
	}
	// A DOT diagram is scaled into the cap.
	dsrc, err := os.ReadFile(dots + "tcp-states.dot")
	if err != nil {
		t.Fatal(err)
	}
	d, err := inqwire.Draw(ctx, dsrc, inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 300, Height: 150, Class: scene.Pocket}, Fit: inqwire.FitWidth})
	if err != nil {
		t.Fatal(err)
	}
	if d.Size.PrintHeight > 150.01 || d.Fit.MaxHeight != 150 || d.Fit.Height != d.Size.PrintHeight {
		t.Errorf("DOT under a cap: %v", d.Fit)
	}
}

// Ask knows the cap: with a width fit and a height, the target's own
// width is drawn capped as Draw caps it (the other widths free: capped,
// each wider one would narrow back to the same drawing), so the need it
// says is a frame the map fits in; a Prior drawn with the cap is taken,
// one drawn without it is not.
func TestAskWidthFitHeightCap(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "interurban")
	opt := inqwire.Options{Target: scene.Target{Width: 189.64, Height: 294.48, Class: scene.Pocket}, Style: pocketGuide(t), Fit: inqwire.FitWidth}
	n, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	first := n.Steps[0]
	if !first.Found || first.Height > opt.Target.Height+0.01 {
		t.Fatalf("needs %v under a %.2f pt cap", n.Steps, opt.Target.Height)
	}
	r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: first.Width, Height: opt.Target.Height, Class: scene.Pocket},
		Style: opt.Style, Fit: inqwire.FitWidth})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Fit.Fits || len(r.Fit.Gave) != 0 || r.Size.PrintHeight > opt.Target.Height+0.01 {
		t.Errorf("drawn in what it needs (%v): %v", first, r.Fit)
	}
	prior, err := inqwire.Draw(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ask.Prior = prior
	before := inqwire.AskDraws()
	with, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	used := inqwire.AskDraws() - before
	if fmt.Sprint(with) != fmt.Sprint(n) {
		t.Errorf("with the prior %v, without %v", with.Steps, n.Steps)
	}
	free := opt
	free.Target.Height = 0
	uncapped, err := inqwire.Draw(ctx, src, free)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ask.Prior = uncapped
	before = inqwire.AskDraws()
	if _, err := inqwire.Ask(ctx, src, opt); err != nil {
		t.Fatal(err)
	}
	if fresh := inqwire.AskDraws() - before; fresh != used+1 {
		t.Errorf("a prior drawn without the cap taken (%d widths drawn, %d with the capped prior)", fresh, used)
	}
}

// A content fit keeps the target's size class: the drawing at its own
// size, its type set in that class and judged there (a map as a frame
// fit to its own size in the class would draw it; a DOT diagram scaled
// so its type prints at the class's size); without a class, as before.
func TestContentFitKeepsClass(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "porto")
	r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Class: scene.Pocket}, Fit: inqwire.FitContent})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fit == nil || r.Fit.Class != scene.Pocket || r.Size.Class != scene.Pocket || r.Size.Width != 680 || r.Fit.Font != 7 {
		t.Errorf("map, content in pocket: %v (size %+v)", r.Fit, r.Size)
	}
	own, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 680, Height: 900, Class: scene.Pocket}, Fit: inqwire.FitFrame})
	if err != nil {
		t.Fatal(err)
	}
	if r.Size != own.Size || fmt.Sprint(r.Problems) != fmt.Sprint(own.Problems) {
		t.Errorf("content in pocket %+v, a frame of its own size in pocket %+v", r.Size, own.Size)
	}
	plain, err := inqwire.Draw(ctx, src, inqwire.Options{Fit: inqwire.FitContent})
	if err != nil {
		t.Fatal(err)
	}
	if plain.Fit != nil || plain.Size.Class != "" {
		t.Errorf("content without a class: %v", plain.Fit)
	}
	dsrc, err := os.ReadFile(dots + "tcp-states.dot")
	if err != nil {
		t.Fatal(err)
	}
	d, err := inqwire.Draw(ctx, dsrc, inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 300, Class: scene.Pocket}, Fit: inqwire.FitContent})
	if err != nil {
		t.Fatal(err)
	}
	dp, err := inqwire.Draw(ctx, dsrc, inqwire.Options{DOT: gv.Engine{}, Fit: inqwire.FitContent})
	if err != nil {
		t.Fatal(err)
	}
	// a DOT diagram's type set at the class's size, its proportions kept
	if d.Fit == nil || d.Fit.Class != scene.Pocket || d.Size.Class != scene.Pocket || d.Fit.Font != 7 ||
		d.Fit.MinType != 5.5 || dp.Fit != nil || d.Size.PrintWidth >= dp.Size.PrintWidth {
		t.Errorf("DOT, content in pocket: %v (size %+v; without a class %+v)", d.Fit, d.Size, dp.Size)
	}
	poster, err := inqwire.Draw(ctx, dsrc, inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Class: scene.Poster}, Fit: inqwire.FitContent})
	if err != nil {
		t.Fatal(err)
	}
	if poster.Fit == nil || poster.Fit.Font <= d.Fit.Font {
		t.Errorf("DOT, content: type %v at poster, %v at pocket", poster.Fit, d.Fit)
	}
}

// NoStyle draws in no sheet: not the one the source names, not the
// host's default; SheetFor and Result.Sheet say SheetNone, the name the
// source gives kept.
func TestNoStyle(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "porto")
	named := []byte(strings.Replace(string(src), "[map]\n", "[map]\nstyle = \"pocket-guide\"\n", 1))
	opt := inqwire.Options{Target: pocket, NoStyle: true, DefaultStyle: pocketGuide(t)}
	use, err := inqwire.SheetFor(ctx, named, opt)
	if err != nil {
		t.Fatal(err)
	}
	if use.Sheet != nil || use.From != inqwire.SheetNone || use.Named != "pocket-guide" || use.Err != nil {
		t.Errorf("SheetFor: %+v", use)
	}
	r, err := inqwire.Draw(ctx, named, opt)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := inqwire.Draw(ctx, src, inqwire.Options{Target: pocket})
	if err != nil {
		t.Fatal(err)
	}
	if r.Sheet.From != inqwire.SheetNone || r.Size != plain.Size || fmt.Sprint(r.Problems) != fmt.Sprint(plain.Problems) {
		t.Errorf("drawn in no sheet: %+v %+v, plain %+v", r.Sheet, r.Size, plain.Size)
	}
	for _, o := range r.Assertions {
		if o.Origin == scene.OriginSheet {
			t.Errorf("a sheet's assertion checked: %s", o.Source)
		}
	}
	// Ask draws in none as well.
	n, err := inqwire.Ask(ctx, named, opt)
	if err != nil {
		t.Fatal(err)
	}
	m, err := inqwire.Ask(ctx, src, inqwire.Options{Target: pocket})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(n) != fmt.Sprint(m) {
		t.Errorf("Ask in no sheet %v, plain %v", n.Steps, m.Steps)
	}
}

// AskOptions.NotBelow: a map that fits at the target with nothing given
// is answered from its Prior without a drawing, the need the target's
// own drawing (AtTarget); every step that does not fit at the target is
// what the full search says.
func TestAskNotBelow(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "interurban")
	opt := inqwire.Options{Target: scene.Target{Width: 450, Class: scene.Page}, Style: pocketGuide(t)}
	r, err := inqwire.Draw(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Fit.Fits || len(r.Fit.Gave) != 0 {
		t.Fatalf("interurban does not fit 450 pt with nothing given: %v", r.Fit)
	}
	full, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	opt.Ask.Prior, opt.Ask.NotBelow = r, true
	before := inqwire.AskDraws()
	n, err := inqwire.Ask(ctx, src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if d := inqwire.AskDraws() - before; d != 0 {
		t.Errorf("%d widths drawn for a map that fits its prior", d)
	}
	if len(n.Steps) != 1 || !n.Steps[0].AtTarget || n.Steps[0].Width != r.Size.PrintWidth || n.Steps[0].Height != r.Size.PrintHeight ||
		n.Steps[0].Font != r.Fit.Font {
		t.Errorf("NotBelow %v, drawn %v", n.Steps, r.Fit)
	}
	if full.Steps[0].Width > n.Steps[0].Width || full.Steps[0].AtTarget {
		t.Errorf("full search %v, NotBelow %v", full.Steps, n.Steps)
	}
	again, err := inqwire.Ask(ctx, src, opt)
	if err != nil || fmt.Sprint(again) != fmt.Sprint(n) {
		t.Errorf("not deterministic: %v, then %v (%v)", n.Steps, again, err)
	}
}

// SheetFor reads the sheet a DOT source names without Graphviz.
func TestSheetForDOTWithoutGraphviz(t *testing.T) {
	src := []byte("digraph g { style = \"styles/guide.toml\"; subgraph cluster_a { style = filled; a } a -> b }")
	use, err := inqwire.SheetFor(context.Background(), src, inqwire.Options{Format: inqwire.DOT})
	if err != nil {
		t.Fatal(err)
	}
	if use.Named != "styles/guide.toml" || use.Err == nil {
		t.Errorf("SheetFor: %+v (no Lookup: the file is not found)", use)
	}
}

// A legend in a band of its own covers nothing: the band starts clear
// of the lowest (or, above the map, highest) thing drawn, a station
// the give step spacing brought to the canvas edge included
// (norway-rail at 252 pt), and a name with no free place is drawn
// where it collides with names rather than under the band's legend
// (Helsinki at 300 pt).
func TestBandLegendCoversNothing(t *testing.T) {
	if testing.Short() {
		t.Skip("heavy fixtures")
	}
	for _, c := range []struct {
		name string
		w    float64
	}{{"norway-rail", 252}, {"helsinki-tram", 300}} {
		src, err := os.ReadFile(maps + c.name + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		r, err := inqwire.Draw(context.Background(), src, inqwire.Options{Target: scene.Target{Width: c.w, Class: scene.Pocket}})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Problems {
			if p.Code == check.CodeLegendOverlap || p.Code == check.CodeLegendOverLine {
				t.Errorf("%s at %g pt: %s %s: %s", c.name, c.w, p.Code, p.Subject, p.Message)
			}
		}
	}
}

// A Prior drawn for a room of one height serves an Ask for a room of
// another when its cap did not bind (the same drawing as a free one);
// a Prior shrunk to its cap answers as a fresh drawing does.
func TestAskPriorAcrossCaps(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "interurban")
	sh := pocketGuide(t)
	ask := func(h float64, prior *inqwire.Result) (*inqwire.Needs, int64) {
		t.Helper()
		opt := inqwire.Options{Target: scene.Target{Width: 189.64, Height: h, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth}
		opt.Ask.Prior = prior
		before := inqwire.AskDraws()
		n, err := inqwire.Ask(ctx, src, opt)
		if err != nil {
			t.Fatal(err)
		}
		return n, inqwire.AskDraws() - before
	}
	draw := func(h float64) *inqwire.Result {
		t.Helper()
		r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 189.64, Height: h, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	cold, coldN := ask(0, nil)
	warm, warmN := ask(0, draw(2000)) // a cap that does not bind
	if warmN >= coldN || fmt.Sprint(cold) != fmt.Sprint(warm) {
		t.Errorf("a prior under a cap that did not bind: %d drawings, %d without; %v, %v", warmN, coldN, warm.Steps, cold.Steps)
	}
	// 60 pt: narrowed to its floor and still too tall, shrunk.
	shrunk := draw(60)
	if shrunk.Size.PrintHeight > 60.01 {
		t.Fatalf("not shrunk to its cap: %v", shrunk.Size)
	}
	cold, _ = ask(60, nil)
	warm, _ = ask(60, shrunk)
	if fmt.Sprint(cold) != fmt.Sprint(warm) {
		t.Errorf("with a shrunk prior %v, without %v", warm.Steps, cold.Steps)
	}
}

// NoStyle holds for DOT too: a graph that names a sheet is drawn as one
// that names none, and says SheetNone.
func TestNoStyleDOT(t *testing.T) {
	ctx := context.Background()
	plain := []byte("digraph { a -> b -> c; a -> c }")
	named := []byte("digraph { style = \"schematic\"; a -> b -> c; a -> c }")
	opt := inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Width: 300, Class: scene.Pocket}, DefaultStyle: pocketGuide(t)}
	none := opt
	none.NoStyle = true
	r, err := inqwire.Draw(ctx, named, none)
	if err != nil {
		t.Fatal(err)
	}
	opt.DefaultStyle = nil
	p, err := inqwire.Draw(ctx, plain, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r.Sheet.From != inqwire.SheetNone || r.Sheet.Named != "schematic" || r.Size != p.Size {
		t.Errorf("DOT in no sheet: %+v, size %+v; plain %+v", r.Sheet, r.Size, p.Size)
	}
	use, err := inqwire.SheetFor(ctx, named, inqwire.Options{NoStyle: true})
	if err != nil || use.From != inqwire.SheetNone {
		t.Errorf("SheetFor a DOT source with NoStyle: %+v, %v", use, err)
	}
}

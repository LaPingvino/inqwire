package inqwire

import (
	"context"
	"fmt"
	"math"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
)

// Asking before layout: the other half of the negotiation in
// docs/STYLES.md. Draw fits a drawing into the frame a host gives it;
// Ask says, before the host settles a frame, what the drawing needs:
// the smallest frame it fits in with nothing given up, and the smallest
// after each step of its give order, so that a document can grow a
// frame, or move a diagram to a page of its own, instead of letting it
// give way.

// Needs is what a drawing asks of its frame.
type Needs struct {
	Format Format
	// Class is the size class asked about (the target's), Font its
	// ordinary type size and MinType the floor, in printed points.
	Class         scene.SizeClass
	Font, MinType float64
	// Steps are what it needs with nothing given, then after each step
	// of its give order that applies to it, in that order.
	Steps []Need
}

// Need is the smallest frame a drawing fits in, having given some
// steps.
type Need struct {
	// Gave are the steps given (none for the first).
	Gave []scene.GiveStep
	// Width and Height are the smallest frame it fits in, as printed,
	// its margin included, in points; the height for that width when
	// the target gives none (a map keeps its proportions, a diagram
	// its layout's).
	Width, Height float64
	// Font is its ordinary type size there, printed points.
	Font float64
	// Found says it fits at all so: false when no frame in the range
	// searched does (a name finds no place at any size, or a map not
	// even at Needs' largest width); Width and Height are then the
	// largest tried.
	Found bool
	// Reflow is the layout of a DOT diagram it needs this in ("" as
	// written).
	Reflow string
	// AtTarget says the need is the target's own drawing, which fits:
	// a frame it fits in, not the smallest (AskOptions.NotBelow).
	AtTarget bool
}

// String says the need in one line.
func (n Need) String() string {
	num := func(v float64) string { return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64) }
	gave := "nothing given"
	if len(n.Gave) > 0 {
		gave = "after"
		for i, g := range n.Gave {
			if i > 0 {
				gave += ","
			}
			gave += " " + string(g)
		}
	}
	if !n.Found {
		return fmt.Sprintf("%s: does not fit (tried up to %s × %s pt)", gave, num(n.Width), num(n.Height))
	}
	return fmt.Sprintf("%s: %s × %s pt at %s pt type", gave, num(n.Width), num(n.Height), num(n.Font))
}

// AskOptions tune Ask (Options.Ask); the zero value is the default.
type AskOptions struct {
	// Prior is the Result Draw made of the same source with the same
	// Options: Ask takes the drawing at the target's own width from it
	// instead of drawing it again (a map's most expensive width, a DOT
	// diagram's layout). One made of another source or for another
	// target, give order, knobs, family, fit or host sheet is not used;
	// ScaleBy and ShrinkTo after Draw do not matter. The Measurer and
	// Lookup must be the same: Ask cannot tell.
	Prior *Result
	// Min and Max bound the widths Ask draws a map at, as multiples of
	// the target's width: 0.25 and 2.
	Min, Max float64
	// Step is how much wider each width of Ask's grid is than the one
	// before (0.02: 2%); a map's needs are widths on that grid, the
	// target's own width among them.
	Step float64
	// Probes is how many widths a round of the search draws (4). The
	// answer depends on Probes, Min, Max and Step, never on Workers or
	// on which drawing finishes first.
	Probes int
	// Workers is how many widths are drawn at once: 0 for
	// runtime.GOMAXPROCS, at most Probes; 1 draws one at a time.
	Workers int
	// NotBelow does not search a map's needs below the target's width:
	// a step that fits at the target's width is answered with the
	// target's own drawing (Need.AtTarget), the Prior's when given, so
	// a map that fits with nothing given is answered from the Prior
	// without a drawing. For a host that asks whether a drawing fits,
	// or what it needs at or below its target, not how small it could
	// go. Steps that do not fit at the target are searched above it as
	// ever. A DOT diagram's needs are arithmetic, not a search: it
	// changes nothing for them.
	NotBelow bool
}

func (o AskOptions) withDefaults() AskOptions {
	if o.Min <= 0 {
		o.Min = 0.25
	}
	if o.Max <= 0 {
		o.Max = 2
	}
	if o.Max < 1 {
		o.Max = 1
	}
	if o.Min > 1 {
		o.Min = 1
	}
	if o.Step <= 0 {
		o.Step = 0.02
	}
	if o.Probes <= 0 {
		o.Probes = 4
	}
	if o.Workers <= 0 {
		o.Workers = runtime.GOMAXPROCS(0)
	}
	o.Workers = min(o.Workers, o.Probes)
	return o
}

// Ask says what a drawing needs of its frame, for the target in opt
// (its size class, and its proportions when it gives a height; a zero
// target is the map's own [map] size, else the page class at its
// widest): the smallest frame it fits in with nothing given, and after
// each give step. It draws nothing the host keeps. The sheet and fit
// are chosen as Draw chooses them (SheetFor); a drawing whose fit is
// content needs its own size.
//
// A DOT diagram is laid out once for the target as Draw would (its
// reflow included) and once with tighter spacing; its needs follow by
// arithmetic, since it is scaled to fit. A map is laid out for the
// size it is drawn at, so Ask draws it at widths of a grid around the
// target's (AskOptions), several at once, and reports for each give
// step the smallest at which it fits having given no more: docs/
// DESIGN.md, "Asking first", says how the widths are chosen. Each
// step's answer depends only on whether the map fits having given that
// step's prefix of the give order, so the needs with a shorter give
// order are the first needs of a longer one.
//
// Ask stops when ctx is done, with ctx's error.
func Ask(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	if err := scene.CheckKnobs(opt.Knobs); err != nil {
		return nil, fmt.Errorf("inqwire: %w", err)
	}
	if err := checkFit(opt.Fit); err != nil {
		return nil, err
	}
	f := opt.Format
	if f == "" {
		f = sniff(src)
		opt.Format = f
	}
	switch f {
	case DOT:
		if opt.DOT == nil {
			return nil, ErrNoDOT
		}
		named, err := namedSheet(ctx, src, opt)
		if err != nil {
			return nil, err
		}
		if use := opt.useSheet(named); use.Fit == FitContent {
			return askContent(ctx, src, opt)
		}
		return askDOT(ctx, src, opt)
	case Map:
		return askMap(ctx, src, opt)
	}
	return nil, fmt.Errorf("inqwire: unknown format %q (map or dot)", f)
}

// askContent is what a drawing fitted by its content needs: its own
// size, as Draw makes it.
func askContent(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	r := opt.Ask.Prior
	if !r.drawnLike(src, opt) {
		var err error
		if r, err = Draw(ctx, src, opt); err != nil {
			return nil, err
		}
	}
	t := opt.Target
	if t.IsZero() {
		t = scene.Target{Class: scene.Page}
	}
	rt, spec := r.Scene.ResolveTarget(t)
	z := r.drawn.size
	return &Needs{Format: r.Format, Class: rt.Class, Font: spec.Font, MinType: r.Scene.MinType(spec),
		Steps: []Need{{Width: z.PrintWidth, Height: z.PrintHeight, Font: z.Font, Found: true}}}, nil
}

func askDOT(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	if opt.DOT == nil {
		return nil, ErrNoDOT
	}
	prior := opt.Ask.Prior
	named, err := namedSheet(ctx, src, opt)
	if err != nil {
		return nil, err
	}
	use := opt.useSheet(named)
	_, capAsked := fitOf(use.Fit, opt.Target)
	if opt.Target.IsZero() || !prior.drawnLike(src, opt) && (use.Fit != FitWidth || !prior.dotLikeCapped(src, opt, capAsked)) {
		prior = nil // (drawn at its own size, not for the page Ask asks of)
	}
	if opt.Target.IsZero() {
		opt.Target = scene.Target{Class: scene.Page}
	}
	opt = opt.settle(use)
	var cap float64
	opt.Target, cap = fitOf(use.Fit, opt.Target)
	opt.Target.Height = math.Max(opt.Target.Height, cap) // as Draw does
	// The layout Draw would keep (reflowed), its spacing as written.
	var (
		s *scene.Scene
		v layoutVariant
	)
	if prior != nil {
		s, v = prior.drawn.scene, prior.drawn.variant
	} else if s, _, v, err = drawDOT(ctx, src, opt); err != nil {
		return nil, err
	}
	v.tight = false
	t, spec := s.ResolveTarget(s.Target)
	n := &Needs{Format: DOT, Class: t.Class, Font: spec.Font, MinType: s.MinType(spec)}
	state := func(tight, labels bool) (*scene.Scene, label.Result, error) {
		vv := v
		vv.tight = tight
		c, err := dotLayout(ctx, src, opt, vv)
		if err != nil {
			return nil, label.Result{}, err
		}
		if labels {
			c.Fit = &scene.Fit{Labels: true, Spacing: tight}
		}
		return c, label.Solve(c, opt.Measurer, opt.Solve), nil
	}
	need := func(c *scene.Scene, res label.Result, font float64, gave []scene.GiveStep) Need {
		b := c.Bounds().Union(c.Canvas)
		ordinary, _ := label.TypeSizes(c)
		k := font / ordinary
		m := c.Knob(scene.KnobMargin)
		x := Need{Gave: append([]scene.GiveStep(nil), gave...), Width: float64(b.W()*k) + 2*m, Height: float64(b.H()*k) + 2*m,
			Font: font, Found: len(res.Unplaced) == 0, Reflow: v.String()}
		if t.Height > 0 && cap == 0 {
			// the target's proportions: the box that holds it
			a := t.Height / t.Width
			if x.Height > float64(x.Width*a) {
				x.Width = x.Height / a
			} else {
				x.Height = float64(x.Width * a)
			}
		}
		return x
	}
	tight, labels, font := false, false, spec.Font
	c, res, err := state(false, false)
	if err != nil {
		return nil, err
	}
	n.add(need(c, res, font, nil))
	var gave []scene.GiveStep
	for _, g := range s.Give() {
		switch g {
		case scene.GiveMinorLabels:
			if labels {
				continue
			}
			labels = true
		case scene.GiveSpacing:
			if tight {
				continue
			}
			tight = true
		case scene.GiveType:
			if font <= n.MinType {
				continue
			}
			font = n.MinType
			gave = append(gave, g)
			n.add(need(c, res, font, gave))
			continue
		default:
			continue // detail: a diagram's names are not stops
		}
		gave = append(gave, g)
		if c, res, err = state(tight, labels); err != nil {
			return nil, err
		}
		n.add(need(c, res, font, gave))
	}
	return n, nil
}

func askMap(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	m, err := maplang.Read(src)
	if err != nil {
		return nil, err
	}
	use := opt.useSheet(m.Scene.StyleSheet)
	if use.Fit == FitContent {
		return askContent(ctx, src, opt)
	}
	prior := opt.Ask.Prior
	t, cap := fitOf(use.Fit, opt.Target)
	if !prior.drawnLike(src, opt) && (use.Fit != FitWidth || !prior.drawnLikeCapped(src, opt, cap)) {
		prior = nil
	}
	ao := opt.Ask.withDefaults()
	opt = opt.settle(use)
	use.Sheet.Prepare(m.Scene)
	if t.IsZero() {
		t = m.Target
	}
	if t.IsZero() {
		t = scene.Target{Class: scene.Page}
	}
	ref := m.Scene
	if len(opt.Knobs) > 0 {
		k := map[string]float64{}
		for n, v := range ref.Knobs {
			k[n] = v
		}
		for n, v := range opt.Knobs {
			k[n] = v
		}
		ref.Knobs = k
	}
	rt, spec := ref.ResolveTarget(t)
	aspect := 0.0
	if t.Height > 0 {
		aspect = t.Height / rt.Width
	}
	give := opt.Give
	if give == nil {
		give = m.Scene.Give()
	}
	n := &Needs{Format: Map, Class: rt.Class, Font: math.Max(spec.Font, ref.MinType(spec)), MinType: ref.MinType(spec)}
	g := newGrid(rt.Width, ao)
	never := len(give) + 1
	// fitAt is how many steps of the give order a drawing gave to fit
	// (never: it does not fit having given them all).
	fitAt := func(r *scene.FitReport) int {
		if r == nil || !r.Fits {
			return never
		}
		k := 0
		for _, gv := range r.Gave {
			j := k
			for j < len(give) && give[j] != gv {
				j++
			}
			if j == len(give) {
				return len(give) // not in the order as asked: all of it
			}
			k = j + 1
		}
		return k
	}
	memo := map[int]sample{}
	if prior != nil && prior.drawn.fit != nil {
		r := prior.drawn.fit
		w := r.Width
		if r.Narrowed > 0 {
			w = r.Narrowed // (the width asked; it drew narrower under its cap)
		}
		if w == rt.Width && r.Class == rt.Class && prior.drawn.height == t.Height && prior.drawn.sameAs(cap) {
			x := sample{fitAt(r), prior.drawn.size.PrintWidth, prior.drawn.size.PrintHeight, float64(r.Font * prior.drawn.shrunk)}
			if prior.drawn.shrunk < 1 && x.font < r.MinType-1e-9 {
				x.fitAt = never // shrunk under the floor, as a fresh drawing says
			}
			memo[0] = x
		}
	}
	draw := func(ctx context.Context, i int) (sample, error) {
		askDraws.Add(1)
		w := g.width(i)
		tt := scene.Target{Width: w, Class: rt.Class}
		switch {
		case i == 0:
			tt.Height = t.Height // the target's own, as Draw draws it
		case aspect > 0:
			tt.Height = float64(w * aspect)
		}
		mm, err := maplang.Read(src)
		if err != nil {
			return sample{}, err
		}
		noSheet := use.Err != nil || use.From == SheetNone
		if noSheet {
			mm.Scene.StyleSheet = "" // drawn in none, as Draw does
		}
		o := opt
		o.Target = tt
		// Only the target's own width is capped, as Draw draws it: a
		// cap at the other widths would narrow every wider one back to
		// the same drawing (and cost the search's drawings each); their
		// printed heights say what a host's room must hold.
		c := 0.0
		if i == 0 {
			c = cap
		}
		d, err := drawMap(ctx, src, mm, noSheet, o, give, c)
		if err != nil {
			return sample{}, err
		}
		r := d.Scene.FitReport
		pw, ph := d.Scene.PrintSize()
		x := sample{fitAt: fitAt(r), w: pw, h: ph}
		if r != nil {
			x.font = r.Font
		}
		if c > 0 && ph > c+capSlack {
			// shrunk to its cap, as Draw does (ShrinkTo): its type with it
			k, m := capShrink(d.Scene, ph, c)
			x.w, x.h, x.font = float64((pw-2*m)*k)+2*m, c, float64(x.font*k)
			if r != nil && x.font < r.MinType-1e-9 {
				x.fitAt = never
			}
		}
		return x, nil
	}
	eval := func(idx []int) error { return evalAll(ctx, idx, memo, ao.Workers, draw) }
	if err := eval([]int{0}); err != nil {
		return nil, err
	}
	var last Need
	for k := 0; k <= len(give); k++ {
		allowed := append([]scene.GiveStep(nil), give[:k]...)
		i, found, err := findStep(k, g, memo, ao.Probes, ao.NotBelow, eval)
		if err != nil {
			return nil, err
		}
		x := Need{Gave: allowed, Found: found, AtTarget: ao.NotBelow && i == 0 && found}
		sm := memo[i]
		x.Width, x.Height = sm.w, sm.h
		if found {
			x.Font = sm.font
		}
		if k == 0 || !x.same(last) {
			n.Steps = append(n.Steps, x)
			last = x
		}
	}
	return n, nil
}

// dotLikeCapped reports whether r is a DOT diagram drawn by Draw of
// src with opt but for its width fit's height cap, under a cap that did
// not bind (FitReport.FreeHeight 0), printing within cap too, and at
// no less than its size class's type: then no choice Draw made read
// the cap (a reflow is searched only for type under the class's, the
// spacing step reads the scale the cap did not hold), so it is the
// drawing Draw makes under cap.
func (r *Result) dotLikeCapped(src []byte, opt Options, cap float64) bool {
	if cap <= 0 || r == nil || r.drawn == nil || r.drawn.fit == nil || r.drawn.scene == nil {
		return false
	}
	d := r.drawn
	if d.fit.FreeHeight > 0 || d.shrunk != 1 || d.size.PrintHeight > cap+capSlack {
		return false
	}
	_, spec := d.scene.ResolveTarget(d.scene.Target)
	if d.fit.Font < spec.Font-1e-9 {
		return false
	}
	k := d.key
	k.target.Height = opt.Target.Height
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	return k == keyOf(f, src, opt)
}

// askDraws counts the widths Ask has drawn (tests, the bench).
var askDraws atomic.Int64

// sample is a map drawn at one width of Ask's grid, its whole give
// order allowed: how many steps it gave to fit (more than the order
// has: it does not fit), and its printed size and type there.
type sample struct {
	fitAt      int
	w, h, font float64
}

// grid is Ask's widths: index 0 the target's, each index Step wider
// than the one below, from Min to Max times the target's width, each
// rounded to 1/100 pt. The widths are made by repeated products, each
// rounded on its own, so every platform makes the same (docs/
// DESIGN.md, "Floating point").
type grid struct {
	up, down []float64 // up[0] = down[0] = the target's
	lo, hi   int       // the smallest and largest index
}

func newGrid(t float64, o AskOptions) grid {
	g := grid{up: []float64{t}, down: []float64{t}}
	r := 1 + o.Step
	for w := t; ; {
		w = float64(w * r)
		if w > float64(t*o.Max)+1e-9 {
			break
		}
		g.up = append(g.up, math.Round(float64(w*100))/100)
	}
	for w := t; ; {
		w = w / r
		if w < float64(t*o.Min)-1e-9 {
			break
		}
		g.down = append(g.down, math.Round(float64(w*100))/100)
	}
	g.lo, g.hi = -(len(g.down) - 1), len(g.up)-1
	return g
}

func (g grid) width(i int) float64 {
	if i >= 0 {
		return g.up[i]
	}
	return g.down[-i]
}

// findStep is the grid index of the need of give step k (fitting having
// given k steps), and whether it fits at all within the grid. It reads
// only whether each width fits having given k steps; widths are drawn
// in rounds of probes (eval), chosen from what is known before the
// round, so the answer does not depend on the order drawings finish
// in.
//
// When the target's width fits so, the need is where the run of
// fitting widths that holds it ends below (as far as the probes see);
// else, the widest drawn first (a map that does not fit even there is
// answered at once), a boundary between the target and the widest
// found by probing: the lowest width seen to fit above the highest
// seen not to, nearest the target. Where fitting is not monotone in
// width, a fitting run the probes stepped over is missed. Each round
// draws probes evenly between the widths known to fit and not to fit
// nearest that boundary, and a width already drawn for another step
// counts without drawing.
func findStep(k int, g grid, memo map[int]sample, probes int, notBelow bool, eval func([]int) error) (int, bool, error) {
	fits := func(i int) bool { return memo[i].fitAt <= k }
	if notBelow && fits(0) {
		return 0, true, nil // (AskOptions.NotBelow)
	}
	// lo is known not to fit (or below the grid), hi to fit; down: the
	// target fits, and the answer is where the run of fitting widths
	// that holds it ends below; else a boundary above the target.
	hi, lo, down := 0, g.lo-1, fits(0)
	if !down {
		if err := eval([]int{g.hi}); err != nil {
			return 0, false, err
		}
		if !fits(g.hi) {
			return g.hi, false, nil
		}
		hi, lo = g.hi, 0
	}
	for {
		// what is drawn already narrows it, walking from the target
		if down {
			for i := hi - 1; i > lo; i-- {
				if sm, ok := memo[i]; ok {
					if sm.fitAt <= k {
						hi = i
					} else {
						lo = i
					}
				}
			}
		} else {
			for i := lo + 1; i < hi; i++ {
				if sm, ok := memo[i]; ok {
					if sm.fitAt <= k {
						hi = i
					} else {
						lo = i
					}
				}
			}
		}
		if hi-lo <= 1 {
			return hi, true, nil
		}
		if err := eval(spread(lo, hi, probes)); err != nil {
			return 0, false, err
		}
	}
}

// spread is n indices evenly between lo and hi, both excluded (all of
// them when there are no more than n).
func spread(lo, hi, n int) []int {
	var out []int
	if hi-lo-1 <= n {
		for i := lo + 1; i < hi; i++ {
			out = append(out, i)
		}
		return out
	}
	for j := 1; j <= n; j++ {
		i := lo + j*(hi-lo)/(n+1)
		if i > lo && i < hi && (len(out) == 0 || out[len(out)-1] != i) {
			out = append(out, i)
		}
	}
	return out
}

// evalAll draws the indices not yet in memo, on up to workers
// goroutines, and records each by its index. The error is that of the
// smallest index that failed; a done ctx stops what has not begun.
func evalAll(ctx context.Context, idx []int, memo map[int]sample, workers int, draw func(context.Context, int) (sample, error)) error {
	var todo []int
	for _, i := range idx {
		if _, ok := memo[i]; !ok {
			todo = append(todo, i)
		}
	}
	got := make([]sample, len(todo))
	errs := make([]error, len(todo))
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, len(todo)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range next {
				if err := ctx.Err(); err != nil {
					errs[j] = err
					continue
				}
				got[j], errs[j] = draw(ctx, todo[j])
			}
		}()
	}
	for j := range todo {
		next <- j
	}
	close(next)
	wg.Wait()
	for j, i := range todo {
		if errs[j] != nil {
			return errs[j]
		}
		memo[i] = got[j]
	}
	return nil
}

// capShrink is the scale ShrinkTo applies to a drawing printing ph
// tall to bring it to the cap (its margin kept).
// It returns the margin kept too.
func capShrink(s *scene.Scene, ph, cap float64) (k, m float64) {
	if !s.CanvasFixed {
		m = s.Knob(scene.KnobMargin)
	}
	return float64(cap-2*m) / float64(ph-2*m), m
}

// same reports whether two needs ask the same: a step that changes
// nothing is not listed.
func (n Need) same(o Need) bool {
	return n.Found == o.Found && n.Width == o.Width && n.Height == o.Height && n.Font == o.Font
}

// add lists a need unless it asks what the last does.
func (n *Needs) add(x Need) {
	if len(n.Steps) > 0 && x.same(n.Steps[len(n.Steps)-1]) {
		return
	}
	n.Steps = append(n.Steps, x)
}

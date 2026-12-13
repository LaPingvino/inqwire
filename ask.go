package inqwire

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"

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

// AskWidths bound the search Ask makes for a map: from AskWidths[0]
// times the target's width down to AskWidths[1] times it, in steps of
// AskWidths[2]. Each width is a whole fitting pass, so a crowded map
// takes a while (Berlin: about half a minute a width); the answer is
// refined between steps (AskRefine). The target's own width is always
// among those drawn, so a map that Draw fits in its frame with nothing
// given never needs more than that frame by Ask.
var AskWidths = [3]float64{2, 0.25, 0.85}

// AskRefine is how many times Ask halves the gap between a step's
// smallest fitting width and the next smaller width drawn (3: to about
// 2% of the width, one more draw each).
var AskRefine = 3

// Ask says what a drawing needs of its frame, for the target in opt
// (its size class, and its proportions when it gives a height; a zero
// target is the map's own [map] size, else the page class at its
// widest): the smallest frame it fits in with nothing given, and after
// each give step. It draws nothing the host keeps.
//
// A DOT diagram is laid out once for the target as Draw would (its
// reflow included) and once with tighter spacing; its needs follow by
// arithmetic, since it is scaled to fit. A map is laid out for the size
// it is drawn at, so Ask draws it at a range of widths (AskWidths) and
// reports the smallest at which each step fits.
func Ask(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	switch f {
	case DOT:
		return askDOT(ctx, src, opt)
	case Map:
		return askMap(src, opt)
	}
	return nil, fmt.Errorf("inqwire: unknown format %q (map or dot)", f)
}

func askDOT(ctx context.Context, src []byte, opt Options) (*Needs, error) {
	if opt.DOT == nil {
		return nil, ErrNoDOT
	}
	if opt.Target.IsZero() {
		opt.Target = scene.Target{Class: scene.Page}
	}
	// The layout Draw would keep (reflowed), its spacing as written.
	s, _, v, err := drawDOT(ctx, src, opt)
	if err != nil {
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
		if t.Height > 0 {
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

func askMap(src []byte, opt Options) (*Needs, error) {
	m, err := maplang.Read(src)
	if err != nil {
		return nil, err
	}
	sh, err := opt.sheet(m.Scene.StyleSheet)
	if err != nil {
		return nil, err
	}
	sh.Prepare(m.Scene)
	t := opt.Target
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
	n := &Needs{Format: Map, Class: rt.Class, Font: spec.Font, MinType: ref.MinType(spec)}
	type try struct {
		tw         float64 // the target width it was drawn for
		w, h, font float64 // as printed
		gave       []scene.GiveStep
		fits       bool
	}
	var tries []try
	done := map[float64]bool{}
	draw := func(w float64) (try, bool, error) {
		w = math.Round(float64(w*100)) / 100
		if done[w] {
			return try{}, false, nil
		}
		done[w] = true
		tt := scene.Target{Width: w, Class: rt.Class}
		if aspect > 0 {
			tt.Height = float64(w * aspect)
		}
		d, err := maplang.Draw(src, maplang.Options{Measurer: opt.Measurer, Solve: opt.Solve, Target: tt, Knobs: opt.Knobs, Give: give, Family: opt.Family, Style: sh, Lookup: opt.Lookup})
		if err != nil {
			return try{}, false, err
		}
		r := d.Scene.FitReport
		if r == nil {
			return try{}, false, nil
		}
		pw, ph := d.Scene.PrintSize()
		tr := try{w, pw, ph, r.Font, r.Gave, r.Fits}
		tries = append(tries, tr)
		return tr, true, nil
	}
	// The target's own width first: what Draw prints there, Ask
	// reports no more than (a need is never above a frame that held it).
	if _, _, err := draw(rt.Width); err != nil {
		return nil, err
	}
	for w := float64(rt.Width * AskWidths[0]); w >= float64(rt.Width*AskWidths[1])-1e-9; w = math.Floor(float64(w*AskWidths[2])*100) / 100 {
		tr, ok, err := draw(w)
		if err != nil {
			return nil, err
		}
		if ok && !tr.fits && w < rt.Width {
			break // smaller still fits no better
		}
	}
	// The steps that apply, in order; for each prefix the smallest width
	// that fits having given no more than it.
	prefix := []scene.GiveStep{}
	steps := [][]scene.GiveStep{nil}
	for _, g := range give {
		prefix = append(prefix, g)
		steps = append(steps, append([]scene.GiveStep(nil), prefix...))
	}
	within := func(gave, allowed []scene.GiveStep) bool {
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
	// Each step's smallest fitting width is refined between it and the
	// next smaller width tried, by bisection (AskRefine halvings).
	for _, allowed := range steps {
		for k := 0; k < AskRefine; k++ {
			lo, hi := 0.0, math.Inf(1)
			for _, tr := range tries {
				if tr.fits && within(tr.gave, allowed) {
					hi = math.Min(hi, tr.tw)
				}
			}
			if math.IsInf(hi, 1) {
				break
			}
			for _, tr := range tries {
				if tr.tw < hi && (!tr.fits || !within(tr.gave, allowed)) {
					lo = math.Max(lo, tr.tw)
				}
			}
			if lo == 0 || hi-lo < 1 {
				break
			}
			if _, ok, err := draw((lo + hi) / 2); err != nil {
				return nil, err
			} else if !ok {
				break
			}
		}
	}
	sort.SliceStable(tries, func(i, j int) bool { return tries[i].tw > tries[j].tw })
	var last Need
	for i, allowed := range steps {
		x := Need{Gave: allowed}
		for _, tr := range tries {
			if tr.fits && within(tr.gave, allowed) && (!x.Found || tr.w < x.Width) {
				x.Width, x.Height, x.Font, x.Found = tr.w, tr.h, tr.font, true
			}
		}
		if !x.Found && len(tries) > 0 {
			x.Width, x.Height = tries[0].w, tries[0].h
		}
		if i == 0 || !x.same(last) {
			n.Steps = append(n.Steps, x)
			last = x
		}
	}
	return n, nil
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

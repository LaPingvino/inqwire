package inqwire

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/route"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// Reflow: a DOT diagram drawn for a target is laid out by Graphviz as
// written, then scaled into the target. Graphviz orders the ranks and
// knows nothing of the page, so a long chain left to right becomes a
// strip and a tree with forty leaves a ribbon, either printing its type
// a fraction of its size. InqWire owns fitting the page: when the
// layout as written prints its ordinary type under the size class's
// size, it lays the diagram out again in a few fixed ways and keeps
// the one that prints largest, judged in the target's box (a target
// without a height as fit.tall-aspect times as tall as wide):
//
//   - the other rank direction (top to bottom for left to right, and
//     back; bottom to top and right to left keep their sense);
//   - wide ranks wrapped: the leaves under one node (no edges out, one
//     in) staggered over two or three ranks, as Graphviz's unflatten
//     does, so forty leaves take a few rows of a dozen;
//   - both.
//
// The layout as written wins unless another prints its type at least
// reflowGain times as large; between the others the earlier in that
// order wins unless a later one gains as much. The outcome is the
// note reflow and FitReport.Reflow. Style property fit.reflow = 0, or
// reflow=false on the graph, keeps the layout as written.

// reflowGain is how much larger another layout must print the type to
// be chosen over the one before it.
const reflowGain = 1.1

// layoutVariant is one way to lay a DOT diagram out.
type layoutVariant struct {
	rankdir  string // "" as written
	stagger  int    // leaves staggered over this many ranks; 0 not
	tight    bool   // the give step spacing: nodesep and ranksep tightened
	polyline bool   // edges as straight segments (splines=polyline)
	reduce   bool   // edges a longer path implies left out (scene.Reduce)
}

func (v layoutVariant) String() string {
	var out []string
	if v.rankdir != "" {
		out = append(out, "rank direction "+v.rankdir)
	}
	if v.stagger > 1 {
		out = append(out, fmt.Sprintf("leaves staggered over %d %s", v.stagger, scene.Plural(v.stagger, "rank", "ranks")))
	}
	if v.polyline {
		out = append(out, "edges straight")
	}
	if v.reduce {
		out = append(out, "implied edges left out")
	}
	return strings.Join(out, ", ")
}

// dotLayouts counts the DOT layouts made in this process (tests).
var dotLayouts atomic.Int64

// dotLayout parses and lays out a DOT source as one variant, the
// host's knobs, family, target and give order set on the scene.
func dotLayout(ctx context.Context, src []byte, opt Options, v layoutVariant) (*scene.Scene, error) {
	dotLayouts.Add(1)
	s, err := opt.DOT.Parse(ctx, src)
	if err != nil {
		return nil, err
	}
	sh, err := opt.sheet(s.StyleSheet)
	if err != nil {
		return nil, err
	}
	if len(opt.Knobs) > 0 {
		s.Knobs = map[string]float64{}
		for n, k := range opt.Knobs {
			s.Knobs[n] = k
		}
	}
	if opt.Family != "" && s.Default.FontFamily == "" {
		s.Default.FontFamily = opt.Family
		s.GivenDefault.FontFamily = opt.Family // the host's: over the sheet
	}
	styleDOT(s, sh)
	if v.reduce {
		s.Reduce()
	}
	s.Hubs(s.Knob(scene.KnobHub))
	if v.rankdir != "" {
		s.Extra[dot.Prefix+"rankdir"] = v.rankdir
	}
	if v.stagger > 1 {
		staggerLeaves(s, v.stagger)
		// rank globally: dot otherwise ranks a cluster's nodes on their
		// own and the leaves in a cluster ignore minlen
		s.Extra[dot.Prefix+"newrank"] = "true"
	}
	if v.polyline {
		s.Extra[dot.Prefix+"splines"] = "polyline"
		if s.Routing.Shape == "" {
			s.Routing.Shape = scene.RoutePolyline // what a repair reroutes, too
		}
	}
	if v.tight {
		k := s.Knob(scene.KnobSpacing)
		for name, def := range map[string]float64{"nodesep": 0.25, "ranksep": 0.5} {
			f := def
			if x, err := strconv.ParseFloat(strings.Fields(s.Extra[dot.Prefix+name] + " x")[0], 64); err == nil && x > 0 {
				f = x
			}
			s.Extra[dot.Prefix+name] = strconv.FormatFloat(math.Max(float64(f*k), 0.02), 'f', 3, 64)
		}
	}
	if err := opt.DOT.Layout(ctx, s, opt.Measurer); err != nil {
		return nil, err
	}
	if !opt.Target.IsZero() {
		t, _ := s.ResolveTarget(opt.Target)
		t.Height = opt.Target.Height
		s.Target = t
	}
	if opt.Give != nil {
		s.GiveOrder = opt.Give
	}
	return s, nil
}

// styleDOT applies a style sheet's layout-shaping properties to a DOT
// diagram before Graphviz lays it out: Graphviz attributes (rankdir,
// nodesep, ranksep, splines) where the graph sets none, the type as
// written where no fontsize is set, the elements' layers, the sheet's
// assertions. Its paint comes after the labels are placed (paintDOT).
func styleDOT(s *scene.Scene, sh *style.Sheet) {
	if sh == nil {
		return
	}
	dp := sh.DrawingProps(s, style.Context{})
	for k, v := range dp.DOT {
		if _, ok := s.Extra[dot.Prefix+k]; !ok {
			s.Extra[dot.Prefix+k] = v
		}
	}
	if dp.RoutingSet && s.Routing == (scene.Routing{}) {
		s.Routing = dp.Routing
	}
	if dp.FontSize != nil && *dp.FontSize > 0 && s.GivenDefault.FontSize == 0 && s.Default.FontSize == 0 {
		s.Default.FontSize = *dp.FontSize
	}
	sh.Apply(s, style.PhaseLayout, style.Context{})
	for _, a := range sh.Asserts {
		x := scene.ParseAssertion(a)
		x.Origin = scene.OriginSheet
		s.Assertions = append(s.Assertions, x)
	}
}

// flipDir is the other rank direction, keeping its sense: TB and LR
// swap, BT and RL swap.
func flipDir(d string) string {
	switch strings.ToUpper(d) {
	case "LR":
		return "TB"
	case "RL":
		return "BT"
	case "BT":
		return "RL"
	}
	return "LR"
}

// staggerLeaves wraps wide ranks: the sinks (nodes with no edge out)
// under each node that has more than k of them, by the first edge into
// each, get minlen 1, 2, …, k in turn on every edge in, so they spread
// over k ranks (Graphviz's unflatten does this for leaves with one
// edge in; a sink many nodes share, a dependency's base library, goes
// the same way). Edges with a minlen of their own keep it.
func staggerLeaves(s *scene.Scene, k int) {
	groups, parents := sinkGroups(s)
	for _, p := range parents {
		vs := groups[p]
		if len(vs) <= k {
			continue
		}
		for i, v := range vs {
			for _, e := range s.Edges {
				if e.To != v || e.From == e.To {
					continue
				}
				if _, own := e.Extra[dot.Prefix+"minlen"]; own {
					continue
				}
				if e.Extra == nil {
					e.Extra = scene.Props{}
				}
				e.Extra[dot.Prefix+"minlen"] = strconv.Itoa(1 + i%k)
			}
		}
	}
}

// sinkGroups are the sinks (no edge out, at least one in) by the node
// their first edge in comes from, and those nodes in scene order.
func sinkGroups(s *scene.Scene) (map[string][]string, []string) {
	out := map[string]int{}
	for _, e := range s.Edges {
		if e.From != e.To {
			out[e.From]++
		}
	}
	groups := map[string][]string{}
	var parents []string
	seen := map[string]bool{}
	for _, e := range s.Edges {
		if out[e.To] > 0 || seen[e.To] || e.From == e.To {
			continue
		}
		seen[e.To] = true
		if groups[e.From] == nil {
			parents = append(parents, e.From)
		}
		groups[e.From] = append(groups[e.From], e.To)
	}
	return groups, parents
}

// staggerable reports whether some node has more than k sinks.
func staggerable(s *scene.Scene, k int) bool {
	groups, _ := sinkGroups(s)
	for _, vs := range groups {
		if len(vs) > k {
			return true
		}
	}
	return false
}

// judgedScale is the scale a laid-out diagram (its Graphviz box, its
// labels not yet placed) would print at in its target, a target with
// no height judged as fit.tall-aspect times as tall as wide, held by
// fit.grow and fit.max-type: what reflow compares.
func judgedScale(s *scene.Scene) float64 {
	b := s.Canvas
	ordinary, _ := label.TypeSizes(s)
	return capScale(s, fillScale(s, b.W(), b.H(), true), ordinary)
}

// fillScale is the largest scale at which a drawing w × h canvas
// points and its printed margin fit the scene's target; judged, a
// target with no height counts as fit.tall-aspect times as tall as
// wide (what reflow compares layouts in), else it leaves the height
// free.
func fillScale(s *scene.Scene, w, h float64, judged bool) float64 {
	t, _ := s.ResolveTarget(s.Target)
	t.Height = s.Target.Height
	if t.Height <= 0 && judged {
		if a := s.Knob(scene.KnobTallAspect); a > 0 {
			t.Height = float64(t.Width * a)
		}
	}
	m := s.Knob(scene.KnobMargin)
	if w <= 0 || h <= 0 {
		return 1
	}
	k := float64(t.Width-2*m) / w
	if t.Height > 0 {
		k = math.Min(k, float64(t.Height-2*m)/h)
	}
	return math.Max(k, 1e-3)
}

// capScale holds a scale by fit.grow and fit.max-type (or the size
// class's max-font) for ordinary type of size ordinary.
func capScale(s *scene.Scene, k, ordinary float64) float64 {
	k, _ = heldScale(s, k, ordinary)
	return k
}

// heldScale is capScale, and which limit held it ("" none).
func heldScale(s *scene.Scene, k, ordinary float64) (float64, string) {
	held := ""
	if g := s.Knob(scene.KnobGrow); g > 0 && k > g {
		k, held = g, "grow"
	}
	_, spec := s.ResolveTarget(s.Target)
	if mt := s.MaxType(spec); mt > 0 && ordinary > 0 && float64(ordinary*k) > mt {
		k, held = mt/ordinary, "max-type"
	}
	return k, held
}

// reduceMode is a DOT diagram's graph.reduce: reduce=true or false on
// the graph, else the style property.
func reduceMode(s *scene.Scene) int {
	switch v := s.Extra[dot.Prefix+"reduce"]; {
	case isFalse(v):
		return scene.ReduceNever
	case v == "true" || v == "1" || v == "yes":
		return scene.ReduceAlways
	}
	return int(s.Knob(scene.KnobReduce))
}

// drawDOT lays a DOT diagram out for its target, reflowed when that
// prints it larger, labels it and fits it (minor-labels, then spacing,
// in the give order). The variant is the layout kept.
//
// The edges a longer path implies are left out (graph.reduce) always
// when the source or style asks so, else only when the layout as
// written and every reflow of it still print the type under the size
// class's size and leaving them out prints it larger by reflowGain:
// the drawing loses them only when there is no other way, and says so
// (check's note edges_omitted).
func drawDOT(ctx context.Context, src []byte, opt Options) (*scene.Scene, label.Result, layoutVariant, error) {
	var none label.Result
	s, err := dotLayout(ctx, src, opt, layoutVariant{})
	if err != nil {
		return nil, none, layoutVariant{}, err
	}
	mode := reduceMode(s)
	v := layoutVariant{}
	if mode == scene.ReduceAlways {
		v.reduce = true
		if s, err = dotLayout(ctx, src, opt, v); err != nil {
			return nil, none, layoutVariant{}, err
		}
	}
	asked := v // what the source and style ask for: not a reflow
	reflowed := ""
	if !s.Target.IsZero() {
		_, spec := s.ResolveTarget(s.Target)
		ordinary, _ := label.TypeSizes(s)
		under := func(k float64) bool { return float64(ordinary*k) < spec.Font-1e-9 }
		reflow := s.KnobOn(scene.KnobReflow) && !isFalse(s.Extra[dot.Prefix+"reflow"])
		best, bestScale := s, judgedScale(s)
		written := s.Extra[dot.Prefix+"rankdir"]
		flip := flipDir(written)
		// search lays the diagram out in each of reflow's ways, edges
		// reduced or not, keeping one that gains reflowGain over the
		// best so far
		search := func(reduce bool, first bool) error {
			try := func(t layoutVariant) error {
				c, err := dotLayout(ctx, src, opt, t)
				if err != nil {
					return err
				}
				if t.reduce && !asked.reduce && len(c.OmittedBy(scene.OmitImplied)) == 0 {
					return nil // nothing implied: what the search without it tried
				}
				k := judgedScale(c)
				if k >= float64(bestScale*reflowGain) {
					best, bestScale, v = c, k, t
				}
				return nil
			}
			if first {
				if err := try(layoutVariant{reduce: reduce}); err != nil {
					return err
				}
			}
			if !reflow {
				return nil
			}
			if err := try(layoutVariant{rankdir: flip, reduce: reduce}); err != nil {
				return err
			}
			for _, k := range []int{2, 3} {
				for _, dir := range []string{"", flip} {
					if staggerable(s, k) {
						if err := try(layoutVariant{rankdir: dir, stagger: k, reduce: reduce}); err != nil {
							return err
						}
					}
				}
			}
			return nil
		}
		wasUnder := under(bestScale)
		if wasUnder && reflow {
			if err := search(asked.reduce, false); err != nil {
				return nil, none, layoutVariant{}, err
			}
		}
		if mode == scene.ReduceNeeded && under(bestScale) && s.Directed {
			if err := search(true, true); err != nil {
				return nil, none, layoutVariant{}, err
			}
		}
		s = best
		if wasUnder && reflow {
			if d := s.Knob(scene.KnobPolyline); d > 0 && len(s.Edges) > 0 && float64(len(s.Edges)) >= float64(d*float64(len(s.Nodes))) &&
				s.Extra[dot.Prefix+"splines"] == "" && s.Routing.Router != scene.RouterOwn {
				// dense and small: straight segments may read where curves
				// tangle; kept when they draw with no more problems
				pv := v
				pv.polyline = true
				c, err := dotLayout(ctx, src, opt, pv)
				if err != nil {
					return nil, none, layoutVariant{}, err
				}
				if problemScore(c, opt) <= problemScore(s, opt) {
					s, v = c, pv
				}
			}
		}
		if v != asked {
			shown := v
			if asked.reduce {
				shown.reduce = false // asked for, not a reflow
			}
			reflowed = shown.String()
			if v.rankdir != "" {
				reflowed += ", not " + orDefault(written, "TB")
			}
		}
	}
	// InqWire's router, when the scene asks for it, on the layout kept
	// only: no reflow choice reads the routes
	route.Route(s)
	res := label.Solve(s, opt.Measurer, opt.Solve)
	s.Scale = 1
	if s.Target.IsZero() {
		return s, res, v, nil
	}
	var gave []scene.GiveStep
	fit := &scene.Fit{}
	for _, g := range s.Give() {
		switch {
		case g == scene.GiveMinorLabels && len(res.Unplaced) > 0:
			fit.Labels = true
			s.Fit = fit
			res = label.Solve(s, opt.Measurer, opt.Solve)
			gave = append(gave, g)
		case g == scene.GiveSpacing && !fitsType(s):
			// tighter spacing: Graphviz lays the diagram out again with
			// nodesep and ranksep at fit.spacing of theirs
			tv := v
			tv.tight = true
			c, err := dotLayout(ctx, src, opt, tv)
			if err != nil {
				return nil, none, layoutVariant{}, err
			}
			route.Route(c)
			c.Fit = &scene.Fit{Labels: fit.Labels, Spacing: true}
			cres := label.Solve(c, opt.Measurer, opt.Solve)
			if len(cres.Unplaced) <= len(res.Unplaced) && dotScale(c) > dotScale(s)*(1+1e-9) {
				s, res, fit = c, cres, c.Fit
				gave = append(gave, g)
			}
		}
	}
	r := scaleInto(s)
	r.Gave, r.Reflow = gave, reflowed
	r.Fits = len(res.Unplaced) == 0 && r.Font >= r.MinType-1e-9
	for _, u := range res.Dropped {
		r.Dropped = append(r.Dropped, u.Name)
	}
	s.FitReport = r
	if s.Fit != nil && s.Fit.Spacing {
		v.tight = true
	}
	return s, res, v, nil
}

// problemScore weighs the problems a laid-out diagram draws with, its
// labels placed: an error counts as ten warnings, notes not at all.
func problemScore(s *scene.Scene, opt Options) int {
	res := label.Solve(s, opt.Measurer, opt.Solve)
	n := 0
	for _, p := range check.Run(s, check.Options{Unplaced: res.Unplaced, Moved: res.Moved, Displaced: res.Displaced, Dropped: res.Dropped}) {
		switch p.Severity {
		case check.Error:
			n += 10
		case check.Warning:
			n++
		}
	}
	return n
}

// dotScale is the scale a labelled diagram prints at in its target.
func dotScale(s *scene.Scene) float64 {
	b := s.Bounds().Union(s.Canvas)
	ordinary, _ := label.TypeSizes(s)
	return capScale(s, fillScale(s, b.W(), b.H(), false), ordinary)
}

// fitsType reports whether a labelled diagram's ordinary type prints at
// the floor at least.
func fitsType(s *scene.Scene) bool {
	_, spec := s.ResolveTarget(s.Target)
	ordinary, _ := label.TypeSizes(s)
	return float64(ordinary*dotScale(s)) >= s.MinType(spec)-1e-9
}

func isFalse(v string) bool { return v == "false" || v == "0" || v == "no" }

func orDefault(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

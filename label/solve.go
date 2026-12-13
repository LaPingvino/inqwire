package label

import (
	"math"
	"sort"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Weights are the solver's cost factors. Overlaps are measured as a
// fraction of the label's area, distances in font sizes, so the weights
// do not depend on the diagram's scale.
type Weights struct {
	LabelOverlap float64 // another label, movable or fixed, per covered fraction
	// LegendOverlap is a legend in a band of its own (legendBand), per
	// covered fraction: as the canvas edge, since there it lies off the
	// map and hides what it covers, where two names that overlap on the
	// map both still show (a name with no free place is drawn where it
	// collides with names rather than under it). A legend on the map
	// weighs as a label (LabelOverlap).
	LegendOverlap float64
	NodeOverlap  float64 // a node shape, per covered fraction
	EdgeCross    float64 // an edge running through the label, per edge
	EdgeLength   float64 // plus this per label-height of edge inside it
	EdgeTouch    float64 // a line whose centre misses the letters but whose stroke touches them
	Area         float64 // an area with LabelCost 0, per covered fraction
	Canvas       float64 // per fraction outside a fixed canvas
	CanvasSoft   float64 // per fraction outside a growable canvas
	Distance     float64 // per font size beyond the nearest candidate ring
	Preference   float64 // per step down the preference order
	Hint         float64 // per font size away from a hinted offset
	HintMiss     float64 // a name beside a station anywhere but at its hinted offset
	Consistency  float64 // neighbouring labels on different sides, per 180°
	Ambiguity    float64 // a node label nearer to another node than its own
	Wrap         float64 // a label broken over two lines
	Clearance    float64 // two labels nearer than the minimum gap (MinGap), when touching
	AreaOff      float64 // an area name, per fraction of it off its area (or, for land, on water)
	// Leader is the cost of a name set further off than its station's
	// rings with a leader line to it: more than a line through the name,
	// less than a collision, so a leader is the last resort before a
	// name is left out or overlaps.
	Leader float64
	// DropMinor and DropNormal are the costs of leaving out a label of
	// importance Minor, or Normal on a drawing with a target size: a
	// label whose best place costs more is left out (Label.Dropped).
	DropMinor, DropNormal float64
}

// DefaultWeights are tuned on the crowded map fixture; the ladder's
// (Leader, DropMinor, DropNormal) are style properties' defaults, which
// a scene's own Knobs replace.
var DefaultWeights = Weights{
	LabelOverlap: 100, LegendOverlap: 200, NodeOverlap: 80, EdgeCross: 12, EdgeLength: 2, EdgeTouch: 3,
	Area: 3, Canvas: 200, CanvasSoft: 4,
	Distance: 1.5, Preference: 0.4, Hint: 1, HintMiss: 30, Consistency: 1.5, Ambiguity: 30,
	Wrap: 1.2, AreaOff: 40, Clearance: 15,
	Leader:     noScene.Knob(scene.KnobLeaderCost),
	DropMinor:  noScene.Knob(scene.KnobDropMinorCost),
	DropNormal: noScene.Knob(scene.KnobDropNormalCost),
}

// noScene reads style properties' defaults.
var noScene *scene.Scene

// Options tune Solve.
type Options struct {
	Gap        float64  // space between an anchor and its label; default 3
	Passes     int      // local-search passes at most; default 30
	Weights    *Weights // nil for DefaultWeights
	GreedyOnly bool     // skip the local search (for comparison)
	NoSlide    bool     // no sliding candidates (for comparison)
	NoLeader   bool     // no leader lines (for comparison)
	// Done, when closed, ends the search early (ctx.Done()): the
	// placement is then unfinished, for a caller that stops anyway.
	Done <-chan struct{}
}

// closed reports whether done is closed (never for nil).
func closed(done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// Unplaced is a label the solver could not put anywhere free.
type Unplaced struct {
	Name   string // the label's text, as reports call it
	Owner  string // "node X", "edge X"
	Reason string // what it still collides with
}

// Result says how the solve went.
type Result struct {
	Labels      int     // movable labels
	GreedyScore float64 // total cost after the greedy pass
	Score       float64 // total cost at the end
	Passes      int     // local-search passes run
	Moves       int     // single-label moves made by the local search
	PairMoves   int     // two-label swaps made by the local search
	Unplaced    []Unplaced
	// Moved are names beside stations placed away from their hinted
	// offset, with what they would collide with there.
	Moved []Unplaced
	// Displaced are the labels placed away from their own best place,
	// with what is in the way there.
	Displaced []Displaced
	// Dropped are the labels left out for want of room (Label.Dropped),
	// with what took their best place.
	Dropped []Unplaced
	// Leaders are the labels set off with a leader line.
	Leaders int
	// Band is how much the canvas grew for the legend's own band
	// (legend.band), 0 for none.
	Band float64
	// LegendCovers says the legend lies on the map over a station, a
	// hub or a line (no free place along the edge, and no band).
	LegendCovers bool
}

// Displaced is a label placed away from its own best place: where it
// would go were nothing else on the map (its preferred side, on its own
// area, near its anchor). By names what is in the way there: labels
// ("label Seixal"), lines ("edge ferry-seixal.1"), stations ("node
// seixal"), "the legend", "the canvas edge"; empty when only side
// consistency with its neighbours moved it.
type Displaced struct {
	Name  string
	Owner string
	By    []string
	// Off is, for an area name, the fraction of it off its own area
	// (for a land feature: on the water around it) where it is placed.
	Off float64
}

type cand struct {
	box    geom.Rect
	dir    scene.Compass
	static float64 // cost that does not depend on other movable labels
	// own is the part of static that is the place's own: side, distance,
	// offset, wrapping, areas and the canvas, not what is in the way.
	own  float64
	off  float64 // an area name: the fraction of it off its own area
	hard string  // first hard collision with a fixed thing, "" none
	// ambiguous says the place is nearer another node than its own.
	ambiguous bool
	// base and baseHard are static and hard without the legend.
	base     float64
	baseHard string
	wrap     int // index into the item's variants: 0 the text as written
	// drop is the candidate of leaving the label out (no box).
	drop bool
	// leader, when set, is the leader line from the anchor to the box.
	leader geom.Polyline
	// angle turns the text about the box's centre (label/along.go);
	// box is then the turned text's bounding box.
	angle float64
}

// variant is one way to set a label's text: as written, or broken over
// two lines.
type variant struct {
	wrap string // "" for the text as written
	block
}

type item struct {
	ref   scene.LabelRef
	cands []cand
	cur   int
	near  []int // items whose candidates can touch ours
	nbrs  []int // items whose side should agree with ours
	reach geom.Rect
	area  float64 // of the label as written
	fs    float64 // font size, the unit of distance
	vars  []variant
	free  int // candidates free of fixed obstacles
	// leadered says the item has been offered its leader candidates.
	leadered bool
}

type solver struct {
	s        *scene.Scene
	along    float64 // style property label.along
	m        text.Measurer
	noSlide  bool
	noLeader bool
	w        Weights
	gap      float64
	items    []*item
	canvas   geom.Rect
	fixed    bool
	nodes    []*scene.Node
	// attribution is the credits line's box, kept clear like a name.
	attribution geom.Rect
	paths    []geom.Polyline
	pedges   []*scene.Edge
	pwidth   []float64
	pbounds  []geom.Rect
	abounds  map[*scene.Area]geom.Rect
	fixedL   []scene.LabelRef
	legend   geom.Rect // inside the canvas, for this solve; empty for none
	band     bool      // the legend is in a band of its own (LegendOverlap)
	// stamp counts the local search's moves; movedAt is when each item
	// last moved, searchedAt when its pair search last ran: a pair
	// search whose items and their neighbours have not moved since
	// would find what it found before, and is skipped.
	stamp      int
	movedAt    []int
	searchedAt []int
	// full is each item's cost at each candidate against the others as
	// placed, during the local search (refresh, setCur).
	full [][]float64
}

// Solve measures every label (nil Measurer: text.Default), places the fixed
// ones and then places the labels beside nodes and hub capsules, along
// edges, and area names, each tried as written and, where it helps, on
// two lines: a greedy pass, hardest label first, then a local search of
// single moves and pair swaps until nothing improves. It is
// deterministic: the same scene always gives the same placement. Nodes
// must be positioned.
//
// On a fixed canvas the legend goes inside it, in free space along the
// edge: the few best places are tried, every label placed for each, and
// the place leaving the fewest labels unplaced (then the lowest cost)
// is kept.
func Solve(s *scene.Scene, m text.Measurer, opt Options) Result {
	snapScene(s) // every platform decides alike (det.go)
	Measure(s, m)
	PlaceFixed(s)
	s.Legend.Box = geom.Rect{}
	if m == nil {
		m = text.Default
	}
	if !s.CanvasFixed {
		defer LayoutLegend(s, m) // outside the drawing, once labels are placed
		return newSolver(s, m, opt).solve(geom.Rect{}, opt, true)
	}
	share := s.Knob(scene.KnobLegendColumnsShare)
	w, h, ok := legendSize(s, m, share, s.Knob(scene.KnobLegendTallShare))
	if !ok {
		return newSolver(s, m, opt).solve(geom.Rect{}, opt, true)
	}
	corner := s.Legend.Corner
	if corner == "" {
		corner = scene.SE
	}
	places := legendPlaces(s, w, h, corner, legendTries)
	// A legend that covers stations wherever it goes may spread wider,
	// in more columns however short it is, when that frees them.
	if wide := s.Knob(scene.KnobLegendColumnsShareCrowded); wide > share && legendCostAt(s, places[0]) >= legendNodeCost {
		cols, cw, wr := s.Legend.Columns, s.Legend.ColumnWidth, s.Legend.Wrapped
		w2, h2, _ := legendSize(s, m, wide, 0)
		if p2 := legendPlaces(s, w2, h2, corner, legendTries); legendCostAt(s, p2[0]) < legendCostAt(s, places[0])-1e-6 {
			places, w, h = p2, w2, h2
		} else {
			s.Legend.Columns, s.Legend.ColumnWidth, s.Legend.Wrapped = cols, cw, wr
		}
	}
	before := s.Canvas.H()
	if band, ok := legendBand(s, places[0], w, h, corner); ok {
		// the legend's own band: the solver sees the grown canvas
		sv := newSolver(s, m, opt)
		sv.band = true
		s.Legend.Box = band
		res := sv.solve(band, opt, true)
		res.Band = s.Canvas.H() - before
		return res
	}
	sv := newSolver(s, m, opt)
	best := sv.legendChoice(places)
	s.Legend.Box = places[best]
	res := sv.solve(places[best], opt, true)
	res.LegendCovers = legendCovers(s, places[best])
	return res
}

// legendChoice picks among the legend's places the one that takes
// least from the names: first the fewest names left with no place free
// of fixed obstacles, then the least share of such places taken, then
// the earlier place. It looks only at what lies under each place, so a
// station added far from the legend does not move it (comparing whole
// solves did: a name more or less placed anywhere could flip the
// choice and with it every label).
func (sv *solver) legendChoice(places []geom.Rect) int {
	best, bestShut, bestTaken := 0, 0, 0.0
	for i, p := range places {
		shut, taken := 0, 0.0
		for _, it := range sv.items {
			free, kept := 0, 0
			for _, c := range it.cands {
				if c.baseHard != "" || c.drop {
					continue
				}
				free++
				if p.Overlap(c.box) == 0 {
					kept++
				}
			}
			if free > 0 {
				if kept == 0 {
					shut++
				}
				taken += float64(free-kept) / float64(free)
			}
		}
		if i == 0 || shut < bestShut || (shut == bestShut && taken < bestTaken-1e-6) {
			best, bestShut, bestTaken = i, shut, taken
		}
	}
	return best
}

// newSolver measures nothing: the labels must be measured. It finds
// every label's candidates and their costs against everything fixed
// but the legend.
func newSolver(s *scene.Scene, m text.Measurer, opt Options) *solver {
	sv := &solver{s: s, m: m, w: DefaultWeights, gap: opt.Gap, noSlide: opt.NoSlide,
		noLeader: opt.NoLeader || !s.KnobOn(scene.KnobLeaders)}
	// The ladder's weights are style properties.
	sv.w.Leader = s.Knob(scene.KnobLeaderCost)
	sv.w.DropMinor = s.Knob(scene.KnobDropMinorCost)
	sv.w.DropNormal = s.Knob(scene.KnobDropNormalCost)
	sv.along = s.Knob(scene.KnobAlong)
	if opt.Weights != nil {
		sv.w = *opt.Weights
	}
	if sv.gap <= 0 {
		sv.gap = 3
	}
	if f := s.Fit; f != nil && f.Spacing {
		sv.gap *= s.Knob(scene.KnobSpacing)
	}
	sv.setup()
	return sv
}

// solve places the movable labels with the legend at lb (empty: none
// inside the canvas); write puts the placement on the labels.
func (sv *solver) solve(lb geom.Rect, opt Options, write bool) Result {
	passes := opt.Passes
	if passes <= 0 {
		passes = 30
	}
	sv.withLegend(lb)
	sv.stamp = 1
	sv.movedAt = make([]int, len(sv.items))
	sv.searchedAt = make([]int, len(sv.items))
	res := Result{Labels: len(sv.items)}
	if len(sv.items) == 0 {
		return res
	}
	sv.greedy()
	res.GreedyScore = sv.total()
	if !opt.GreedyOnly {
		search := func(limit int) {
			for n := 0; n < limit && !closed(opt.Done); n++ {
				res.Passes++
				moved := sv.singlePass()
				pairs := sv.pairPass()
				if verifyFull != nil {
					verifyFull(sv)
				}
				res.Moves += moved
				res.PairMoves += pairs
				if moved == 0 && pairs == 0 {
					break
				}
			}
		}
		search(passes)
		// The last resort before a collision: names beside a box still in
		// conflict get places further out, with a leader line, and the
		// search goes on. Only those names: leader places reach far, and
		// offered to every name they would make every name everyone's
		// neighbour.
		if sv.offerLeaders() {
			search(passes)
		}
	}
	res.Score = sv.total()
	if write {
		for _, it := range sv.items {
			c := it.cands[it.cur]
			l := it.ref.Label
			l.Box, l.Dir, l.Placed, l.Dropped, l.Leader, l.Angle = c.box, c.dir, !c.drop, c.drop, c.leader, c.angle
			v := it.vars[c.wrap]
			l.Wrap = v.wrap
			v.set(l)
		}
	}
	for i, it := range sv.items {
		c := it.cands[it.cur]
		if c.drop {
			res.Dropped = append(res.Dropped, Unplaced{Name: it.ref.Name(), Owner: it.ref.Owner(), Reason: strings.Join(sv.inTheWay(i, sv.bestOwn(i)), ", ")})
		}
		if c.leader != nil {
			res.Leaders++
		}
	}
	for i, it := range sv.items {
		if why, ok := sv.moved(i); ok {
			res.Moved = append(res.Moved, Unplaced{Name: it.ref.Name(), Owner: it.ref.Owner(), Reason: why})
		}
	}
	for i := range sv.items {
		if d, ok := sv.displaced(i); ok {
			res.Displaced = append(res.Displaced, d)
		}
	}
	for i, it := range sv.items {
		if why := sv.blame(i); why != "" {
			res.Unplaced = append(res.Unplaced, Unplaced{Name: it.ref.Name(), Owner: it.ref.Owner(), Reason: why})
		}
	}
	return res
}

// legendWeight is what covering the legend costs, per covered fraction.
func (sv *solver) legendWeight() float64 {
	if sv.band {
		return sv.w.LegendOverlap
	}
	return sv.w.LabelOverlap
}

// withLegend sets every candidate's fixed cost to the cost without a
// legend plus that of a legend at lb.
func (sv *solver) withLegend(lb geom.Rect) {

	if !lb.Empty() {
		lb = SnapRect(lb)
	}
	sv.legend = lb
	for _, it := range sv.items {
		it.free = 0
		for i := range it.cands {
			c := &it.cands[i]
			c.static, c.hard = c.base, c.baseHard
			if !lb.Empty() {
				c.static += gapCost(lb, c.box, it.fs, sv.w.Clearance)
				if ov := lb.Overlap(c.box); ov > 0 {
					c.static += float64(ov/math.Max(c.box.Area(), 1)) * sv.legendWeight()
					if c.hard == "" {
						c.hard = "the legend"
					}
				}
				c.static = Q(c.static)
			}
			if c.hard == "" {
				it.free++
			}
		}
	}
}

func (sv *solver) setup() {
	s := sv.s
	sv.fixed = s.CanvasFixed
	sv.canvas = s.Canvas
	sv.attribution = AttributionBox(s, sv.m)
	for _, n := range s.Nodes {
		if n.Positioned && !n.Anchor {
			sv.nodes = append(sv.nodes, n)
			if sv.canvas.Empty() {
				sv.canvas = sv.canvas.Union(n.Bounds())
			}
		}
	}
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 {
			p = snapPath(p)
			sv.paths = append(sv.paths, p)
			sv.pedges = append(sv.pedges, e)
			sv.pwidth = append(sv.pwidth, StrokeOf(s, e))
			sv.pbounds = append(sv.pbounds, p.Bounds())
		}
	}
	sv.abounds = map[*scene.Area]geom.Rect{}
	for _, a := range s.Areas {
		sv.abounds[a] = a.Bounds()
	}
	index := map[*scene.Label]int{}
	for _, r := range s.Labels() {
		if !r.Kind.Movable() {
			if r.Label.Placed {
				sv.fixedL = append(sv.fixedL, r)
			}
			continue
		}
		r.Label.Wrap, r.Label.Angle = "", 0
		it := &item{ref: r, fs: FontOf(r.Style).Size}
		it.area = math.Max(r.Label.Size.X*r.Label.Size.Y, 1)
		it.vars = sv.variants(r)
		for vi := range it.vars {
			for _, c := range sv.candidates(r, it.vars[vi].size) {
				c.wrap = vi
				if vi > 0 {
					c.static += sv.w.Wrap
				}
				it.cands = append(it.cands, c)
			}
		}
		if len(it.cands) == 0 {
			continue
		}
		for i := range it.cands {
			c := &it.cands[i]
			c.box = SnapRect(c.box)
			if c.leader != nil {
				c.leader = snapPath(c.leader)
			}
			c.own = c.static
			sv.scoreStatic(it, c, nil)
			c.static, c.own = Q(c.static), Q(c.own)
			it.cands[i].base, it.cands[i].baseHard = it.cands[i].static, it.cands[i].hard
			it.reach = it.reach.Union(it.cands[i].box)
			if it.cands[i].hard == "" {
				it.free++
			}
		}
		if cost, ok, forced := sv.dropCost(r); forced {
			it.cands = []cand{{drop: true, base: 0}} // detail has given: the name goes
			it.reach, it.free = geom.Rect{}, 0
		} else if ok {
			cost = Q(cost)
			it.cands = append(it.cands, cand{drop: true, static: cost, own: cost, base: cost})
		}
		index[r.Label] = len(sv.items)
		sv.items = append(sv.items, it)
	}
	for i, a := range sv.items {
		for j, b := range sv.items {
			if i != j && a.reach.Overlap(b.reach) > 0 {
				a.near = append(a.near, j)
			}
		}
	}
	// Neighbours for side consistency: outside labels of nodes joined by
	// an edge (consecutive stops of a line, a chain of boxes).
	for _, e := range s.Edges {
		a, b := s.Node(e.From), s.Node(e.To)
		if a == nil || b == nil || a.XLabel == nil || b.XLabel == nil {
			continue
		}
		ia, oka := index[a.XLabel]
		ib, okb := index[b.XLabel]
		if oka && okb && ia != ib {
			sv.items[ia].nbrs = appendOnce(sv.items[ia].nbrs, ib)
			sv.items[ib].nbrs = appendOnce(sv.items[ib].nbrs, ia)
		}
	}
}

func appendOnce(xs []int, x int) []int {
	for _, y := range xs {
		if y == x {
			return xs
		}
	}
	return append(xs, x)
}

// dropCost is the cost of leaving label r out, whether it may be left
// out at all, and whether it must be: as far as the scene's fitting has
// given (scene.MayDrop); a Major or Key label never.
func (sv *solver) dropCost(r scene.LabelRef) (cost float64, ok, forced bool) {
	imp := r.Label.Importance
	if imp >= scene.Major {
		return 0, false, false
	}
	may, forced := sv.s.MayDrop(imp, r.Kind == scene.NodeOutside)
	if !may {
		return 0, false, false
	}
	if imp <= scene.Minor {
		return sv.w.DropMinor, true, forced
	}
	return sv.w.DropNormal, true, forced
}

// bestOwn is item i's candidate of least own cost, the first on a tie:
// where its label would go were nothing else on the map.
func (sv *solver) bestOwn(i int) int {
	it := sv.items[i]
	best := -1
	for ci, c := range it.cands {
		if c.drop {
			continue
		}
		if best < 0 || c.own < it.cands[best].own-tieEps {
			best = ci
		}
	}
	return max(best, 0)
}

// nodePreference is the order of sides for a label beside a node, from
// cartographic practice for horizontal text: right first, then the
// right-hand corners, then left, then above and below.
var nodePreference = map[scene.Compass]float64{
	scene.E: 0, scene.NE: 1, scene.SE: 1.5, scene.W: 2, scene.NW: 2.5, scene.SW: 3, scene.N: 3.5, scene.S: 4,
}

// variants are the ways to set a label: as written and, for a name
// beside a station or a hub or an area name, broken over two lines at
// the space or hyphen where the lines come out most even.
func (sv *solver) variants(r scene.LabelRef) []variant {
	l := r.Label
	out := []variant{{block: block{size: l.Size, ascent: l.Ascent, lineHeight: l.LineHeight,
		subTop: l.SubTop, subSize: l.SubSize, badgeTop: l.BadgeTop, badgeSize: l.BadgeSize, badgeWidths: l.BadgeWidths}}}
	if !r.Kind.Beside() && r.Kind != scene.AreaName {
		return out
	}
	lines := l.Lines()
	f := FontOf(r.Style)
	best, bestW := "", math.Inf(1)
	// Break at a space (dropped) or after a hyphen (kept).
	runes := []rune(lines[0])
	for i, c := range runes {
		var a, b string
		switch {
		case c == ' ':
			a, b = string(runes[:i]), string(runes[i+1:])
		case c == '-' && i > 0 && i < len(runes)-1:
			a, b = string(runes[:i+1]), string(runes[i+1:])
		default:
			continue
		}
		a, b = strings.TrimSpace(a), strings.TrimSpace(b)
		if a == "" || b == "" {
			continue
		}
		w := math.Max(sv.m.Measure(a, f).Width, sv.m.Measure(b, f).Width)
		if w < bestW-1e-9 {
			best, bestW = a+"\n"+b, w
		}
	}
	if best == "" {
		return out
	}
	wrapped := strings.Join(append([]string{best}, lines[1:]...), "\n")
	b := measureBlock(sv.m, strings.Split(wrapped, "\n"), l, f, sv.s.TypeFloor())
	if b.size.X >= l.Size.X-0.5 {
		return out
	}
	return append(out, variant{wrap: wrapped, block: b})
}

// sideOrder is the preference rank of each compass side for a label
// beside a box: the hint's Prefer list, else Dir first, else the
// cartographic order.
func sideOrder(h scene.LabelHint) map[scene.Compass]float64 {
	out := map[scene.Compass]float64{}
	if len(h.Prefer) > 0 {
		rank := 0.0
		if h.Dir != "" && h.Dir != scene.C {
			out[h.Dir] = 0
			rank = 1
		}
		for _, d := range h.Prefer {
			if _, ok := out[d]; !ok {
				out[d] = rank
				rank++
			}
		}
		for _, d := range scene.Compass8 {
			if _, ok := out[d]; !ok {
				out[d] = rank + 2 + nodePreference[d]
			}
		}
		return out
	}
	for d, p := range nodePreference {
		out[d] = p
		if h.Dir != "" && h.Dir != scene.C {
			if d == h.Dir {
				out[d] = 0
			} else {
				out[d] += 2
			}
		}
	}
	return out
}

// RingsEm are the gaps of the candidate rings beyond the first (the
// solver's Gap), in font sizes: the displacement budget of a name
// beside a station. The last stays inside the label_far distance
// (check.Options.FarFactor, 2.5 font sizes), so a name never goes
// further than the check allows, whatever its height (a name with a
// sublabel used to go out by its height, 30 pt and more).
var RingsEm = []float64{0.6, 1.4, 2.2}

// rings are the gaps from the anchor of the candidate rings for a label
// in font size fs, none further than label.reach font sizes.
func (sv *solver) rings(fs float64) []float64 {
	out := []float64{sv.gap}
	reach := math.Min(sv.s.Knob(scene.KnobReach), farEm)
	for _, r := range RingsEm {
		g := sv.gap + r*fs
		if g > reach*fs {
			g = reach * fs
		}
		if g > out[len(out)-1]+0.5 {
			out = append(out, g)
		}
	}
	return out
}

// farEm is the label_far distance in font sizes (check's default).
const farEm = 2.4

// offerLeaders gives every name beside a box that is still in conflict
// its leader candidates (once per solver: a later solve with another
// legend place keeps them), and reports whether any were added.
func (sv *solver) offerLeaders() bool {
	if sv.noLeader {
		return false
	}
	var grown []int
	for i, it := range sv.items {
		if it.leadered || !leaderable(it.ref) || sv.hardConflict(i) == "" || it.ref.Label.NoLeader {
			continue
		}
		it.leadered = true
		a := it.ref.AnchorBox()
		if regionName(it.ref) {
			// a region's name that has no place on it: a leader from its
			// pole of inaccessibility (the anchor), inside it
			a = geom.Centered(*it.ref.Area.Anchor, 1, 1)
		}
		if a.Empty() {
			continue
		}
		n := len(it.cands)
		// A leader is the last resort before a name is taken for another
		// station's: for a name that gets leader places, each of its
		// places nearer another node than its own (Ambiguity, reported as
		// label_unplaced) costs a leader more, so a free leader place
		// beats it. Ambiguity cost what a leader does, and the least
		// curve of a line nearby decided between an error and a clean
		// leader (lisbon-metro's Campo Grande at 252 pt in flowline).
		// Collisions with nodes and names already cost more than a
		// leader where they are large, and cheap where they are slight,
		// which a fit mends better by giving way than a leader does.
		for ci := range it.cands {
			c := &it.cands[ci]
			if c.ambiguous && !c.drop {
				c.base = Q(c.base + sv.w.Leader)
				c.static = Q(c.static + sv.w.Leader)
			}
		}
		for vi := range it.vars {
			for _, c := range sv.leaders(a, it.vars[vi].size.X, it.vars[vi].size.Y, it.fs, sideOrder(it.ref.Label.Hint)) {
				c.wrap = vi
				if vi > 0 {
					c.static += sv.w.Wrap
				}
				c.box, c.leader = SnapRect(c.box), snapPath(c.leader)
				c.own = c.static
				sv.scoreStatic(it, &c, nil)
				c.static, c.own = Q(c.static), Q(c.own)
				c.base, c.baseHard = c.static, c.hard
				if !sv.legend.Empty() {
					c.static += gapCost(sv.legend, c.box, it.fs, sv.w.Clearance)
					if ov := sv.legend.Overlap(c.box); ov > 0 {
						c.static += float64(ov/math.Max(c.box.Area(), 1)) * sv.legendWeight()
						if c.hard == "" {
							c.hard = "the legend"
						}
					}
					c.static = Q(c.static)
				}
				it.reach = it.reach.Union(c.box)
				it.cands = append(it.cands, c)
			}
		}
		if len(it.cands) > n {
			grown = append(grown, i)
		}
	}
	for _, i := range grown {
		a := sv.items[i]
		sv.stamp++
		sv.movedAt[i] = sv.stamp // new candidates: search it again
		for j, b := range sv.items {
			if i != j && a.reach.Overlap(b.reach) > 0 {
				a.near = appendOnce(a.near, j)
				b.near = appendOnce(b.near, i)
			}
		}
	}
	return len(grown) > 0
}

// leaderable reports whether r may be set off on a leader: a name
// beside a box, or a region's name.
func leaderable(r scene.LabelRef) bool { return r.Kind.Beside() || regionName(r) }

// regionName reports whether r is the name of a region, a group of
// regions or a sector with an anchor: such a name that finds no place
// on its area is offered leader places from the anchor.
func regionName(r scene.LabelRef) bool {
	a := r.Area
	return r.Kind == scene.AreaName && a != nil && a.Anchor != nil && (a.Region || len(a.Members) > 0 || a.SectorOf != "")
}

// LeaderEm are the distances beyond farEm, in font sizes, at which a
// name beside a box may be set with a leader line to it.
var LeaderEm = []float64{1.5, 3, 4.5}

// leaders makes the candidates with a leader line: the compass places
// beyond the last ring, each with a line from the anchor's edge to the
// near side of the name.
func (sv *solver) leaders(a geom.Rect, w, h, fs float64, pref map[scene.Compass]float64) []cand {
	if sv.noLeader {
		return nil
	}
	var out []cand
	ac := a.Center()
	for _, em := range LeaderEm {
		g := sv.gap + (farEm+em)*fs
		for _, d := range scene.Compass8 {
			dx, dy := d.Vector()
			gg := g
			if dx != 0 && dy != 0 {
				gg = g * 0.71
			}
			x := ac.X - w/2 + dx*(a.W()/2+gg+w/2)
			y := ac.Y - h/2 + dy*(a.H()/2+gg+h/2)
			box := geom.R(x, y, w, h)
			end := geom.Pt(math.Max(box.Min.X, math.Min(ac.X, box.Max.X)), math.Max(box.Min.Y, math.Min(ac.Y, box.Max.Y)))
			u := end.Sub(ac)
			if u.Len() < 1e-9 {
				continue
			}
			u = u.Scale(1 / u.Len())
			// From the anchor box's edge along the way to the name.
			t := math.Inf(1)
			if math.Abs(u.X) > 1e-9 {
				t = math.Min(t, a.W()/2/math.Abs(u.X))
			}
			if math.Abs(u.Y) > 1e-9 {
				t = math.Min(t, a.H()/2/math.Abs(u.Y))
			}
			start := ac.Add(u.Scale(t + 1))
			c := cand{box: box, dir: d, leader: geom.Polyline{start, end}}
			c.static = sv.w.Leader + pref[d]*sv.w.Preference + em*sv.w.Distance
			out = append(out, c)
		}
	}
	return out
}

// inside is candidate c slid back onto a fixed canvas when it runs past
// the edge across its side (a name above a station at the map's rim,
// wider than the room to the edge): above or below, sideways by up to
// half its width; beside, up or down by up to half its height, so it
// still faces its station. ok is false when c is on the canvas, or no
// such slide brings it on.
func (sv *solver) inside(c cand, dx, dy, w, h float64) (cand, bool) {
	if !sv.fixed || sv.canvas.Empty() {
		return c, false
	}
	b, k := c.box, sv.canvas
	var sl geom.Point
	if dy != 0 {
		switch {
		case b.Min.X < k.Min.X:
			sl.X = k.Min.X - b.Min.X
		case b.Max.X > k.Max.X:
			sl.X = k.Max.X - b.Max.X
		}
		if math.Abs(sl.X) > w/2 {
			return c, false
		}
	} else {
		switch {
		case b.Min.Y < k.Min.Y:
			sl.Y = k.Min.Y - b.Min.Y
		case b.Max.Y > k.Max.Y:
			sl.Y = k.Max.Y - b.Max.Y
		}
		if math.Abs(sl.Y) > h/2 {
			return c, false
		}
	}
	if sl == (geom.Point{}) {
		return c, false
	}
	c.box = b.Translate(sl)
	c.static += 0.5 * sv.w.Preference
	return c, true
}

// around makes the compass candidates on rings around box a.
func (sv *solver) around(a geom.Rect, w, h, fs float64, pref map[scene.Compass]float64) []cand {
	var out []cand
	for ring, g := range sv.rings(fs) {
		for _, d := range scene.Compass8 {
			dx, dy := d.Vector()
			gg := g
			if dx != 0 && dy != 0 {
				gg = g * 0.71
			}
			var x, y float64
			switch dx {
			case 1:
				x = a.Max.X + gg
			case -1:
				x = a.Min.X - gg - w
			default:
				x = a.Center().X - w/2
			}
			switch dy {
			case 1:
				y = a.Max.Y + gg
			case -1:
				y = a.Min.Y - gg - h
			default:
				y = a.Center().Y - h/2
			}
			c := cand{box: geom.R(x, y, w, h), dir: d}
			c.static = pref[d]*sv.w.Preference + (g-sv.gap)/math.Max(fs, 1)*sv.w.Distance
			out = append(out, c)
			if in, ok := sv.inside(c, dx, dy, w, h); ok {
				out = append(out, in)
			}
			if ring > 0 || sv.noSlide {
				continue
			}
			// Slid along the side: above or below, a third of the width
			// either way; beside, half the height up or down.
			var slides []geom.Point
			switch {
			case dy != 0 && dx == 0:
				slides = []geom.Point{{X: -w / 3}, {X: w / 3}}
			case dx != 0 && dy == 0:
				// Clear of a line through the station along the side, not
				// with the box's edge on it.
				sl := h/2 + sv.gap
				slides = []geom.Point{{Y: -sl}, {Y: sl}}
			}
			for _, sl := range slides {
				sc := c
				sc.box = c.box.Translate(sl)
				sc.static += 0.5 * sv.w.Preference
				out = append(out, sc)
			}
		}
	}
	return out
}

func (sv *solver) candidates(r scene.LabelRef, size geom.Point) []cand {
	l := r.Label
	w, h := size.X, size.Y
	if w <= 0 || h <= 0 {
		return nil
	}
	var out []cand
	switch r.Kind {
	case scene.NodeOutside, scene.GroupOutside:
		a := r.AnchorBox()
		if a.Empty() || (r.Node != nil && !r.Node.Positioned) {
			return nil
		}
		out = sv.around(a, w, h, FontOf(r.Style).Size, sideOrder(l.Hint))
		if l.Hint.HasOffset {
			c := geom.Centered(a.Center().Add(l.Hint.Offset), w, h)
			out = append(out, cand{box: c, dir: dirOf(a.Center(), c.Center())})
		}
	case scene.AreaName:
		out = sv.areaCandidates(r.Area, w, h, FontOf(r.Style).Size)
	case scene.EdgeMiddle, scene.EdgeHead, scene.EdgeTail:
		p := sv.s.EdgePath(r.Edge)
		if len(p) < 2 {
			return nil
		}
		ts := []float64{0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8}
		switch r.Kind {
		case scene.EdgeHead:
			ts = []float64{0.9, 0.82, 0.74}
		case scene.EdgeTail:
			ts = []float64{0.1, 0.18, 0.26}
		}
		for rank, t := range ts {
			pt, d := p.At(t)
			straight := 0.0
			if deg, ok := AlongAngle(d); r.Kind == scene.EdgeMiddle && sv.along >= 2 && ok && deg != 0 {
				straight = 2 * sv.w.Preference // set along the edge here, rather (alongEdge)
			}
			n := geom.Pt(-d.Y, d.X)
			for side, sgn := range []float64{1, -1} {
				nn := n.Scale(sgn)
				half := math.Abs(nn.X)*w/2 + math.Abs(nn.Y)*h/2
				c := pt.Add(nn.Scale(sv.gap + half))
				box := geom.Centered(c, w, h)
				out = append(out, cand{box: box, dir: dirOf(pt, c),
					static: (float64(rank)+0.25*float64(side))*sv.w.Preference + straight})
			}
		}
		if r.Kind == scene.EdgeMiddle && sv.along >= 2 {
			out = append(out, sv.alongEdge(p, w, h, ts)...)
		}
		if l.Hint.HasOffset {
			// For edges the hint offset is absolute (Graphviz's lp),
			// relative to the canvas origin.
			hc := cand{box: geom.Centered(l.Hint.Offset, w, h), dir: scene.C}
			if r.Kind == scene.EdgeMiddle && sv.along >= 2 {
				hc.static = 2 * sv.w.Preference // the engine's place is straight
			}
			out = append(out, hc)
		}
	}
	if l.Hint.HasOffset && r.Kind != scene.AreaName {
		var target geom.Point
		if r.Kind.Beside() {
			target = r.AnchorBox().Center().Add(l.Hint.Offset)
		} else {
			target = l.Hint.Offset
		}
		fs := math.Max(FontOf(r.Style).Size, 1)
		for i := range out {
			d := out[i].box.Center().Dist(target)
			out[i].static += d / fs * sv.w.Hint
			if r.Kind.Beside() && d > hintNear {
				// An offset is where the name goes, unless it would
				// collide there (docs/MAPS.md, "Offsets").
				out[i].static += sv.w.HintMiss
			}
		}
	}
	return out
}

// hintNear is how near its hinted offset, in points, a label counts as
// placed there.
const hintNear = 0.5

// offConflict is the fraction of an area name off its own area beyond
// which it counts as a conflict: a fifth, well before the area: and
// water: assertions fail ("mostly off it"), so the pair search gets to
// a name being pushed off before it is pushed off for good. Cover is
// counted in 36ths, so the fraction never equals it.
const offConflict = 0.2

// OffConflict is offConflict for the checks: an area's name more than
// this fraction off its own area is not on it.
const OffConflict = offConflict

// areaCandidates places an area's name: around its anchor when it has
// one (centred on it first, then the compass points), else at points
// inside the area where the whole name fits, the most central first.
func (sv *solver) areaCandidates(a *scene.Area, w, h, fs float64) []cand {
	l := a.Label
	if a.Anchor != nil {
		at := *a.Anchor
		if l.Hint.HasOffset {
			at = at.Add(l.Hint.Offset)
		}
		out := []cand{{box: geom.Centered(at, w, h), dir: scene.C}}
		for _, c := range sv.around(geom.Rect{Min: at, Max: at}, w, h, fs, sideOrder(l.Hint)) {
			c.static += sv.w.Preference
			out = append(out, c)
		}
		on := sv.onArea(a, at, w, h, fs)
		out = append(out, on...)
		// places centred across its own feature, turned to follow it
		// where it bends (a river narrower than the name is high holds
		// no place wholly on it)
		if home := homeArea(sv.s, scene.LabelRef{Kind: scene.AreaName, Area: a}); home != nil && sv.along >= 1 {
			out = append(out, sv.alongArea(home, at, w, h, fs)...)
		}
		return out
	}
	b := a.Bounds()
	if b.Empty() {
		return nil
	}
	if l.Hint.HasOffset {
		return []cand{{box: geom.Centered(b.Center().Add(l.Hint.Offset), w, h), dir: scene.C}}
	}
	type spot struct {
		box  geom.Rect
		room float64
	}
	var spots []spot
	step := math.Max(h, math.Min(b.W(), b.H())/24)
	for y := b.Min.Y + h/2; y <= b.Max.Y-h/2; y += step {
		for x := b.Min.X + w/2; x <= b.Max.X-w/2; x += step {
			box := geom.Centered(geom.Pt(x, y), w, h)
			if areaCover(a, box, 5) < 0.97 {
				continue
			}
			// Room: how much of a box twice the size is still the area.
			spots = append(spots, spot{box, areaCover(a, box.Inset(-h), 5)})
		}
	}
	sort.SliceStable(spots, func(i, j int) bool { return spots[i].room > spots[j].room })
	if len(spots) > 40 {
		spots = spots[:40]
	}
	var out []cand
	for i, sp := range spots {
		out = append(out, cand{box: sp.box, dir: scene.C, static: float64(i) * 0.02 * sv.w.Preference})
	}
	if len(out) == 0 {
		out = append(out, cand{box: geom.Centered(b.Center(), w, h), dir: scene.C})
	}
	return out
}

// AreaReachEm is how far, in font sizes, an area's name may go from its
// anchor to find a place wholly on its own area: inside the label_far
// distance for area names (twice check.Options.FarFactor).
const AreaReachEm = 4.0

// onAreaMax is how many places wholly on its area an anchored name is
// offered, the nearest its anchor first.
const onAreaMax = 24

// onArea are places for the name of area a, anchored at at, that lie
// wholly on its own area (off the water, for a land feature named by
// part of it) within AreaReachEm of the anchor, the nearest first: when
// lines, stations or other names take the places around the anchor,
// the name moves along its own area, not off it.
func (sv *solver) onArea(a *scene.Area, at geom.Point, w, h, fs float64) []cand {
	home := homeArea(sv.s, scene.LabelRef{Kind: scene.AreaName, Area: a})
	if home == nil {
		return nil
	}
	type spot struct {
		box geom.Rect
		gap float64
	}
	reach := AreaReachEm * fs
	step := math.Max(fs/2, 1)
	var spots []spot
	for dy := -reach - h/2; dy <= reach+h/2; dy += step {
		for dx := -reach - w/2; dx <= reach+w/2; dx += step {
			b := geom.Centered(at.Add(geom.Pt(dx, dy)), w, h)
			g := b.DistToPoint(at)
			if g > reach || offArea(a, home, b) > 0 {
				continue
			}
			spots = append(spots, spot{b, g})
		}
	}
	sort.SliceStable(spots, func(i, j int) bool { return spots[i].gap < spots[j].gap-tieEps })
	if len(spots) > onAreaMax {
		spots = spots[:onAreaMax]
	}
	out := make([]cand, len(spots))
	for i, sp := range spots {
		out[i] = cand{box: sp.box, dir: dirOf(at, sp.box.Center()),
			static: sv.w.Preference + sp.gap/math.Max(fs, 1)*sv.w.Distance}
	}
	return out
}

// areaCover is the fraction of r inside the area (even–odd over its
// rings), sampled on an n×n grid.
func areaCover(a *scene.Area, r geom.Rect, n int) float64 {
	if len(a.Rings) == 0 || r.Overlap(a.Bounds()) == 0 {
		return 0
	}
	in := 0
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			p := geom.Pt(r.Min.X+r.W()*(float64(i)+0.5)/float64(n), r.Min.Y+r.H()*(float64(j)+0.5)/float64(n))
			if a.Contains(p) {
				in++
			}
		}
	}
	return float64(in) / float64(n*n)
}

// dirOf is the compass side of b as seen from a.
func dirOf(a, b geom.Point) scene.Compass {
	d := b.Sub(a)
	if d.Len() < 1e-9 {
		return scene.C
	}
	ang := math.Atan2(-d.Y, d.X) * 180 / math.Pi // 0 = east, counter-clockwise
	i := int(math.Floor((ang+22.5)/45)) & 7
	return []scene.Compass{scene.E, scene.NE, scene.N, scene.NW, scene.W, scene.SW, scene.S, scene.SE}[i]
}

// scoreStatic adds the cost of everything that does not move: nodes,
// edges, fixed labels, areas and the canvas. With why set it scores
// nothing and names, in that order, each thing in the way there.
func (sv *solver) scoreStatic(it *item, c *cand, why func(string)) {
	if why != nil {
		cc := *c
		cc.static, cc.own, cc.hard = 0, 0, ""
		c = &cc
	}
	if c.drop {
		return
	}
	b := c.box
	area := math.Max(b.Area(), 1)
	var corners []geom.Point // the turned text, when turned
	sz := it.vars[c.wrap].size
	if c.angle != 0 {
		corners = turnedCorners(b.Center(), sz.X, sz.Y, c.angle)
		area = math.Max(float64(sz.X*sz.Y), 1)
	}
	overlap := func(o geom.Rect) float64 {
		ov := o.Overlap(b)
		if ov > 0 && corners != nil {
			ov = polyOverlap(corners, rectCorners(o))
		}
		return ov
	}
	r := it.ref
	own := -1.0
	members := map[*scene.Node]bool{}
	switch r.Kind {
	case scene.NodeOutside:
		own = b.DistToPoint(r.Node.Pos)
		members[r.Node] = true
	case scene.GroupOutside:
		own = math.Inf(1)
		for _, m := range r.Group.Members {
			if n := sv.s.Node(m); n != nil && n.Positioned {
				members[n] = true
				own = math.Min(own, b.DistToPoint(n.Pos))
			}
		}
	}
	if c.leader != nil {
		// The leader says whose name it is; it must not cross a node,
		// and each line it crosses costs a little.
		own = -1
		for _, n := range sv.nodes {
			if !members[n] && leaderMeets(c.leader, n.Bounds()) {
				c.static += 0.5 * sv.w.NodeOverlap
				if c.hard == "" {
					c.hard = "node " + n.ID
				}
				if why != nil {
					why("node " + n.ID)
				}
			}
		}
		for k, p := range sv.paths {
			if meets(sv.pbounds[k], c.leader.Bounds()) && crosses(c.leader, p) {
				c.static += 0.25 * sv.w.EdgeCross
			}
		}
	}
	for _, n := range sv.nodes {
		if own >= 0 && !members[n] && b.DistToPoint(n.Pos) <= own {
			// A reader would take the label for n's: it must be nearer
			// its own node's centre than any other node's.
			c.static += sv.w.Ambiguity
			c.ambiguous = true
			if c.hard == "" {
				c.hard = "the room of node " + n.ID + " (nearer to it than to its own)"
			}
			if why != nil {
				why("node " + n.ID)
			}
		}
		if ov := overlap(n.Bounds()); ov > 0 {
			f := ov / area
			c.static += f * sv.w.NodeOverlap
			if f > 0.02 {
				if c.hard == "" {
					c.hard = "node " + n.ID
				}
				if why != nil {
					why("node " + n.ID)
				}
			}
		}
	}
	for _, g := range sv.s.Groups {
		if g.Kind != "hub" || g.Bounds.Empty() {
			continue
		}
		if ov := overlap(g.Bounds); ov > 0 {
			f := ov / area
			c.static += f * sv.w.NodeOverlap
			if f > 0.02 {
				if c.hard == "" {
					c.hard = "hub " + g.ID
				}
				if why != nil {
					why("hub " + g.ID)
				}
			}
		}
	}
	for _, f := range sv.fixedL {
		gc := gapCost(f.Label.Box, b, math.Min(it.fs, FontOf(f.Style).Size), sv.w.Clearance)
		c.static += gc
		ov := overlap(f.Label.Box)
		if f.Label.Angle != 0 && ov > 0 {
			fl := scene.Label{Box: b, Size: sz, Angle: c.angle}
			ov = Overlap(f.Label, &fl)
		}
		fr := ov / math.Min(area, math.Max(f.Label.Box.Area(), 1))
		if ov > 0 {
			c.static += fr * sv.w.LabelOverlap
			if c.hard == "" && fr > 0.02 {
				c.hard = "label " + f.Name()
			}
		}
		if why != nil && (gc > 0 || fr > 0.02) {
			why("label " + f.Name())
		}
	}
	h := math.Max(b.H(), 1)
	v := it.vars[c.wrap]
	lines := r.Label.Lines()
	if v.wrap != "" {
		lines = strings.Split(v.wrap, "\n")
	}
	ink := SnapRect(inkOf(b, v.ascent, lines, r.Label.Sub != "" || len(r.Label.Badges) > 0, it.fs))
	if corners != nil {
		// in the turned text's own frame
		ink = SnapRect(inkOf(geom.Centered(b.Center(), sz.X, sz.Y), v.ascent, lines, r.Label.Sub != "" || len(r.Label.Badges) > 0, it.fs))
	}
	for k, p := range sv.paths {
		if !meets(sv.pbounds[k], b.Inset(-sv.pwidth[k]/2-1)) {
			continue
		}
		if corners != nil {
			p = turnPath(p, b.Center(), -c.angle)
		}
		if l := LineIn(p, 0, ink); l > LineInMin {
			c.static += sv.w.EdgeCross + l/h*sv.w.EdgeLength
		} else if LineIn(p, sv.pwidth[k], ink) > LineInMin {
			c.static += sv.w.EdgeTouch
		} else {
			continue
		}
		if why != nil {
			why("edge " + sv.pedges[k].ID)
		}
	}
	// The rest is the place's own: what kind of ground it is on, and
	// whether it is on the canvas.
	before := c.static
	home := homeArea(sv.s, r)
	for _, a := range sv.s.Areas {
		if a == home || (r.Kind == scene.AreaName && a == r.Area) {
			continue
		}
		cost := a.LabelCost
		if cost == 0 {
			cost = sv.w.Area
		}
		if !meets(sv.abounds[a], b) {
			continue
		}
		cover := areaCover(a, b, 4)
		if corners != nil {
			cover = turnedCover(a, b.Center(), sz.X, sz.Y, c.angle, 4)
		}
		c.static += math.Min(cover, 1) * cost
	}
	if home != nil && c.leader == nil { // a leader says whose name it is
		c.off = offArea(r.Area, home, b)
		if corners != nil {
			c.off = offTurned(r.Area, home, b.Center(), sz.X, sz.Y, c.angle)
		}
		c.static += c.off * sv.w.AreaOff
		if c.off > offConflict && regionName(r) {
			// a region's name mostly off it reads as its neighbour's:
			// charged a leader's cost, so a leader that says whose it
			// is wins over it
			c.static += sv.w.Leader
		}
	}
	if ov := overlap(sv.attribution); ov > 0 {
		c.static += ov / area * sv.w.LabelOverlap
		if c.hard == "" {
			c.hard = "the attribution"
		}
		if why != nil {
			why("the attribution")
		}
	}
	for _, k := range sv.s.KeepOut {
		if ov := overlap(k); ov > 0 {
			c.static += ov / area * sv.w.LabelOverlap
			if c.hard == "" {
				c.hard = "a panel"
			}
			if why != nil {
				why("a panel")
			}
		}
	}
	if !sv.canvas.Empty() {
		if out := sv.canvas.OutsideArea(b); out > OffCanvasSlack {
			if sv.fixed {
				c.static += out / area * sv.w.Canvas
				if c.hard == "" {
					c.hard = "the canvas edge"
				}
				if why != nil {
					why("the canvas edge")
				}
			} else {
				c.static += out / area * sv.w.CanvasSoft
			}
		}
	}
	c.own += c.static - before
}

// leaderMeets reports whether a leader line runs through box r.
func leaderMeets(l geom.Polyline, r geom.Rect) bool {
	if len(l) == 2 && (math.Max(l[0].X, l[1].X) < r.Min.X || math.Min(l[0].X, l[1].X) > r.Max.X ||
		math.Max(l[0].Y, l[1].Y) < r.Min.Y || math.Min(l[0].Y, l[1].Y) > r.Max.Y) {
		return false
	}
	for i := 0; i+1 < len(l); i++ {
		if geom.SegmentLengthIn(l[i], l[i+1], r) > 0.5 {
			return true
		}
	}
	return false
}

// crosses reports whether polylines a and b cross.
func crosses(a, b geom.Polyline) bool {
	for i := 0; i+1 < len(a); i++ {
		for j := 0; j+1 < len(b); j++ {
			if segmentsCross(a[i], a[i+1], b[j], b[j+1]) {
				return true
			}
		}
	}
	return false
}

// segmentsCross reports whether segments ab and cd cross properly.
func segmentsCross(a, b, c, d geom.Point) bool {
	o := func(p, q, r geom.Point) float64 { return float64((q.X-p.X)*(r.Y-p.Y)) - float64((q.Y-p.Y)*(r.X-p.X)) }
	d1, d2, d3, d4 := o(c, d, a), o(c, d, b), o(a, b, c), o(a, b, d)
	return ((d1 > 1e-9 && d2 < -1e-9) || (d1 < -1e-9 && d2 > 1e-9)) && ((d3 > 1e-9 && d4 < -1e-9) || (d3 < -1e-9 && d4 > 1e-9))
}

// offArea is the fraction of box b of area a's name that is off its own
// area: off home when a is home or the same kind as its home (a bay of
// the water), on home when not (a land feature named by part of the
// water, beside it).
func offArea(a, home *scene.Area, b geom.Rect) float64 {
	cover := Cover(home, b)
	if a.Kind != home.Kind {
		return cover
	}
	return 1 - cover
}

// Cover is the fraction of r inside area a (even–odd over its rings),
// sampled on a 6×6 grid: the one measure of "on the area" for the
// solver and the checks.
func Cover(a *scene.Area, r geom.Rect) float64 { return areaCover(a, r, 6) }

// OffArea is the fraction of the placed name of area a off its own area
// (for a land feature named by part of the water: on the water), and
// false when the name has no area of its own to be on.
func OffArea(s *scene.Scene, a *scene.Area) (float64, bool) {
	if a.Label == nil || !a.Label.Placed {
		return 0, false
	}
	home := homeArea(s, scene.LabelRef{Kind: scene.AreaName, Area: a})
	if home == nil {
		return 0, false
	}
	if l := a.Label; l.Angle != 0 {
		return offTurned(a, home, l.Box.Center(), l.Size.X, l.Size.Y, l.Angle), true
	}
	return offArea(a, home, a.Label.Box), true
}

// pairCost is the cost between item i at candidate ci and item j at cj.
func (sv *solver) pairCost(i, ci, j, cj int) float64 {
	a, b := sv.items[i], sv.items[j]
	ca, cb := &a.cands[ci], &b.cands[cj]
	if ca.drop || cb.drop {
		return 0
	}
	ba, bb := ca.box, cb.box
	small := math.Max(math.Min(ba.Area(), bb.Area()), 1)
	cost := 0.0
	// A leader through another name reads as a strike-through.
	if ca.leader != nil && leaderMeets(ca.leader, bb) {
		cost += 0.5 * sv.w.LabelOverlap
	}
	if cb.leader != nil && leaderMeets(cb.leader, ba) {
		cost += 0.5 * sv.w.LabelOverlap
	}
	// Apart by the least gap along an axis: neither overlap nor
	// clearance (the common case, decided without a square root).
	least := MinGap(math.Min(a.fs, b.fs))
	if ba.Min.X-bb.Max.X >= least || bb.Min.X-ba.Max.X >= least || ba.Min.Y-bb.Max.Y >= least || bb.Min.Y-ba.Max.Y >= least {
		return Q(cost)
	}
	if ov := ba.Overlap(bb); ov > 0 {
		if ca.angle != 0 || cb.angle != 0 {
			sa, sb := a.vars[ca.wrap].size, b.vars[cb.wrap].size
			ov = polyOverlap(turnedCorners(ba.Center(), sa.X, sa.Y, ca.angle), turnedCorners(bb.Center(), sb.X, sb.Y, cb.angle))
			small = math.Max(math.Min(float64(sa.X*sa.Y), float64(sb.X*sb.Y)), 1)
		}
		cost += float64(ov/small) * sv.w.LabelOverlap
	}
	// Clearance: labels nearer than the minimum gap read as one ("Boa
	// EsperançaFomega"); the nearer, the dearer, whatever their size.
	cost += gapCost(ba, bb, math.Min(a.fs, b.fs), sv.w.Clearance)
	return Q(cost)
}

// GapEm is the least space between two labels, in font sizes (of the
// smaller one): wider than a word space, so two names side by side never
// read as one, and wider than the space between the lines of one label,
// so two names one above the other never read as a two-line name. The
// check label_gap uses the same measure.
const GapEm = 0.5

// MinGap is the least space between labels in font size fs, in points.
func MinGap(fs float64) float64 { return GapEm * fs }

// gapCost is the clearance cost of two boxes: weight when they touch,
// falling to half of it just short of the minimum gap, nothing beyond
// it (a near miss still reads as one name).
func gapCost(a, b geom.Rect, fs, weight float64) float64 {
	least := MinGap(fs)
	g := a.Gap(b)
	if g >= least {
		return 0
	}
	return weight * (0.5 + 0.5*(1-g/least))
}

// sideCost is the consistency cost between neighbours on sides da, db.
func (sv *solver) sideCost(da, db scene.Compass) float64 {
	if da == db {
		return 0
	}
	ia, ib := compassIndex(da), compassIndex(db)
	if ia < 0 || ib < 0 {
		return 0
	}
	steps := (ia - ib + 8) % 8
	if steps > 4 {
		steps = 8 - steps
	}
	return Q(float64(steps) / 4 * sv.w.Consistency)
}

func compassIndex(c scene.Compass) int {
	for i, d := range scene.Compass8 {
		if d == c {
			return i
		}
	}
	return -1
}

// cost is item i's cost at candidate ci against the others' current
// candidates; placed limits the others to those already placed (greedy),
// and item skip (-1 for none) is left out.
func (sv *solver) cost(i, ci int, placed []bool, skip int) float64 {
	it := sv.items[i]
	c := it.cands[ci].static
	for _, j := range it.near {
		if j != skip && (placed == nil || placed[j]) {
			c += sv.pairCost(i, ci, j, sv.items[j].cur)
		}
	}
	for _, j := range it.nbrs {
		if j != skip && (placed == nil || placed[j]) {
			c += sv.sideCost(it.cands[ci].dir, sv.items[j].cands[sv.items[j].cur].dir)
		}
	}
	return c
}

// total is the whole placement's cost, each pair counted once.
func (sv *solver) total() float64 {
	t := 0.0
	for i, it := range sv.items {
		t += it.cands[it.cur].static
		for _, j := range it.near {
			if j > i {
				t += sv.pairCost(i, it.cur, j, sv.items[j].cur)
			}
		}
		for _, j := range it.nbrs {
			if j > i {
				t += sv.sideCost(it.cands[it.cur].dir, sv.items[j].cands[sv.items[j].cur].dir)
			}
		}
	}
	return t
}

// greedy places the hardest labels first: those with the fewest
// candidates free of hard collisions, then the most crowded.
func (sv *solver) greedy() {
	order := make([]int, len(sv.items))
	free := make([]int, len(sv.items))
	for i, it := range sv.items {
		order[i], free[i] = i, it.free
	}
	sort.SliceStable(order, func(a, b int) bool {
		ia, ib := order[a], order[b]
		if free[ia] != free[ib] {
			return free[ia] < free[ib]
		}
		return len(sv.items[ia].near) > len(sv.items[ib].near)
	})
	placed := make([]bool, len(sv.items))
	for _, i := range order {
		best, bestCost := 0, math.Inf(1)
		for ci := range sv.items[i].cands {
			if c := sv.cost(i, ci, placed, -1); c < bestCost-1e-9 {
				best, bestCost = ci, c
			}
		}
		sv.items[i].cur = best
		placed[i] = true
	}
}

// verifyFull, set by a test, is called after every pass of the local
// search to compare the kept costs with fresh ones.
var verifyFull func(*solver)

// refresh computes every item's cost at each of its candidates against
// the others as placed (full); setCur keeps it up to date as items
// move. Recomputed at the start of every pass, so sums of updates never
// drift far.
func (sv *solver) refresh() {
	sv.full = make([][]float64, len(sv.items))
	for i, it := range sv.items {
		sv.full[i] = make([]float64, len(it.cands))
		for ci := range it.cands {
			sv.full[i][ci] = sv.cost(i, ci, nil, -1)
		}
	}
}

// setCur moves item i to candidate c and updates its neighbours' full
// costs.
func (sv *solver) setCur(i, c int) {
	it := sv.items[i]
	old := it.cur
	if old == c {
		return
	}
	for _, n := range it.near {
		f := sv.full[n]
		for cn := range sv.items[n].cands {
			f[cn] += sv.pairCost(n, cn, i, c) - sv.pairCost(n, cn, i, old)
		}
	}
	for _, n := range it.nbrs {
		nb, f := sv.items[n], sv.full[n]
		for cn := range nb.cands {
			f[cn] += sv.sideCost(nb.cands[cn].dir, it.cands[c].dir) - sv.sideCost(nb.cands[cn].dir, it.cands[old].dir)
		}
	}
	it.cur = c
	sv.stamp++
	sv.movedAt[i] = sv.stamp
}

// singlePass moves each label to its best candidate given the others.
func (sv *solver) singlePass() int {
	sv.refresh()
	moves := 0
	for i, it := range sv.items {
		f := sv.full[i]
		curCost := f[it.cur]
		best, bestCost := it.cur, curCost
		for ci := range it.cands {
			if f[ci] < bestCost-1e-9 {
				best, bestCost = ci, f[ci]
			}
		}
		if best != it.cur && bestCost < curCost-1e-6 {
			sv.setCur(i, best)
			moves++
		}
	}
	return moves
}

// pairPass looks at every label still in conflict (a hard collision or
// an overlap) and tries, with each label in the way of one of its
// places, every combination of the two labels' candidates. That gets
// past the local minima single moves leave: a neighbour that could step
// aside at no gain to itself, or two labels each blocking the other's
// better spot.
func (sv *solver) pairPass() int {
	sv.refresh()
	moves := 0
	for i, a := range sv.items {
		if sv.hardConflict(i) == "" || !sv.stale(i) {
			continue
		}
		sv.stamp++
		sv.searchedAt[i] = sv.stamp
		ownI := sv.full[i] // a at each candidate, against everyone as placed
		for _, j := range a.near {
			b := sv.items[j]
			ai, bi := a.cur, b.cur
			// Only a label in the way of one of a's places can make room.
			inWay := false
			for ca := range a.cands {
				if ca != ai && sv.pairCost(i, ca, j, bi) > 0 {
					inWay = true
					break
				}
			}
			if !inWay {
				continue
			}
			nearJ, nbrJ := contains(b.near, i), contains(b.nbrs, i)
			nearI, nbrI := contains(a.near, j), contains(a.nbrs, j)
			without := func(ca int) float64 { // a at ca, against all but j
				c := ownI[ca]
				if nearI {
					c -= sv.pairCost(i, ca, j, bi)
				}
				if nbrI {
					c -= sv.sideCost(a.cands[ca].dir, b.cands[bi].dir)
				}
				return c
			}
			base := without(ai) + sv.full[j][bi]
			bestA, bestB, best := ai, bi, base
			// Each against all but the other, once per candidate; then
			// only what lies between the two for every combination.
			cj := make([]float64, len(b.cands))
			minJ := math.Inf(1)
			for cb := range b.cands {
				c := sv.full[j][cb]
				if nearJ {
					c -= sv.pairCost(j, cb, i, ai)
				}
				if nbrJ {
					c -= sv.sideCost(b.cands[cb].dir, a.cands[ai].dir)
				}
				cj[cb] = c
				minJ = math.Min(minJ, c)
			}
			for ca := range a.cands {
				ci := without(ca)
				if ci+minJ >= best-1e-6 {
					continue // the pair terms are never negative
				}
				for cb := range b.cands {
					c := ci + cj[cb]
					if c >= best-1e-6 {
						continue
					}
					if nearJ {
						c += sv.pairCost(j, cb, i, ca)
					}
					if nbrJ {
						c += sv.sideCost(b.cands[cb].dir, a.cands[ca].dir)
					}
					if c < best-1e-6 {
						bestA, bestB, best = ca, cb, c
					}
				}
			}
			if bestA != ai || bestB != bi {
				sv.setCur(i, bestA)
				sv.setCur(j, bestB)
				moves++
				sv.searchedAt[i] = sv.stamp
			}
			if sv.hardConflict(i) == "" {
				break
			}
		}
	}
	return moves
}

// stale reports whether item i's pair search may find something new:
// whether i, a neighbour of it, or a neighbour of a neighbour (whose
// place enters the neighbour's cost) moved since it last ran.
func (sv *solver) stale(i int) bool {
	since := sv.searchedAt[i]
	if since == 0 || sv.movedAt[i] > since {
		return true
	}
	for _, j := range sv.items[i].near {
		if sv.movedAt[j] > since {
			return true
		}
		for _, k := range sv.items[j].near {
			if sv.movedAt[k] > since {
				return true
			}
		}
	}
	return false
}

// moved reports whether item i, a name beside a station with an
// offset, is placed away from it, and why: what its candidate at the
// offset collides with, given where the others are.
func (sv *solver) moved(i int) (string, bool) {
	it := sv.items[i]
	l := it.ref.Label
	if !it.ref.Kind.Beside() || !l.Hint.HasOffset {
		return "", false
	}
	target := it.ref.AnchorBox().Center().Add(l.Hint.Offset)
	if it.cands[it.cur].drop || it.cands[it.cur].box.Center().Dist(target) <= hintNear {
		return "", false
	}
	hc := -1
	for ci, c := range it.cands {
		if c.box.Center().Dist(target) <= hintNear {
			hc = ci
			break
		}
	}
	if hc < 0 {
		return "no room for it there", true
	}
	c := it.cands[hc]
	if c.hard != "" {
		return c.hard, true
	}
	for _, j := range it.near {
		b := sv.items[j]
		if b.cands[b.cur].drop {
			continue
		}
		bb := b.cands[b.cur].box
		if c.box.Overlap(bb) > 0 {
			return "label " + b.ref.Name(), true
		}
		if c.box.Gap(bb) < MinGap(math.Min(it.fs, b.fs)) {
			return "too near label " + b.ref.Name(), true
		}
	}
	if by := sv.inTheWay(i, hc); len(by) > 0 {
		return strings.Join(by, ", "), true
	}
	return "areas there cost more than the offset is worth", true
}

// displaced reports whether item i is placed away from its own best
// place, the candidate of least own cost (the first on a tie), and what
// is in the way there.
func (sv *solver) displaced(i int) (Displaced, bool) {
	it := sv.items[i]
	best := sv.bestOwn(i)
	cur := it.cands[it.cur]
	if cur.drop {
		return Displaced{}, false
	}
	if cur.own <= it.cands[best].own+tieEps || cur.box.Center().Dist(it.cands[best].box.Center()) <= hintNear {
		return Displaced{}, false
	}
	return Displaced{Name: it.ref.Name(), Owner: it.ref.Owner(), By: sv.inTheWay(i, best), Off: cur.off}, true
}

// OffCanvasSlack is the area (pt²) of a box that may lie past the
// canvas edge and still count as on it: the solver and the check both
// take it, so a name set flush with the edge at an arbitrary width (a
// width fit narrowed under a height cap) is not placed by one and
// clipped by the other.
const OffCanvasSlack = 0.01

// tieEps is the margin within which two costs count as equal.
const tieEps = 1e-6

// inTheWay names what is in the way of item i at its candidate ci,
// given where the others are: the labels it would overlap or come too
// near, the lines through it, then the stations, hubs, the legend and
// the canvas edge.
func (sv *solver) inTheWay(i, ci int) []string {
	it := sv.items[i]
	c := it.cands[ci]
	var out []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sv.scoreStatic(it, &c, add)
	if !sv.legend.Empty() && (sv.legend.Overlap(c.box) > 0 || sv.legend.Gap(c.box) < MinGap(it.fs)) {
		add("the legend")
	}
	for _, j := range it.near {
		b := sv.items[j]
		if b.cands[b.cur].drop {
			continue
		}
		bb := b.cands[b.cur].box
		if c.box.Overlap(bb) > 0 || c.box.Gap(bb) < MinGap(math.Min(it.fs, b.fs)) {
			add("label " + b.ref.Name())
		}
	}
	rank := func(s string) int {
		for i, p := range []string{"label ", "edge ", "node ", "hub ", "the legend"} {
			if strings.HasPrefix(s, p) {
				return i
			}
		}
		return 5
	}
	sort.SliceStable(out, func(a, b int) bool { return rank(out[a]) < rank(out[b]) })
	return out
}

// hardConflict names what item i still collides with, "" if nothing.
// An area name mostly off its own area counts: it was pushed there,
// and the pair search may find the label that pushed it another place.
func (sv *solver) hardConflict(i int) string {
	it := sv.items[i]
	c := it.cands[it.cur]
	if c.drop {
		return ""
	}
	if c.hard != "" {
		return c.hard
	}
	if c.off > offConflict {
		return "off its area"
	}
	for _, j := range it.near {
		b := sv.items[j]
		if b.cands[b.cur].drop {
			continue
		}
		if ov := c.box.Overlap(b.cands[b.cur].box); ov/math.Max(math.Min(c.box.Area(), b.cands[b.cur].box.Area()), 1) > 0.02 {
			return "label " + b.ref.Name()
		}
	}
	return ""
}

// blame is hardConflict, except that of two overlapping labels only one
// is reported: one that collides with something fixed as well, else the
// one with fewer candidates free of fixed obstacles (the later one on a
// tie), since the other one had more room.
func (sv *solver) blame(i int) string {
	it := sv.items[i]
	c := it.cands[it.cur]
	if c.hard != "" {
		return c.hard
	}
	if c.drop {
		return ""
	}
	for _, j := range it.near {
		b := sv.items[j]
		if b.cands[b.cur].drop {
			continue
		}
		if ov := c.box.Overlap(b.cands[b.cur].box); ov/math.Max(math.Min(c.box.Area(), b.cands[b.cur].box.Area()), 1) > 0.02 {
			if b.cands[b.cur].hard == "" && (b.free > it.free || (b.free == it.free && j < i)) {
				return "label " + b.ref.Name()
			}
		}
	}
	return ""
}

// homeArea is the area an area name belongs on (or, for a land feature
// named by part of the water, beside): the area itself when it has
// rings, else the area it is a part of. Nil for other labels.
func homeArea(s *scene.Scene, r scene.LabelRef) *scene.Area {
	if r.Kind != scene.AreaName {
		return nil
	}
	if len(r.Area.Rings) > 0 {
		return r.Area
	}
	if r.Area.Part != "" {
		if p := s.Area(r.Area.Part); p != nil && len(p.Rings) > 0 {
			return p
		}
	}
	return nil
}

// meets reports whether two boxes touch or overlap; unlike Overlap it
// holds for a box of no height (the bounds of a horizontal line).
func meets(a, b geom.Rect) bool {
	return a.Min.X <= b.Max.X && b.Min.X <= a.Max.X && a.Min.Y <= b.Max.Y && b.Min.Y <= a.Max.Y
}

func contains(xs []int, x int) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

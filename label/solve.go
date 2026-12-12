package label

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Weights are the solver's cost factors. Overlaps are measured as a
// fraction of the label's area, distances in font sizes, so the weights
// do not depend on the diagram's scale.
type Weights struct {
	LabelOverlap float64 // another label, movable or fixed, per covered fraction
	NodeOverlap  float64 // a node shape, per covered fraction
	EdgeCross    float64 // an edge running through the label, per edge
	EdgeLength   float64 // plus this per label-height of edge inside it
	Area         float64 // an area with LabelCost 0, per covered fraction
	Canvas       float64 // per fraction outside a fixed canvas
	CanvasSoft   float64 // per fraction outside a growable canvas
	Distance     float64 // per font size beyond the nearest candidate ring
	Preference   float64 // per step down the preference order
	Hint         float64 // per font size away from a hinted offset
	Consistency  float64 // neighbouring labels on different sides, per 180°
	Ambiguity    float64 // a node label nearer to another node than its own
}

// DefaultWeights are tuned on the crowded map fixture.
var DefaultWeights = Weights{
	LabelOverlap: 100, NodeOverlap: 80, EdgeCross: 12, EdgeLength: 2,
	Area: 3, Canvas: 200, CanvasSoft: 4,
	Distance: 1.5, Preference: 0.4, Hint: 1, Consistency: 1.5, Ambiguity: 30,
}

// Options tune Solve.
type Options struct {
	Gap        float64  // space between an anchor and its label; default 3
	Passes     int      // local-search passes at most; default 30
	Weights    *Weights // nil for DefaultWeights
	GreedyOnly bool     // skip the local search (for comparison)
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
}

type cand struct {
	box    geom.Rect
	dir    scene.Compass
	static float64 // cost that does not depend on other movable labels
	hard   string  // first hard collision with a fixed thing, "" none
}

type item struct {
	ref   scene.LabelRef
	cands []cand
	cur   int
	near  []int // items whose candidates can touch ours
	nbrs  []int // items whose side should agree with ours
	reach geom.Rect
	area  float64
	fs    float64 // font size, the unit of distance
	free  int     // candidates free of fixed obstacles
}

type solver struct {
	s      *scene.Scene
	w      Weights
	gap    float64
	items  []*item
	canvas geom.Rect
	fixed  bool
	nodes  []*scene.Node
	paths  []geom.Polyline
	pedges []*scene.Edge
	fixedL []scene.LabelRef
}

// Solve measures every label (nil Measurer: text.Rough), places the fixed
// ones and then places the labels beside nodes and along edges: a greedy
// pass, hardest label first, then a local search of single moves and
// pair swaps until nothing improves. It is deterministic: the same scene
// always gives the same placement. Nodes must be positioned.
func Solve(s *scene.Scene, m text.Measurer, opt Options) Result {
	Measure(s, m)
	PlaceFixed(s)
	s.Legend.Box = geom.Rect{}
	if s.CanvasFixed {
		LayoutLegend(s, m) // inside the canvas: labels must avoid it
	}
	defer func() {
		if !s.CanvasFixed {
			LayoutLegend(s, m) // outside the drawing, once labels are placed
		}
	}()
	sv := &solver{s: s, w: DefaultWeights, gap: opt.Gap}
	if opt.Weights != nil {
		sv.w = *opt.Weights
	}
	if sv.gap <= 0 {
		sv.gap = 3
	}
	passes := opt.Passes
	if passes <= 0 {
		passes = 30
	}
	sv.setup()
	res := Result{Labels: len(sv.items)}
	if len(sv.items) == 0 {
		return res
	}
	sv.greedy()
	res.GreedyScore = sv.total()
	if !opt.GreedyOnly {
		for res.Passes < passes {
			res.Passes++
			moved := sv.singlePass()
			pairs := sv.pairPass()
			res.Moves += moved
			res.PairMoves += pairs
			if moved == 0 && pairs == 0 {
				break
			}
		}
	}
	res.Score = sv.total()
	for _, it := range sv.items {
		c := it.cands[it.cur]
		it.ref.Label.Box, it.ref.Label.Dir, it.ref.Label.Placed = c.box, c.dir, true
	}
	for i, it := range sv.items {
		if why := sv.blame(i); why != "" {
			res.Unplaced = append(res.Unplaced, Unplaced{Name: it.ref.Name(), Owner: it.ref.Owner(), Reason: why})
		}
	}
	return res
}

func (sv *solver) setup() {
	s := sv.s
	sv.fixed = s.CanvasFixed
	sv.canvas = s.Canvas
	for _, n := range s.Nodes {
		if n.Positioned {
			sv.nodes = append(sv.nodes, n)
			if sv.canvas.Empty() {
				sv.canvas = sv.canvas.Union(n.Bounds())
			}
		}
	}
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 {
			sv.paths = append(sv.paths, p)
			sv.pedges = append(sv.pedges, e)
		}
	}
	index := map[*scene.Label]int{}
	for _, r := range s.Labels() {
		if !r.Kind.Movable() {
			if r.Label.Placed {
				sv.fixedL = append(sv.fixedL, r)
			}
			continue
		}
		it := &item{ref: r, fs: FontOf(r.Style).Size}
		it.area = math.Max(r.Label.Size.X*r.Label.Size.Y, 1)
		it.cands = sv.candidates(r)
		if len(it.cands) == 0 {
			continue
		}
		for i := range it.cands {
			sv.scoreStatic(it, &it.cands[i])
			it.reach = it.reach.Union(it.cands[i].box)
			if it.cands[i].hard == "" {
				it.free++
			}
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

// nodePreference is the order of sides for a label beside a node, from
// cartographic practice for horizontal text: right first, then the
// right-hand corners, then left, then above and below.
var nodePreference = map[scene.Compass]float64{
	scene.E: 0, scene.NE: 1, scene.SE: 1.5, scene.W: 2, scene.NW: 2.5, scene.SW: 3, scene.N: 3.5, scene.S: 4,
}

func (sv *solver) candidates(r scene.LabelRef) []cand {
	l := r.Label
	w, h := l.Size.X, l.Size.Y
	if w <= 0 || h <= 0 {
		return nil
	}
	var out []cand
	switch r.Kind {
	case scene.NodeOutside:
		if !r.Node.Positioned {
			return nil
		}
		a := r.Node.Bounds()
		for ring, g := range []float64{sv.gap, sv.gap + 0.6*h, sv.gap + 1.4*h} {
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
				pref := nodePreference[d]
				if l.Hint.Dir != "" && l.Hint.Dir != scene.C {
					if d == l.Hint.Dir {
						pref = 0
					} else {
						pref += 2
					}
				}
				c := cand{box: geom.R(x, y, w, h), dir: d}
				c.static = pref*sv.w.Preference + float64(ring)*(g-sv.gap)/math.Max(h, 1)*sv.w.Distance
				out = append(out, c)
			}
		}
		if l.Hint.HasOffset {
			c := geom.Centered(a.Center().Add(l.Hint.Offset), w, h)
			out = append(out, cand{box: c, dir: dirOf(a.Center(), c.Center())})
		}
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
			n := geom.Pt(-d.Y, d.X)
			for side, sgn := range []float64{1, -1} {
				nn := n.Scale(sgn)
				half := math.Abs(nn.X)*w/2 + math.Abs(nn.Y)*h/2
				c := pt.Add(nn.Scale(sv.gap + half))
				box := geom.Centered(c, w, h)
				out = append(out, cand{box: box, dir: dirOf(pt, c),
					static: (float64(rank) + 0.25*float64(side)) * sv.w.Preference})
			}
		}
		if l.Hint.HasOffset {
			// For edges the hint offset is absolute (Graphviz's lp),
			// relative to the canvas origin.
			out = append(out, cand{box: geom.Centered(l.Hint.Offset, w, h), dir: scene.C})
		}
	}
	if l.Hint.HasOffset {
		var target geom.Point
		if r.Kind == scene.NodeOutside {
			target = r.Node.Bounds().Center().Add(l.Hint.Offset)
		} else {
			target = l.Hint.Offset
		}
		fs := math.Max(FontOf(r.Style).Size, 1)
		for i := range out {
			out[i].static += out[i].box.Center().Dist(target) / fs * sv.w.Hint
		}
	}
	return out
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
// edges, fixed labels, areas and the canvas.
func (sv *solver) scoreStatic(it *item, c *cand) {
	b := c.box
	own := -1.0
	if it.ref.Kind == scene.NodeOutside {
		own = b.DistToPoint(it.ref.Node.Pos)
	}
	for _, n := range sv.nodes {
		if own >= 0 && n != it.ref.Node && b.DistToPoint(n.Pos) <= own {
			// A reader would take the label for n's: it must be nearer
			// its own node's centre than any other node's.
			c.static += sv.w.Ambiguity
			if c.hard == "" {
				c.hard = "nearer to node " + n.ID
			}
		}
		if ov := n.Bounds().Overlap(b); ov > 0 {
			f := ov / it.area
			c.static += f * sv.w.NodeOverlap
			if c.hard == "" && f > 0.02 {
				c.hard = "node " + n.ID
			}
		}
	}
	for _, f := range sv.fixedL {
		if ov := f.Label.Box.Overlap(b); ov > 0 {
			fr := ov / math.Min(it.area, math.Max(f.Label.Box.Area(), 1))
			c.static += fr * sv.w.LabelOverlap
			if c.hard == "" && fr > 0.02 {
				c.hard = "label " + f.Name()
			}
		}
	}
	if lb := sv.s.Legend.Box; !lb.Empty() {
		if ov := lb.Overlap(b); ov > 0 {
			c.static += ov / it.area * sv.w.LabelOverlap
			if c.hard == "" {
				c.hard = "the legend"
			}
		}
	}
	h := math.Max(b.H(), 1)
	for _, p := range sv.paths {
		if p.Bounds().Overlap(b.Inset(-1)) == 0 && !p.Bounds().Empty() {
			continue
		}
		if l := p.LengthIn(b); l > 0.5 {
			c.static += sv.w.EdgeCross + l/h*sv.w.EdgeLength
		}
	}
	for _, a := range sv.s.Areas {
		cost := a.LabelCost
		if cost == 0 {
			cost = sv.w.Area
		}
		cover := 0.0
		for _, ring := range a.Rings {
			cover += ring.CoverOf(b, 4)
		}
		c.static += math.Min(cover, 1) * cost
	}
	if !sv.canvas.Empty() {
		if out := sv.canvas.OutsideArea(b); out > 0.01 {
			if sv.fixed {
				c.static += out / it.area * sv.w.Canvas
				if c.hard == "" {
					c.hard = "the canvas edge"
				}
			} else {
				c.static += out / it.area * sv.w.CanvasSoft
			}
		}
	}
}

// pairCost is the cost between item i at candidate ci and item j at cj.
func (sv *solver) pairCost(i, ci, j, cj int) float64 {
	a, b := sv.items[i], sv.items[j]
	cost := 0.0
	if ov := a.cands[ci].box.Overlap(b.cands[cj].box); ov > 0 {
		cost += ov / math.Min(a.area, b.area) * sv.w.LabelOverlap
	}
	return cost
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
	return float64(steps) / 4 * sv.w.Consistency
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

// singlePass moves each label to its best candidate given the others.
func (sv *solver) singlePass() int {
	moves := 0
	for i, it := range sv.items {
		curCost := sv.cost(i, it.cur, nil, -1)
		best, bestCost := it.cur, curCost
		for ci := range it.cands {
			if c := sv.cost(i, ci, nil, -1); c < bestCost-1e-9 {
				best, bestCost = ci, c
			}
		}
		if best != it.cur && bestCost < curCost-1e-6 {
			it.cur = best
			moves++
		}
	}
	return moves
}

// pairPass looks at every label still in conflict (a hard collision or
// an overlap) and tries, with each label that could share its space,
// every combination of the two labels' candidates. That gets past the
// local minima single moves leave: a neighbour that could step aside at
// no gain to itself, or two labels each blocking the other's better spot.
func (sv *solver) pairPass() int {
	moves := 0
	for i, a := range sv.items {
		if sv.hardConflict(i) == "" {
			continue
		}
		for _, j := range a.near {
			b := sv.items[j]
			ai, bi := a.cur, b.cur
			base := sv.cost(i, ai, nil, j) + sv.cost(j, bi, nil, -1)
			bestA, bestB, best := ai, bi, base
			for ca := range a.cands {
				a.cur = ca
				ci := sv.cost(i, ca, nil, j) // i against all but j
				for cb := range b.cands {
					b.cur = cb
					c := ci + sv.cost(j, cb, nil, -1) // j against all, i included
					if c < best-1e-6 {
						bestA, bestB, best = ca, cb, c
					}
				}
				b.cur = bi
			}
			a.cur, b.cur = bestA, bestB
			if bestA != ai || bestB != bi {
				moves++
			}
			if sv.hardConflict(i) == "" {
				break
			}
		}
	}
	return moves
}

// hardConflict names what item i still collides with, "" if nothing.
func (sv *solver) hardConflict(i int) string {
	it := sv.items[i]
	c := it.cands[it.cur]
	if c.hard != "" {
		return c.hard
	}
	for _, j := range it.near {
		b := sv.items[j]
		if ov := c.box.Overlap(b.cands[b.cur].box); ov/math.Min(it.area, b.area) > 0.02 {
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
	for _, j := range it.near {
		b := sv.items[j]
		if ov := c.box.Overlap(b.cands[b.cur].box); ov/math.Min(it.area, b.area) > 0.02 {
			if b.cands[b.cur].hard == "" && (b.free > it.free || (b.free == it.free && j < i)) {
				return "label " + b.ref.Name()
			}
		}
	}
	return ""
}

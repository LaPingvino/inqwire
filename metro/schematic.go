package metro

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
)

// The schematic layout puts the stations on a grid and then improves
// their positions one at a time (hill climbing, as in Stott and Rodgers'
// multicriteria metro map layout): each station tries the grid points
// near it and takes the one that lowers its cost the most. The cost
// prefers links at multiples of 45°, straight lines through stations,
// link lengths and directions close to the geography, and little
// displacement, smoothly varying between neighbours (so the coastline,
// warped by the same displacement, stays coherent). Hard rules a move
// may never break: a link's direction stays within 75° of the
// geographic one, the cyclic order of links around a station is kept, no
// crossing is added, no station comes nearer than a grid step to another,
// and pinned stations stay. A station lying on a link it is not on costs
// so much that the climb moves it off (a hard rule could not repair one
// the snapping made).

// Cost weights of the schematic optimisation.
const (
	wOctilinear = 3.0  // per link, sin²(4θ): 0 at multiples of 45°, 1 halfway
	wDirection  = 2    // per link, (deviation from the geographic direction / 45°)²
	wLength     = 1.5  // per link, ln(length / geographic length)²
	wTurn       = 0.6  // per stop, (turn of the line / 45°)²
	wDisplace   = 0.6  // per station, (distance from its projected position / grid)²
	wSmooth     = 0.1  // per pair of near stations, (difference of displacements / grid)²
	wOnLink     = 20.0 // a station on a link it is not an end of
	wHairpin    = 10.0 // a line turning back at a stop (beyond hairpinTurn), plus as much per 45° more
	maxTurnDir  = 60 * math.Pi / 180
	searchR     = 3  // grid steps a station looks around itself
	maxRounds   = 40 // optimisation rounds at most
)

type schem struct {
	l      *layout
	g      float64
	origin geom.Point
	bounds geom.Rect
	// keep is, for each vert, the box its centre must stay in so that
	// the station (a hub's members, spread along either axis) stays on
	// the canvas: the canvas less the vert's reach (vertReach), within
	// bounds
	keep   []geom.Rect
	// clip is, for each vert, where its centre keeps the station on the
	// canvas at all (the canvas less its reach): what snap holds to
	clip   []geom.Rect
	pos    []geom.Point
	adj    [][]int    // vert -> links (non-ferry)
	order0 [][]int    // vert -> neighbour verts in cyclic order, from the geography
	trip   [][][3]int // vert -> line stop triples (prev, at, next) it takes part in
	near   [][]int    // vert -> the nearest verts by projected position
}

func (l *layout) schematic(res *Result) {
	sc := &schem{l: l, g: l.grid}
	inner := l.s.Canvas.Inset(l.opt.Margin)
	sc.origin = inner.Min
	sc.bounds = l.s.Canvas.Inset(l.opt.Margin / 2)
	n := len(l.verts)
	sc.keep, sc.clip = make([]geom.Rect, n), make([]geom.Rect, n)
	for v := range l.verts {
		r := l.vertReach(v)
		sc.keep[v] = keepIn(l.s.Canvas, math.Max(l.opt.Margin/2, r))
		sc.clip[v] = keepIn(l.s.Canvas, r)
	}
	sc.adj = make([][]int, n)
	for k, lk := range l.links {
		if lk.free() {
			continue
		}
		sc.adj[lk.a] = append(sc.adj[lk.a], k)
		sc.adj[lk.b] = append(sc.adj[lk.b], k)
	}
	sc.order0 = make([][]int, n)
	for v := range l.verts {
		sc.order0[v] = sc.cyclic(v, l.p0)
	}
	sc.trip = make([][][3]int, n)
	for _, ln := range l.s.Lines {
		if ln.Mode == "ferry" {
			continue
		}
		var vs []int
		for _, st := range ln.Stops {
			v, ok := l.vertOf[st]
			if ok && (len(vs) == 0 || vs[len(vs)-1] != v) {
				vs = append(vs, v)
			}
		}
		for i := 1; i+1 < len(vs); i++ {
			t := [3]int{vs[i-1], vs[i], vs[i+1]}
			if t[0] == t[2] {
				continue
			}
			for _, v := range t {
				sc.trip[v] = append(sc.trip[v], t)
			}
		}
	}
	sc.near = make([][]int, n)
	for v := range l.verts {
		idx := make([]int, 0, n)
		for u := range l.verts {
			if u != v {
				idx = append(idx, u)
			}
		}
		sort.SliceStable(idx, func(i, j int) bool {
			return l.p0[v].Dist(l.p0[idx[i]]) < l.p0[v].Dist(l.p0[idx[j]])
		})
		if len(idx) > 4 {
			idx = idx[:4]
		}
		sc.near[v] = append(sc.near[v], idx...)
		for _, u := range idx {
			sc.near[u] = append(sc.near[u], v)
		}
	}
	// Symmetric, without repeats: a pair's smoothness is one term that
	// both its stations see.
	for v := range sc.near {
		sort.Ints(sc.near[v])
		out := sc.near[v][:0]
		for i, u := range sc.near[v] {
			if i == 0 || u != sc.near[v][i-1] {
				out = append(out, u)
			}
		}
		sc.near[v] = out
	}
	sc.snap()
	res.BendsBefore = sc.bends()
	res.Moves, res.Rounds = sc.climb()
	res.Bends = sc.bends()
	total := 0.0
	for v, vt := range l.verts {
		vt.pos = sc.pos[v]
		d := sc.pos[v].Dist(l.p0[v]) / sc.g
		total += d
		res.MaxDisplacement = math.Max(res.MaxDisplacement, d)
	}
	if n > 0 {
		res.Displacement = total / float64(n)
	}
}

// cyclic lists v's neighbours over non-ferry links, sorted by angle at
// the given positions.
func (sc *schem) cyclic(v int, pos []geom.Point) []int {
	var nb []int
	for _, k := range sc.adj[v] {
		lk := sc.l.links[k]
		o := lk.a
		if o == v {
			o = lk.b
		}
		nb = append(nb, o)
	}
	sort.SliceStable(nb, func(i, j int) bool {
		di, dj := pos[nb[i]].Sub(pos[v]), pos[nb[j]].Sub(pos[v])
		return math.Atan2(di.Y, di.X) < math.Atan2(dj.Y, dj.X)
	})
	return nb
}

// sameCycle reports whether b is a rotation of a.
func sameCycle(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	if len(a) < 3 {
		return true
	}
	start := -1
	for i, x := range b {
		if x == a[0] {
			start = i
			break
		}
	}
	if start < 0 {
		return false
	}
	for i := range a {
		if a[i] != b[(start+i)%len(b)] {
			return false
		}
	}
	return true
}

func (sc *schem) gridPoint(i, j int) geom.Point {
	return geom.Pt(sc.origin.X+float64(float64(i)*sc.g), sc.origin.Y+float64(float64(j)*sc.g))
}

func (sc *schem) cell(p geom.Point) (int, int) {
	return int(math.Round((p.X - sc.origin.X) / sc.g)), int(math.Round((p.Y - sc.origin.Y) / sc.g))
}

// snap puts every station on the nearest free grid point that keeps it
// on the canvas (clip; the nearest free one at all when none within
// three rings does), pinned ones first (they stay where they are and only
// take up their grid point), then the others nearest their grid point
// first. The grid is at least 14 pt, so the nearest grid point may lie
// half a cell outside the stations' fitted box, past a margin that the
// give step spacing has narrowed.
func (sc *schem) snap() {
	l := sc.l
	n := len(l.verts)
	sc.pos = make([]geom.Point, n)
	taken := map[[2]int]bool{}
	order := make([]int, 0, n)
	for v, vt := range l.verts {
		if vt.pinned {
			sc.pos[v] = l.p0[v]
			i, j := sc.cell(l.p0[v])
			taken[[2]int{i, j}] = true
		} else {
			order = append(order, v)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		pa, pb := l.p0[order[a]], l.p0[order[b]]
		ia, ja := sc.cell(pa)
		ib, jb := sc.cell(pb)
		return pa.Dist(sc.gridPoint(ia, ja)) < pb.Dist(sc.gridPoint(ib, jb))
	})
	for _, v := range order {
		i0, j0 := sc.cell(l.p0[v])
		best, bestD := [2]int{i0, j0}, math.Inf(1)
		near := func(inside bool, rings int) {
			for r := 0; r < rings && math.IsInf(bestD, 1); r++ {
				for di := -r; di <= r; di++ {
					for dj := -r; dj <= r; dj++ {
						if max(abs(di), abs(dj)) != r {
							continue
						}
						c := [2]int{i0 + di, j0 + dj}
						if taken[c] {
							continue
						}
						p := sc.gridPoint(c[0], c[1])
						if inside && !sc.clip[v].Contains(p) {
							continue
						}
						if d := p.Dist(l.p0[v]); d < bestD-1e-9 {
							best, bestD = c, d
						}
					}
				}
			}
		}
		// the nearest ring holding a free grid point inside wins; a
		// point one ring further but nearer in distance is not sought
		// (as before), so a station inside moves exactly as it did
		near(true, 3)
		if math.IsInf(bestD, 1) {
			near(false, 50)
		}
		taken[best] = true
		sc.pos[v] = sc.gridPoint(best[0], best[1])
	}
}

// keepIn is r less d on every side, never less than its centre (a
// canvas too small for the reach keeps the centre only).
func keepIn(r geom.Rect, d float64) geom.Rect {
	d = math.Min(d, math.Min(r.W(), r.H())/2)
	return r.Inset(math.Max(d, 0))
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// octDev is how far a direction is from a multiple of 45°, as sin²(4θ).
func octDev(d geom.Point) float64 {
	s := math.Sin(4 * math.Atan2(d.Y, d.X))
	return s * s
}

// angleBetween is the unsigned angle between two directions.
func angleBetween(a, b geom.Point) float64 {
	la, lb := a.Len(), b.Len()
	if la == 0 || lb == 0 {
		return 0
	}
	c := (float64(a.X*b.X) + float64(a.Y*b.Y)) / float64(la*lb)
	return math.Acos(math.Max(-1, math.Min(1, c)))
}

// octilinear reports whether a direction is within half a degree of a
// multiple of 45°.
func octilinear(d geom.Point) bool {
	a := math.Atan2(d.Y, d.X) / (math.Pi / 4)
	return math.Abs(a-math.Round(a)) < 0.5/45
}

// bends counts the links that need a corner.
func (sc *schem) bends() int {
	n := 0
	for _, lk := range sc.l.links {
		if !lk.free() && !inSet(sc.pos[lk.b].Sub(sc.pos[lk.a]), sc.l.opt.step()) {
			n++
		}
	}
	return n
}

// linkCost is the soft cost of link k at the current positions; ok is
// false when a hard rule breaks.
func (sc *schem) linkCost(k int) (float64, bool) {
	lk := sc.l.links[k]
	d := sc.pos[lk.b].Sub(sc.pos[lk.a])
	d0 := sc.l.p0[lk.b].Sub(sc.l.p0[lk.a])
	L, L0 := d.Len(), d0.Len()
	if L < sc.g*0.99 {
		return 0, false
	}
	dev := angleBetween(d, d0)
	if dev > maxTurnDir {
		return 0, false
	}
	c := wOctilinear * setDev(d, sc.l.opt.step())
	c += wDirection * sq(dev/(math.Pi/4))
	if L0 > 0 {
		c += wLength * sq(math.Log(L/L0))
	}
	return c, true
}

func sq(x float64) float64 { return x * x }

// turnCost is the cost of a line turning at t[1].
func (sc *schem) turnCost(t [3]int) float64 {
	a, v, b := sc.pos[t[0]], sc.pos[t[1]], sc.pos[t[2]]
	turn := math.Pi - angleBetween(a.Sub(v), b.Sub(v))
	c := wTurn * sq(turn/(math.Pi/4))
	if turn > hairpinTurn && !sc.pinnedTrip(t) {
		c += wHairpin * (1 + (turn-hairpinTurn)/(math.Pi/4))
	}
	return c
}

// pinnedTrip reports whether a stop triple has a pinned station: a
// sharp turn there is the author's drawing.
func (sc *schem) pinnedTrip(t [3]int) bool {
	return sc.l.verts[t[0]].pinned || sc.l.verts[t[1]].pinned || sc.l.verts[t[2]].pinned
}

// hairpinsAt counts the line stops in v's triples where a line turns
// back (more than hairpinTurn).
func (sc *schem) hairpinsAt(set []int) int {
	n := 0
	seen := map[[3]int]bool{}
	for _, v := range set {
		for _, t := range sc.trip[v] {
			if !seen[t] && !sc.pinnedTrip(t) {
				seen[t] = true
				if turnAt(sc.pos[t[0]], sc.pos[t[1]], sc.pos[t[2]]) > hairpinTurn {
					n++
				}
			}
		}
	}
	return n
}

// vertCost is everything in the cost that depends on v's position;
// ok is false when a hard rule breaks.
func (sc *schem) vertCost(v int) (float64, bool) { return sc.setCost([]int{v}) }

// setCost is every term of the cost that depends on the positions of
// the stations in set, each counted once, so that single moves and chain
// moves lower one and the same total and the climb must end.
func (sc *schem) setCost(set []int) (float64, bool) {
	in := map[int]bool{}
	for _, v := range set {
		in[v] = true
	}
	c := 0.0
	links := map[int]bool{}
	trips := map[[3]int]bool{}
	for _, v := range set {
		for _, k := range sc.adj[v] {
			if links[k] {
				continue
			}
			links[k] = true
			lc, ok := sc.linkCost(k)
			if !ok {
				return 0, false
			}
			c += lc
		}
		for _, t := range sc.trip[v] {
			if !trips[t] {
				trips[t] = true
				c += sc.turnCost(t)
			}
		}
		dv := sc.pos[v].Sub(sc.l.p0[v])
		c += wDisplace * sq(dv.Len()/sc.g)
		for _, u := range sc.near[v] {
			if in[u] && u < v {
				continue // counted from u
			}
			du := sc.pos[u].Sub(sc.l.p0[u])
			c += wSmooth * sq(dv.Sub(du).Len()/sc.g)
		}
	}
	c += wOnLink * float64(sc.onLinks(in))
	return c, true
}

// legal checks the hard rules that involve more than v's own links:
// spacing, cyclic order, crossings (against the count before the move).
func (sc *schem) legal(v int, crossBefore int) bool {
	p := sc.pos[v]
	if !sc.keep[v].Contains(p) {
		return false
	}
	for u := range sc.pos {
		if u != v && sc.pos[u].Dist(p) < sc.g*0.99 {
			return false
		}
	}
	if !sameCycle(sc.order0[v], sc.cyclic(v, sc.pos)) {
		return false
	}
	for _, k := range sc.adj[v] {
		lk := sc.l.links[k]
		o := lk.a
		if o == v {
			o = lk.b
		}
		if !sameCycle(sc.order0[o], sc.cyclic(o, sc.pos)) {
			return false
		}
	}
	return sc.crossings(v) <= crossBefore
}

// onLinks counts the pairs of a station and a link it lies on without
// being an end of it, where the station or an end of the link is in
// the set.
func (sc *schem) onLinks(in map[int]bool) int {
	n := 0
	near := sc.g * 0.45
	for _, lk := range sc.l.links {
		if lk.free() {
			continue
		}
		a, b := sc.pos[lk.a], sc.pos[lk.b]
		ends := in[lk.a] || in[lk.b]
		for u := range sc.pos {
			if u == lk.a || u == lk.b || (!ends && !in[u]) {
				continue
			}
			if geom.SegmentDist(a, b, sc.pos[u]) < near {
				n++
			}
		}
	}
	return n
}

// crossings counts crossings between v's links and every other link.
func (sc *schem) crossings(v int) int {
	n := 0
	for _, k := range sc.adj[v] {
		lk := sc.l.links[k]
		a, b := sc.pos[lk.a], sc.pos[lk.b]
		for j, other := range sc.l.links {
			if j == k || other.free() || other.a == lk.a || other.a == lk.b || other.b == lk.a || other.b == lk.b {
				continue
			}
			if segmentsCross(a, b, sc.pos[other.a], sc.pos[other.b]) {
				n++
			}
		}
	}
	return n
}

// segmentsCross reports whether ab and cd cross or touch.
func segmentsCross(a, b, c, d geom.Point) bool {
	o := func(p, q, r geom.Point) float64 { return float64((q.X-p.X)*(r.Y-p.Y)) - float64((q.Y-p.Y)*(r.X-p.X)) }
	d1, d2 := o(c, d, a), o(c, d, b)
	d3, d4 := o(a, b, c), o(a, b, d)
	if d1 == 0 && d2 == 0 {
		return false // collinear: the spacing rules deal with overlap
	}
	// Touching counts: a link through a station is a crossing too, so
	// moving the station off it is not "adding" one.
	return d1*d2 <= 0 && d3*d4 <= 0
}

// climb runs the optimisation rounds; it returns the number of moves
// and of rounds.
func (sc *schem) climb() (int, int) {
	moves := 0
	round := 0
	for ; round < maxRounds; round++ {
		select {
		case <-sc.l.opt.Done:
			return moves, round
		default:
		}
		moved := 0
		for v, vt := range sc.l.verts {
			if vt.pinned {
				continue
			}
			cur := sc.pos[v]
			curCost, ok := sc.vertCost(v)
			if !ok {
				curCost = math.Inf(1)
			}
			cross := sc.crossings(v)
			pins := sc.hairpinsAt([]int{v})
			ci, cj := sc.cell(cur)
			best, bestCost := cur, curCost
			for di := -searchR; di <= searchR; di++ {
				for dj := -searchR; dj <= searchR; dj++ {
					if di == 0 && dj == 0 {
						continue
					}
					sc.pos[v] = sc.gridPoint(ci+di, cj+dj)
					c, ok := sc.vertCost(v)
					if !ok || c >= bestCost-1e-6 {
						continue
					}
					if !sc.legal(v, cross) || sc.hairpinsAt([]int{v}) > pins {
						continue
					}
					best, bestCost = sc.pos[v], c
				}
			}
			sc.pos[v] = best
			if best != cur {
				moved++
			}
		}
		moved += sc.chainMoves()
		moves += moved
		if moved == 0 {
			break
		}
	}
	return moves, round + 1
}

// chains are the runs of stations with exactly two links between
// junctions and termini (no hubs, nothing pinned): a stretch of line
// that is better moved as a whole, since moving one of its stations
// alone bends the line twice.
func (sc *schem) chains() [][]int {
	inner := func(v int) bool {
		vt := sc.l.verts[v]
		return len(sc.adj[v]) == 2 && !vt.pinned && vt.hub == nil
	}
	seen := make([]bool, len(sc.pos))
	var out [][]int
	for v := range sc.pos {
		if seen[v] || !inner(v) {
			continue
		}
		// Walk both ways from v.
		chain := []int{v}
		seen[v] = true
		for _, k := range sc.adj[v] {
			prev, cur := v, sc.other(k, v)
			var part []int
			for inner(cur) && !seen[cur] {
				seen[cur] = true
				part = append(part, cur)
				next := -1
				for _, k2 := range sc.adj[cur] {
					if o := sc.other(k2, cur); o != prev {
						next = o
					}
				}
				prev, cur = cur, next
			}
			if len(chain) == 1 && len(out) >= 0 {
				// first direction: prepend reversed
				for i, j := 0, len(part)-1; i < j; i, j = i+1, j-1 {
					part[i], part[j] = part[j], part[i]
				}
				chain = append(part, chain...)
			} else {
				chain = append(chain, part...)
			}
		}
		if len(chain) >= 2 {
			out = append(out, chain)
		}
	}
	return out
}

func (sc *schem) other(k, v int) int {
	lk := sc.l.links[k]
	if lk.a == v {
		return lk.b
	}
	return lk.a
}

// chainMoves tries moving each chain by a grid step or two as a whole.
func (sc *schem) chainMoves() int {
	moves := 0
	for _, ch := range sc.chains() {
		cost := func() (float64, bool) { return sc.setCost(ch) }
		cross := func() int {
			n := 0
			for _, v := range ch {
				n += sc.crossings(v)
			}
			return n
		}
		orig := make([]geom.Point, len(ch))
		for i, v := range ch {
			orig[i] = sc.pos[v]
		}
		cur, ok := cost()
		if !ok {
			cur = math.Inf(1)
		}
		cross0 := cross()
		pins0 := sc.hairpinsAt(ch)
		best, bestCost := geom.Point{}, cur
		for di := -2; di <= 2; di++ {
			for dj := -2; dj <= 2; dj++ {
				if di == 0 && dj == 0 {
					continue
				}
				d := geom.Pt(float64(di)*sc.g, float64(dj)*sc.g)
				for i, v := range ch {
					sc.pos[v] = orig[i].Add(d)
				}
				c, ok := cost()
				if !ok || c >= bestCost-1e-6 || cross() > cross0 || !sc.chainLegal(ch) || sc.hairpinsAt(ch) > pins0 {
					continue
				}
				best, bestCost = d, c
			}
		}
		for i, v := range ch {
			sc.pos[v] = orig[i].Add(best)
		}
		if best != (geom.Point{}) {
			moves++
		}
	}
	return moves
}

// chainLegal is legal's spacing and order rules for a moved chain.
func (sc *schem) chainLegal(ch []int) bool {
	in := map[int]bool{}
	for _, v := range ch {
		in[v] = true
	}
	for _, v := range ch {
		p := sc.pos[v]
		if !sc.keep[v].Contains(p) {
			return false
		}
		for u := range sc.pos {
			if !in[u] && sc.pos[u].Dist(p) < sc.g*0.99 {
				return false
			}
		}
		for _, k := range sc.adj[v] {
			o := sc.other(k, v)
			if !in[o] && !sameCycle(sc.order0[o], sc.cyclic(o, sc.pos)) {
				return false
			}
		}
	}
	return true
}

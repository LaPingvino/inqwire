package route

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
)

// heuristicWeight is the search's heuristic weight, in halves: 3 is
// 1.5 times the distance left.
const heuristicWeight = 3

// Grid directions.
const (
	dirE = iota
	dirW
	dirS
	dirN
)

// grid is the routing grid: vertices at the crossings of its lines,
// those inside an obstacle blocked, and what the routes so far use.
type grid struct {
	xs, ys  []float64
	nx, ny  int
	dx, dy  []int64 // lengths between neighbouring lines, in units
	blocked []bool  // per vertex
	hBlock  []bool  // the segment from vertex v to its east neighbour
	vBlock  []bool  // from v to its south neighbour
	hFrame  []uint8 // group frames the segment east of v crosses
	vFrame  []uint8
	hUse    [][]int32 // jobs running through v horizontally
	vUse    [][]int32
	hSeg    [][]int32 // jobs on the segment east of v
	vSeg    [][]int32
	// rank[true][j] says row j runs through a node centre (a rank of a
	// layout whose ranks lie one above the other); rank[false][i] the
	// same of column i.
	rank map[bool][]bool
	// search state, reused
	hx, hy []int64
	dist   []int64
	parent []int32
	gen    []uint32
	cur    uint32
}

func newGrid(r *router) *grid {
	g := &grid{}
	var xs, ys []float64
	addX := func(v ...float64) { xs = append(xs, v...) }
	addY := func(v ...float64) { ys = append(ys, v...) }
	cv := r.s.Canvas
	for _, b := range r.nodes {
		c := b.Center()
		addX(b.Min.X-Clear, b.Max.X+Clear, c.X)
		addY(b.Min.Y-Clear, b.Max.Y+Clear, c.Y)
		cv = cv.Union(b.Inset(-Clear))
	}
	for _, t := range r.titles {
		addX(t.Min.X-Clear/2, t.Max.X+Clear/2)
		addY(t.Min.Y-Clear/2, t.Max.Y+Clear/2)
	}
	var stubs []float64
	for _, j := range r.jobs {
		for _, e := range []end{j.tail, j.head} {
			addX(e.stub.X)
			addY(e.stub.Y)
			stubs = append(stubs, e.stub.X, e.stub.Y)
		}
	}
	addX(cv.Min.X, cv.Max.X)
	addY(cv.Min.Y, cv.Max.Y)
	near := func(v float64, lines []float64) bool {
		for _, l := range lines {
			if math.Abs(v-l) < Clear/2 {
				return true
			}
		}
		return false
	}
	var fx, fy []float64
	for _, f := range r.frames {
		fx = append(fx, f.Min.X, f.Max.X)
		fy = append(fy, f.Min.Y, f.Max.Y)
	}
	clean := func(v []float64, lo, hi float64, frames []float64) []float64 {
		for i := range v {
			v[i] = snap(v[i])
		}
		sort.Float64s(v)
		var out []float64
		for _, x := range v {
			if x < lo || x > hi || (len(out) > 0 && out[len(out)-1] == x) {
				continue
			}
			out = append(out, x)
		}
		// the middles of wide gaps: routes run down the middle of a
		// channel rather than along its sides
		var mids []float64
		for i := 1; i < len(out); i++ {
			if out[i]-out[i-1] > 3*Clear {
				m := snap((out[i] + out[i-1]) / 2)
				if !near(m, frames) {
					mids = append(mids, m)
				}
			}
		}
		out = append(out, mids...)
		sort.Float64s(out)
		return out
	}
	lo, hi := snapPt(cv.Min), snapPt(cv.Max)
	g.xs = clean(xs, lo.X, hi.X, fx)
	g.ys = clean(ys, lo.Y, hi.Y, fy)
	_ = stubs
	g.nx, g.ny = len(g.xs), len(g.ys)
	n := g.nx * g.ny
	g.dx = make([]int64, g.nx)
	for i := 1; i < g.nx; i++ {
		g.dx[i-1] = int64(math.Round(float64((g.xs[i] - g.xs[i-1]) * unit)))
	}
	g.dy = make([]int64, g.ny)
	for j := 1; j < g.ny; j++ {
		g.dy[j-1] = int64(math.Round(float64((g.ys[j] - g.ys[j-1]) * unit)))
	}
	g.rank = map[bool][]bool{true: make([]bool, g.ny), false: make([]bool, g.nx)}
	for _, b := range r.nodes {
		c := snapPt(b.Center())
		if j := sort.SearchFloat64s(g.ys, c.Y); j < g.ny && g.ys[j] == c.Y {
			g.rank[true][j] = true
		}
		if i := sort.SearchFloat64s(g.xs, c.X); i < g.nx && g.xs[i] == c.X {
			g.rank[false][i] = true
		}
	}
	g.blocked = make([]bool, n)
	g.hBlock = make([]bool, n)
	g.vBlock = make([]bool, n)
	g.hFrame = make([]uint8, n)
	g.vFrame = make([]uint8, n)
	g.hUse = make([][]int32, n)
	g.vUse = make([][]int32, n)
	g.hSeg = make([][]int32, n)
	g.vSeg = make([][]int32, n)
	for _, b := range r.hard {
		i0, i1 := g.inside(g.xs, b.Min.X, b.Max.X)
		j0, j1 := g.inside(g.ys, b.Min.Y, b.Max.Y)
		for j := j0; j < j1; j++ {
			for i := i0; i < i1; i++ {
				g.blocked[g.v(i, j)] = true
			}
		}
		// segments whose middle lies strictly inside
		for j := j0; j < j1; j++ {
			for i := 0; i+1 < g.nx; i++ {
				if m := (g.xs[i] + g.xs[i+1]) / 2; m > b.Min.X && m < b.Max.X {
					g.hBlock[g.v(i, j)] = true
				}
			}
		}
		for i := i0; i < i1; i++ {
			for j := 0; j+1 < g.ny; j++ {
				if m := (g.ys[j] + g.ys[j+1]) / 2; m > b.Min.Y && m < b.Max.Y {
					g.vBlock[g.v(i, j)] = true
				}
			}
		}
	}
	for _, f := range r.frames {
		// vertical sides cross horizontal segments, and the other way
		for _, x := range []float64{f.Min.X, f.Max.X} {
			i := sort.SearchFloat64s(g.xs, x) - 1
			if i < 0 || i+1 >= g.nx || g.xs[i+1] == x {
				continue
			}
			j0, j1 := g.inside(g.ys, f.Min.Y, f.Max.Y)
			for j := j0; j < j1; j++ {
				g.hFrame[g.v(i, j)]++
			}
		}
		for _, y := range []float64{f.Min.Y, f.Max.Y} {
			j := sort.SearchFloat64s(g.ys, y) - 1
			if j < 0 || j+1 >= g.ny || g.ys[j+1] == y {
				continue
			}
			i0, i1 := g.inside(g.xs, f.Min.X, f.Max.X)
			for i := i0; i < i1; i++ {
				g.vFrame[g.v(i, j)]++
			}
		}
	}
	g.dist = make([]int64, 4*n+1)
	g.parent = make([]int32, 4*n+1)
	g.gen = make([]uint32, 4*n+1)
	return g
}

// inside is the index range [i0, i1) of the lines strictly between lo
// and hi.
func (g *grid) inside(lines []float64, lo, hi float64) (int, int) {
	i0 := sort.Search(len(lines), func(i int) bool { return lines[i] > lo })
	i1 := sort.Search(len(lines), func(i int) bool { return lines[i] >= hi })
	return i0, i1
}

func (g *grid) v(i, j int) int { return j*g.nx + i }

func (g *grid) pt(v int) geom.Point { return geom.Pt(g.xs[v%g.nx], g.ys[v/g.nx]) }

// vertex is the vertex at p, or -1 when p is not on the grid.
func (g *grid) vertex(p geom.Point) int {
	i := sort.SearchFloat64s(g.xs, p.X)
	j := sort.SearchFloat64s(g.ys, p.Y)
	if i >= g.nx || j >= g.ny || g.xs[i] != p.X || g.ys[j] != p.Y {
		return -1
	}
	return g.v(i, j)
}

// related reports whether two jobs share their source or their target:
// bundled, they may share a trunk.
func (r *router) related(a, b int) bool {
	if a < 0 || b < 0 {
		return false // an engine route kept
	}
	ja, jb := r.jobs[a], r.jobs[b]
	return ja.tail.node == jb.tail.node || ja.head.node == jb.head.node
}

// others counts the jobs in list that are not k (nor, bundled, related
// to it).
func (r *router) others(k int, list []int32) int64 {
	var n int64
	for _, o := range list {
		if int(o) == k || (r.bundle && r.related(k, int(o))) {
			continue
		}
		n++
	}
	return n
}

// heap is a binary heap of search states by cost, then state.
type heapItem struct {
	f int64
	s int32
}

type minHeap []heapItem

func (h *minHeap) push(it heapItem) {
	*h = append(*h, it)
	a := *h
	i := len(a) - 1
	for i > 0 {
		p := (i - 1) / 2
		if !less(a[i], a[p]) {
			break
		}
		a[i], a[p] = a[p], a[i]
		i = p
	}
}

func (h *minHeap) pop() heapItem {
	a := *h
	top := a[0]
	last := len(a) - 1
	a[0] = a[last]
	a = a[:last]
	i := 0
	for {
		l, rr, m := 2*i+1, 2*i+2, i
		if l < len(a) && less(a[l], a[m]) {
			m = l
		}
		if rr < len(a) && less(a[rr], a[m]) {
			m = rr
		}
		if m == i {
			break
		}
		a[i], a[m] = a[m], a[i]
		i = m
	}
	*h = a
	return top
}

func less(a, b heapItem) bool { return a.f < b.f || (a.f == b.f && a.s < b.s) }

// search finds job k's cheapest path from its tail's stub to its
// head's, the others' routes as they stand; nil when there is none.
func (g *grid) search(r *router, k int) []int {
	j := r.jobs[k]
	src, dst := g.vertex(j.tail.stub), g.vertex(j.head.stub)
	if src < 0 || dst < 0 || g.blocked[src] || g.blocked[dst] {
		return nil
	}
	g.cur++
	if g.cur == 0 { // wrapped: start afresh
		for i := range g.gen {
			g.gen[i] = 0
		}
		g.cur = 1
	}
	goal := int32(len(g.dist) - 1)
	want := j.head.side.dir() ^ 1 // arriving inwards: the opposite of the head's outward normal
	tx, ty := j.head.stub.X, j.head.stub.Y
	var lenF int64 = 10
	if r.bundle {
		lenF = 4
	}
	// the heuristic: the distance left, weighted by heuristicWeight
	// (a little greedy, for speed: routes are good, not always the
	// cheapest), in whole units
	if cap(g.hx) < g.nx {
		g.hx = make([]int64, g.nx)
	}
	if cap(g.hy) < g.ny {
		g.hy = make([]int64, g.ny)
	}
	g.hx, g.hy = g.hx[:g.nx], g.hy[:g.ny]
	for i, x := range g.xs {
		g.hx[i] = int64(math.Round(float64(math.Abs(x-tx)*unit))) * lenF * heuristicWeight / 2
	}
	for jj, y := range g.ys {
		g.hy[jj] = int64(math.Round(float64(math.Abs(y-ty)*unit))) * lenF * heuristicWeight / 2
	}
	h := func(v int) int64 { return g.hx[v%g.nx] + g.hy[v/g.nx] }
	bend := int64(costBend * unit * 10)
	set := func(st int32, d int64, par int32) bool {
		if g.gen[st] == g.cur && g.dist[st] <= d {
			return false
		}
		g.gen[st], g.dist[st], g.parent[st] = g.cur, d, par
		return true
	}
	var pq minHeap
	start := int32(src*4 + j.tail.side.dir())
	set(start, 0, -1)
	pq.push(heapItem{h(src), start})
	for len(pq) > 0 {
		it := pq.pop()
		if it.s == goal {
			break
		}
		if g.gen[it.s] != g.cur {
			continue
		}
		d := g.dist[it.s]
		if it.f > d+h(int(it.s)/4) {
			continue // stale
		}
		v, dir := int(it.s)/4, int(it.s)%4
		if v == dst {
			c := d
			if dir != want {
				c += bend
			}
			if set(goal, c, it.s) {
				pq.push(heapItem{c, goal})
			}
			continue
		}
		i, jj := v%g.nx, v/g.nx
		for nd := 0; nd < 4; nd++ {
			if nd == dir^1 {
				continue // no turning back
			}
			var w int
			var length int64
			var seg []int32
			var frames uint8
			switch nd {
			case dirE:
				if i+1 >= g.nx || g.hBlock[v] {
					continue
				}
				w, length, seg, frames = v+1, g.dx[i], g.hSeg[v], g.hFrame[v]
			case dirW:
				if i == 0 || g.hBlock[v-1] {
					continue
				}
				w, length, seg, frames = v-1, g.dx[i-1], g.hSeg[v-1], g.hFrame[v-1]
			case dirS:
				if jj+1 >= g.ny || g.vBlock[v] {
					continue
				}
				w, length, seg, frames = v+g.nx, g.dy[jj], g.vSeg[v], g.vFrame[v]
			default:
				if jj == 0 || g.vBlock[v-g.nx] {
					continue
				}
				w, length, seg, frames = v-g.nx, g.dy[jj-1], g.vSeg[v-g.nx], g.vFrame[v-g.nx]
			}
			if g.blocked[w] && w != dst {
				continue
			}
			var across int64
			if r.vert && (nd == dirN || nd == dirS) {
				across = guideCost(j, w/g.nx, g.xs[w%g.nx], length)
			} else if !r.vert && (nd == dirE || nd == dirW) {
				across = guideCost(j, w%g.nx, g.ys[w/g.nx], length)
			}
			c := d + length*10 + int64(across)
			if r.bundle {
				c = d + length*lenF + int64(across)
				for _, o := range seg {
					if int(o) != k && !r.related(k, int(o)) {
						c += length * 10 * costOverlap
					}
				}
			} else {
				c += length * 10 * costOverlap * r.others(k, seg)
			}
			if nd != dir {
				c += bend
			}
			if frames > 0 {
				c += int64(frames) * costFrame * unit * 10
			}
			if w != dst {
				cross := g.vUse[w]
				if nd == dirN || nd == dirS {
					cross = g.hUse[w]
				}
				c += r.others(k, cross) * costCross * unit * 10
			}
			st := int32(w*4 + nd)
			if set(st, c, it.s) {
				pq.push(heapItem{c + h(w), st})
			}
		}
	}
	if g.gen[goal] != g.cur {
		return nil
	}
	var rev []int
	for st := g.parent[goal]; st >= 0; st = g.parent[st] {
		rev = append(rev, int(st)/4)
	}
	path := make([]int, len(rev))
	for i, v := range rev {
		path[len(rev)-1-i] = v
	}
	return path
}

// use adds (sign 1) or removes (-1) job k's path from the grid's
// record of what routes run where; each vertex and segment once.
func (g *grid) use(k int, path []int, sign int) {
	upd := func(list *[]int32) {
		for i, o := range *list {
			if int(o) == k {
				if sign < 0 {
					*list = append((*list)[:i], (*list)[i+1:]...)
				}
				return
			}
		}
		if sign > 0 {
			*list = append(*list, int32(k))
		}
	}
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		lo := min(a, b)
		if b-a == 1 || a-b == 1 {
			upd(&g.hSeg[lo])
			upd(&g.hUse[a])
			upd(&g.hUse[b])
		} else {
			upd(&g.vSeg[lo])
			upd(&g.vUse[a])
			upd(&g.vUse[b])
		}
	}
}

// guide is where path p runs at each grid line across the ranks: its x
// on each row when the ranks lie one above the other, else its y on
// each column; NaN where it does not reach that line.
func (g *grid) guide(p geom.Polyline, vertical bool) []float64 {
	lines := g.ys
	if !vertical {
		lines = g.xs
	}
	out := make([]float64, len(lines))
	for k, l := range lines {
		out[k] = math.NaN()
		if !g.rank[vertical][k] {
			continue // between the ranks a route goes its own way
		}
		for i := 0; i+1 < len(p); i++ {
			a, b := p[i], p[i+1]
			ua, ub, va, vb := a.Y, b.Y, a.X, b.X
			if !vertical {
				ua, ub, va, vb = a.X, b.X, a.Y, b.Y
			}
			if l < math.Min(ua, ub) || l > math.Max(ua, ub) {
				continue
			}
			if ua == ub {
				out[k] = snap(va)
			} else {
				out[k] = snap(va + float64((vb-va)*(l-ua))/(ub-ua))
			}
			break
		}
	}
	return out
}

// guideCost is what running length units across the ranks onto line
// k at position at costs job j for straying from its engine's route.
func guideCost(j *job, k int, at float64, length int64) int64 {
	if k < 0 || k >= len(j.guide) || math.IsNaN(j.guide[k]) {
		return 0
	}
	off := int64(math.Round(math.Min(math.Abs(at-j.guide[k]), guideCap)))
	return length * 10 * off / guideScale
}

// keep records the engine's route p of an edge that is not rerouted,
// so that rerouted edges count crossing it: where it crosses a row it
// passes the nearest vertex of that row vertically, where it crosses a
// column, horizontally. Its id is negative, never a job's.
func (g *grid) keep(id int32, p geom.Polyline) {
	mark := func(list *[]int32) {
		for _, o := range *list {
			if o == id {
				return
			}
		}
		*list = append(*list, id)
	}
	nearest := func(lines []float64, v float64) int {
		i := sort.SearchFloat64s(lines, v)
		if i >= len(lines) {
			return len(lines) - 1
		}
		if i > 0 && v-lines[i-1] < lines[i]-v {
			return i - 1
		}
		return i
	}
	for k := 0; k+1 < len(p); k++ {
		a, b := p[k], p[k+1]
		j0, j1 := g.inside(g.ys, math.Min(a.Y, b.Y), math.Max(a.Y, b.Y))
		for j := j0; j < j1; j++ {
			y := g.ys[j]
			x := a.X + float64((b.X-a.X)*(y-a.Y))/(b.Y-a.Y)
			mark(&g.vUse[g.v(nearest(g.xs, x), j)])
		}
		i0, i1 := g.inside(g.xs, math.Min(a.X, b.X), math.Max(a.X, b.X))
		for i := i0; i < i1; i++ {
			x := g.xs[i]
			y := a.Y + float64((b.Y-a.Y)*(x-a.X))/(b.X-a.X)
			mark(&g.hUse[g.v(i, nearest(g.ys, y))])
		}
	}
}

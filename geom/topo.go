package geom

import (
	"container/heap"
	"math"
)

// Topology: rings that share borders, kept as arcs used once each.
//
// Neighbouring areas from one source (municipalities, rooms, zones)
// share their borders vertex for vertex. Drawn and simplified ring by
// ring, a shared border is simplified twice, differently, which leaves
// slivers and gaps between neighbours. A Topology cuts the rings at
// their junctions into arcs, keeps an arc two rings share once, and
// rebuilds every ring from its arcs: an arc simplified once is the
// same border on both sides.

// ArcRef is one arc of a ring, in the ring's direction or reversed.
type ArcRef struct {
	Arc     int
	Reverse bool
}

// Topology is a set of rings as arcs.
type Topology struct {
	// Arcs are the arcs' points; a closed arc (a ring that meets no
	// other) repeats its first point last.
	Arcs [][]Point
	// Rings are the input rings, in order, each as its arcs in order.
	Rings [][]ArcRef
}

// segKey is an undirected segment.
type segKey struct{ a, b Point }

func segOf(p, q Point) segKey {
	if less(q, p) {
		p, q = q, p
	}
	return segKey{p, q}
}

func less(p, q Point) bool {
	if p.X != q.X {
		return p.X < q.X
	}
	return p.Y < q.Y
}

// openRing is r without a repeated last point and without repeated
// neighbours.
func openRing(r Polygon) []Point {
	var out []Point
	for _, p := range r {
		if len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	for len(out) > 1 && out[0] == out[len(out)-1] {
		out = out[:len(out)-1]
	}
	return out
}

// NewTopology builds the topology of rings: vertices that are exactly
// equal are shared. A vertex is a junction where the rings using the
// segment before it are not the rings using the segment after it;
// each ring is cut at its junctions into arcs, and an arc met again
// (in either direction) is the same arc.
func NewTopology(rings []Polygon) *Topology {
	open := make([][]Point, len(rings))
	uses := map[segKey][]int{}
	for i, r := range rings {
		open[i] = openRing(r)
		o := open[i]
		for k := range o {
			s := segOf(o[k], o[(k+1)%len(o)])
			if u := uses[s]; len(u) == 0 || u[len(u)-1] != i {
				uses[s] = append(uses[s], i)
			}
		}
	}
	same := func(a, b []int) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}
	t := &Topology{Rings: make([][]ArcRef, len(rings))}
	index := map[string]int{}
	for i, o := range open {
		n := len(o)
		if n < 3 {
			continue
		}
		var cuts []int
		for k := 0; k < n; k++ {
			before := uses[segOf(o[(k-1+n)%n], o[k])]
			after := uses[segOf(o[k], o[(k+1)%n])]
			if !same(before, after) {
				cuts = append(cuts, k)
			}
		}
		if len(cuts) == 0 {
			arc := closedCanon(o)
			t.Rings[i] = []ArcRef{t.add(index, arc, true, o)}
			continue
		}
		for c := range cuts {
			from, to := cuts[c], cuts[(c+1)%len(cuts)]
			var arc []Point
			for k := from; ; k = (k + 1) % n {
				arc = append(arc, o[k])
				if k == to && len(arc) > 1 {
					break
				}
			}
			t.Rings[i] = append(t.Rings[i], t.add(index, arc, false, nil))
		}
	}
	return t
}

// add finds or adds an arc. An open arc's key is its points in the
// smaller of its two directions; a closed arc's is closedCanon's.
func (t *Topology) add(index map[string]int, arc []Point, closed bool, ring []Point) ArcRef {
	fwd, rev := arc, reversed(arc)
	reverse := false
	if !closed && lessSeq(rev, fwd) {
		fwd, reverse = rev, true
	}
	k := keyOf(fwd)
	id, ok := index[k]
	if !ok {
		id = len(t.Arcs)
		pts := append([]Point(nil), fwd...)
		if closed {
			pts = append(pts, pts[0])
		}
		t.Arcs = append(t.Arcs, pts)
		index[k] = id
	}
	if closed {
		// the ring's own direction against the canonical arc's
		reverse = signedArea(ring) > 0 != (signedArea(fwd) > 0)
	}
	return ArcRef{Arc: id, Reverse: reverse}
}

// closedCanon is a ring without junctions as a closed arc that does not
// depend on where the ring started or which way it ran: from its least
// point, towards the lesser neighbour.
func closedCanon(o []Point) []Point {
	m := 0
	for k := range o {
		if less(o[k], o[m]) {
			m = k
		}
	}
	n := len(o)
	out := make([]Point, 0, n)
	if less(o[(m-1+n)%n], o[(m+1)%n]) {
		for k := 0; k < n; k++ {
			out = append(out, o[(m-k+n)%n])
		}
	} else {
		for k := 0; k < n; k++ {
			out = append(out, o[(m+k)%n])
		}
	}
	return out
}

func reversed(p []Point) []Point {
	out := make([]Point, len(p))
	for i := range p {
		out[i] = p[len(p)-1-i]
	}
	return out
}

func lessSeq(a, b []Point) bool {
	for i := range a {
		if i >= len(b) {
			return false
		}
		if a[i] != b[i] {
			return less(a[i], b[i])
		}
	}
	return len(a) < len(b)
}

func keyOf(p []Point) string {
	b := make([]byte, 0, len(p)*16)
	for _, q := range p {
		x, y := math.Float64bits(q.X), math.Float64bits(q.Y)
		for s := 0; s < 64; s += 8 {
			b = append(b, byte(x>>s))
		}
		for s := 0; s < 64; s += 8 {
			b = append(b, byte(y>>s))
		}
	}
	return string(b)
}

// Map is the topology with every point moved by f (a projection): the
// arcs stay shared.
func (t *Topology) Map(f func(Point) Point) *Topology {
	out := &Topology{Rings: t.Rings, Arcs: make([][]Point, len(t.Arcs))}
	for i, a := range t.Arcs {
		out.Arcs[i] = make([]Point, len(a))
		for k, p := range a {
			out.Arcs[i][k] = f(p)
		}
	}
	return out
}

// Simplify is the topology with each arc simplified once
// (Douglas–Peucker within tol, its ends kept), so neighbours keep one
// border. A closed arc keeps its first point and the point farthest
// from it, and at least a triangle.
func (t *Topology) Simplify(tol float64) *Topology {
	out := &Topology{Rings: t.Rings, Arcs: make([][]Point, len(t.Arcs))}
	for i, a := range t.Arcs {
		closed := len(a) > 3 && a[0] == a[len(a)-1]
		if !closed {
			out.Arcs[i] = dp(a, tol)
			continue
		}
		far, fd := 0, -1.0
		for k, p := range a {
			if d := p.Dist(a[0]); d > fd {
				far, fd = k, d
			}
		}
		s := append(dp(a[:far+1], tol), dp(a[far:], tol)[1:]...)
		if len(s) < 4 { // a triangle at least
			s = []Point{a[0], a[len(a)/3], a[2*len(a)/3], a[0]}
		}
		out.Arcs[i] = s
	}
	return out
}

// dp is Douglas–Peucker: the points of p within tol of the kept line,
// the ends always kept.
func dp(p []Point, tol float64) []Point {
	if len(p) < 3 {
		return append([]Point(nil), p...)
	}
	keep := make([]bool, len(p))
	keep[0], keep[len(p)-1] = true, true
	var rec func(a, b int)
	rec = func(a, b int) {
		best, bi := -1.0, -1
		for i := a + 1; i < b; i++ {
			if d := SegmentDist(p[a], p[b], p[i]); d > best {
				best, bi = d, i
			}
		}
		if bi >= 0 && best > tol {
			keep[bi] = true
			rec(a, bi)
			rec(bi, b)
		}
	}
	rec(0, len(p)-1)
	var out []Point
	for i, k := range keep {
		if k {
			out = append(out, p[i])
		}
	}
	return out
}

// arcPoints is an arc's points in the direction ref uses it.
func (t *Topology) arcPoints(r ArcRef) []Point {
	a := t.Arcs[r.Arc]
	if r.Reverse {
		return reversed(a)
	}
	return a
}

// Ring is input ring i rebuilt from its arcs, closed.
func (t *Topology) Ring(i int) Polygon {
	var out Polygon
	for _, r := range t.Rings[i] {
		pts := t.arcPoints(r)
		if len(out) > 0 {
			pts = pts[1:]
		}
		out = append(out, pts...)
	}
	return out
}

// Outline is the outline of the rings of faces taken together: the arcs
// that only one of those rings uses, joined end to end into closed
// rings. It is their union (even–odd), made without boolean geometry,
// so every point of it is a point of an arc: no border is invented.
// Rings that meet only at a point stay separate.
func (t *Topology) Outline(rings []int) []Polygon {
	count := map[int]int{}
	for _, i := range rings {
		for _, r := range t.Rings[i] {
			count[r.Arc]++
		}
	}
	var refs []ArcRef
	for _, i := range rings {
		for _, r := range t.Rings[i] {
			if count[r.Arc] == 1 {
				refs = append(refs, r)
			}
		}
	}
	// Chained undirected: members' rings need not run the same way
	// round (a source's rings are often mixed), so an arc joins at
	// either end and is turned to fit.
	used := make([]bool, len(refs))
	byEnd := map[Point][]int{}
	pts := make([][]Point, len(refs))
	for k, r := range refs {
		pts[k] = t.arcPoints(r)
		byEnd[pts[k][0]] = append(byEnd[pts[k][0]], k)
		if e := pts[k][len(pts[k])-1]; e != pts[k][0] {
			byEnd[e] = append(byEnd[e], k)
		}
	}
	var out []Polygon
	for k := range refs {
		if used[k] {
			continue
		}
		used[k] = true
		ring := Polygon(append([]Point(nil), pts[k]...))
		start := ring[0]
		for ring[len(ring)-1] != start {
			end := ring[len(ring)-1]
			next := -1
			for _, j := range byEnd[end] {
				if !used[j] {
					next = j
					break
				}
			}
			if next < 0 {
				break // an open chain: the input was not closed
			}
			used[next] = true
			q := pts[next]
			if q[0] != end {
				q = reversed(q)
			}
			ring = append(ring, q[1:]...)
		}
		if len(ring) > 1 && ring[len(ring)-1] == ring[0] {
			ring = ring[:len(ring)-1]
		}
		out = append(out, ring)
	}
	return out
}

// SharedArcs reports, for each arc, how many rings use it.
func (t *Topology) SharedArcs() []int {
	n := make([]int, len(t.Arcs))
	for _, rs := range t.Rings {
		for _, r := range rs {
			n[r.Arc]++
		}
	}
	return n
}

// signedArea is the shoelace sum: positive for a ring that runs
// counter-clockwise in y-up coordinates.
func signedArea(p []Point) float64 {
	s := 0.0
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += float64(a.X*b.Y) - float64(b.X*a.Y)
	}
	return s / 2
}

// Area is the polygon's area (a ring's, whichever way it runs).
func (pg Polygon) Area() float64 { return math.Abs(signedArea(openRing(pg))) }

// DistToBorder is the distance from p to the nearest edge of the ring.
func (pg Polygon) DistToBorder(p Point) float64 {
	d := math.Inf(1)
	for i := range pg {
		a, b := pg[i], pg[(i+1)%len(pg)]
		d = math.Min(d, SegmentDist(a, b, p))
	}
	return d
}

// ClipHalf is the part of the polygon on the side of the line through
// a and b where keep lies (Sutherland–Hodgman against one half-plane;
// a concave polygon may come back with edges along the line where it
// was cut in two, of no area).
func (pg Polygon) ClipHalf(a, b, keep Point) Polygon {
	side := func(p Point) float64 {
		d := b.Sub(a)
		q := p.Sub(a)
		return float64(d.X*q.Y) - float64(d.Y*q.X)
	}
	want := side(keep) >= 0
	in := func(p Point) bool { return (side(p) >= 0) == want }
	ring := openRing(pg)
	var out Polygon
	for i := range ring {
		p, q := ring[i], ring[(i+1)%len(ring)]
		pin, qin := in(p), in(q)
		if pin {
			out = append(out, p)
		}
		if pin != qin {
			sp, sq := side(p), side(q)
			t := sp / (sp - sq)
			out = append(out, p.Add(q.Sub(p).Scale(t)))
		}
	}
	return out
}

// PoleOfInaccessibility is the point inside the rings (even–odd: the
// first is the outer, the rest holes) farthest from their borders,
// found to within precision (the polylabel method: a grid of cells
// refined where a cell may hold a farther point), and that distance.
func PoleOfInaccessibility(rings []Polygon, precision float64) (Point, float64) {
	var b Rect
	for _, r := range rings {
		b = b.Union(r.Bounds())
	}
	if b.Empty() {
		return b.Center(), 0
	}
	if precision <= 0 {
		precision = 1
	}
	signed := func(p Point) float64 {
		in := false
		d := math.Inf(1)
		for _, r := range rings {
			if r.Contains(p) {
				in = !in
			}
			d = math.Min(d, r.DistToBorder(p))
		}
		if !in {
			return -d
		}
		return d
	}
	size := math.Min(b.W(), b.H())
	h := size / 2
	q := &cellQueue{}
	mk := func(c Point, h float64) cell {
		d := signed(c)
		return cell{c: c, h: h, d: d, max: d + float64(h*math.Sqrt2), seq: q.n}
	}
	for x := b.Min.X; x < b.Max.X; x += size {
		for y := b.Min.Y; y < b.Max.Y; y += size {
			heap.Push(q, mk(Pt(x+h, y+h), h))
		}
	}
	best := mk(b.Center(), 0)
	// a centroid of the outer ring is a good first guess
	if len(rings) > 0 {
		if c := centroid(rings[0]); signed(c) > best.d {
			best = mk(c, 0)
		}
	}
	for q.Len() > 0 {
		c := heap.Pop(q).(cell)
		if c.d > best.d {
			best = c
		}
		if c.max-best.d <= precision {
			continue
		}
		h := c.h / 2
		for _, d := range [][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
			heap.Push(q, mk(c.c.Add(Pt(d[0]*h, d[1]*h)), h))
		}
	}
	return best.c, best.d
}

func centroid(r Polygon) Point {
	o := openRing(r)
	a := signedArea(o)
	if a == 0 || len(o) < 3 {
		return r.Bounds().Center()
	}
	var cx, cy float64
	for i := range o {
		p, q := o[i], o[(i+1)%len(o)]
		f := float64(p.X*q.Y) - float64(q.X*p.Y)
		cx += float64((p.X + q.X) * f)
		cy += float64((p.Y + q.Y) * f)
	}
	return Pt(cx/(6*a), cy/(6*a))
}

type cell struct {
	c    Point
	h, d float64
	max  float64
	seq  int
}

// cellQueue is a max-heap on the most a cell may hold, the earlier cell
// first on a tie (so the search does not depend on the heap's order).
type cellQueue struct {
	cells []cell
	n     int
}

func (q *cellQueue) Len() int { return len(q.cells) }
func (q *cellQueue) Less(i, j int) bool {
	if q.cells[i].max != q.cells[j].max {
		return q.cells[i].max > q.cells[j].max
	}
	return q.cells[i].seq < q.cells[j].seq
}
func (q *cellQueue) Swap(i, j int) { q.cells[i], q.cells[j] = q.cells[j], q.cells[i] }
func (q *cellQueue) Push(x any) {
	c := x.(cell)
	c.seq = q.n
	q.n++
	q.cells = append(q.cells, c)
}
func (q *cellQueue) Pop() any {
	c := q.cells[len(q.cells)-1]
	q.cells = q.cells[:len(q.cells)-1]
	return c
}

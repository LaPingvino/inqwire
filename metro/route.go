package metro

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Routing: every link gets a polyline between its two stations. In the
// schematic layout a link already at a multiple of 45° is straight; any
// other gets one corner, joining a diagonal and a horizontal or vertical
// piece, with the corner on the side that turns the lines least (and,
// when that ties, diagonal first). Ferries go straight.
// Lines sharing a link are drawn side by side, in an order carried over
// from the links before, and stations widen to cover them all.

func (l *layout) route(res *Result) {
	for k, lk := range l.links {
		a, b := l.verts[lk.a].pos, l.verts[lk.b].pos
		via := l.linkVia(lk)
		switch {
		case lk.context != nil:
			continue // after the corridor
		case len(via) > 0:
			lk.route = l.viaRoute(a, b, via)
		case lk.ferry || !l.opt.Schematic || inSet(b.Sub(a), l.opt.step()):
			lk.route = []geom.Point{a, b}
		default:
			lk.route = l.bestCorner(k)
		}
	}
	for _, lk := range l.links {
		if lk.context != nil {
			lk.route = l.contextRoute(lk)
		}
	}
	slots := l.bundle()
	l.sizeStations(slots)
	for _, lk := range l.links {
		for _, e := range lk.edges {
			var pts []geom.Point
			if lk.context != nil {
				pts = l.contextPoints(lk, e, slots)
			} else {
				pts = l.edgePoints(lk, e, slots)
			}
			switch {
			case len(pts) > 2 && lk.context == nil && (lk.ferry || l.smoothLine(lk, e)) && len(l.linkVia(lk)) > 0:
				// through shaping points: one flowing curve, every corner
				// rounded as far as its runs allow (a ferry's arc too)
				e.Route = toBezier(pts, math.Inf(1))
			case l.smoothLine(lk, e) && lk.context == nil && !lk.ferry && len(pts) >= 2 && l.opt.Schematic:
				// The schematic gave the lines their tracks and the
				// centre its room: a smooth line keeps to its track,
				// every corner rounded as far as its runs allow.
				e.Route = toBezier(pts, math.Inf(1))
			case l.smoothLine(lk, e) && lk.context == nil && !lk.ferry && len(pts) >= 2:
				e.Route = l.smooth(lk, e, pts[0], pts[len(pts)-1])
			default:
				e.Route = toBezier(pts, l.opt.cornerRadius())
			}
			e.HeadEnd, e.TailEnd = nil, nil
		}
	}
	_ = res
}

// linkVia are the shaping points of link lk (scene.Edge.GeoVia: the
// first of its edges that has any), on the page, in order from its end
// a to its end b; the schematic moves them with the stations near them,
// as it does a shore.
func (l *layout) linkVia(lk *link) []geom.Point {
	for _, e := range lk.edges {
		if len(e.GeoVia) == 0 {
			continue
		}
		out := make([]geom.Point, len(e.GeoVia))
		for i, g := range e.GeoVia {
			out[i] = l.warp(l.toPage(g))
		}
		if l.vertOf[e.From] != lk.a {
			reverse(out)
		}
		return out
	}
	return nil
}

// viaRoute is a link's route from a to b through its shaping points: on
// a schematic layout each piece at the angle set or with one corner
// (the set's first, as cornersIn gives them), so the line keeps its
// tracks; otherwise straight
// from point to point.
func (l *layout) viaRoute(a, b geom.Point, via []geom.Point) []geom.Point {
	pts := append(append([]geom.Point{a}, via...), b)
	if !l.opt.Schematic {
		return pts
	}
	out := []geom.Point{a}
	for i := 1; i < len(pts); i++ {
		p, q := pts[i-1], pts[i]
		if !inSet(q.Sub(p), l.opt.step()) {
			out = append(out, cornersIn(p, q, l.opt.step())[0])
		}
		out = append(out, q)
	}
	return out
}

// smoothLine says whether e, on link lk, is drawn as one flowing
// curve: when its line's route shape (scene.Line.RouteShape, else the
// drawing's, Options.Smooth) is smooth, and so is every other line
// drawn beside it on the link, so that lines side by side keep one
// shape and never part.
func (l *layout) smoothLine(lk *link, e *scene.Edge) bool {
	smooth := func(ln *scene.Line) bool {
		if ln != nil && ln.RouteShape != "" {
			return ln.RouteShape == "smooth"
		}
		return l.opt.Smooth
	}
	if !smooth(l.s.Line(e.Line)) {
		return false
	}
	for _, ln := range lk.lines {
		if !smooth(ln) {
			return false
		}
	}
	return true
}

// corners are the two one-corner routes from a to b: diagonal first, or
// straight first.
func corners(a, b geom.Point) [2]geom.Point {
	d := b.Sub(a)
	ax, ay := math.Abs(d.X), math.Abs(d.Y)
	m := math.Min(ax, ay)
	sx, sy := sign(d.X), sign(d.Y)
	diag := a.Add(geom.Pt(sx*m, sy*m))
	var straight geom.Point
	if ax > ay {
		straight = a.Add(geom.Pt(sx*(ax-ay), 0))
	} else {
		straight = a.Add(geom.Pt(0, sy*(ay-ax)))
	}
	return [2]geom.Point{diag, straight}
}

func sign(f float64) float64 {
	switch {
	case f > 0:
		return 1
	case f < 0:
		return -1
	}
	return 0
}

// bestCorner picks the corner for link k: the lines over it should turn
// as little as possible at both ends, given the directions of their
// neighbouring links; the route should not pass another station; a tie
// goes to the diagonal-first corner. A corner that would send the link
// out of a station along another link costs extra.
func (l *layout) bestCorner(k int) []geom.Point {
	lk := l.links[k]
	a, b := l.verts[lk.a].pos, l.verts[lk.b].pos
	cs := cornersIn(a, b, l.opt.step())
	best, bestCost := 0, math.Inf(1)
	for i, c := range cs {
		cost := 0.0
		for _, ln := range lk.lines {
			if prev, ok := l.neighbourDir(ln, lk.a, lk.b); ok {
				// prev points from lk.a away from this link; the route
				// leaves a towards c.
				cost += math.Pi - angleBetween(prev, c.Sub(a))
			}
			if next, ok := l.neighbourDir(ln, lk.b, lk.a); ok {
				cost += math.Pi - angleBetween(next, c.Sub(b))
			}
		}
		for v, vt := range l.verts {
			if v == lk.a || v == lk.b {
				continue
			}
			if geom.SegmentDist(a, c, vt.pos) < l.grid*0.35 || geom.SegmentDist(c, b, vt.pos) < l.grid*0.35 {
				cost += 10
			}
		}
		// Two links leaving a station the same way would be drawn on top
		// of each other.
		for j, o := range l.links {
			if j == k || len(o.route) < 2 || o.free() {
				continue
			}
			for _, end := range [][2]geom.Point{{a, c}, {b, c}} {
				if dir, ok := o.leaving(end[0]); ok && angleBetween(dir, end[1].Sub(end[0])) < 0.01 {
					cost += 5
				}
			}
		}
		if cost < bestCost-1e-9 {
			best, bestCost = i, cost
		}
	}
	return []geom.Point{a, cs[best], b}
}

// neighbourDir is the direction from vert at to the line's stop next to
// it on the side away from other (the line's adjacent link at at); ok is
// false at a terminus.
func (l *layout) neighbourDir(ln *scene.Line, at, other int) (geom.Point, bool) {
	var vs []int
	for _, st := range ln.Stops {
		v, ok := l.vertOf[st]
		if ok && (len(vs) == 0 || vs[len(vs)-1] != v) {
			vs = append(vs, v)
		}
	}
	for i := range vs {
		if vs[i] != at {
			continue
		}
		for _, j := range []int{i - 1, i + 1} {
			if j < 0 || j >= len(vs) || vs[j] == other {
				continue
			}
			o := vs[j]
			// Use the neighbour link's route when it has one already.
			if k, ok := l.linkOf[[2]int{min(at, o), max(at, o)}]; ok && len(l.links[k].route) >= 2 {
				r := l.links[k].route
				if l.links[k].a == at {
					return r[1].Sub(r[0]), true
				}
				return r[len(r)-2].Sub(r[len(r)-1]), true
			}
			return l.verts[o].pos.Sub(l.verts[at].pos), true
		}
	}
	return geom.Point{}, false
}

// slot is a line's sideways offset on a link, in points, measured along
// the left normal of the link's route from a to b.
type slotKey struct {
	link int
	line *scene.Line
}

// bundle orders the lines on every link with more than one and gives
// each an offset. Links are visited outwards from the busiest one; a
// link takes the order its lines have where they arrive from a link
// already done (by where they lie across this link), else by the side
// they come from or go on to, else the order of the lines in the file.
func (l *layout) bundle() map[slotKey]float64 {
	slots := map[slotKey]float64{}
	lineIndex := map[*scene.Line]int{}
	for i, ln := range l.s.Lines {
		lineIndex[ln] = i
	}
	order := make([]int, len(l.links))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return len(l.links[order[i]].lines) > len(l.links[order[j]].lines) })
	done := map[int]bool{}
	// end is a line's drawn point at vert v on a link that is done.
	end := func(ln *scene.Line, v, except int) (geom.Point, bool) {
		for k, lk := range l.links {
			if k == except || !done[k] || (lk.a != v && lk.b != v) {
				continue
			}
			off, ok := slots[slotKey{k, ln}]
			if !ok {
				continue
			}
			r := lk.route
			var p, q geom.Point
			if lk.a == v {
				p, q = r[0], r[1]
			} else {
				p, q = r[len(r)-1], r[len(r)-2]
				off = -off // seen from v the left normal flips
			}
			return p.Add(leftNormal(q.Sub(p)).Scale(off)), true
		}
		return geom.Point{}, false
	}
	for _, k := range order {
		lk := l.links[k]
		lines := append([]*scene.Line(nil), lk.lines...)
		key := map[*scene.Line]float64{}
		r := lk.route
		nA := leftNormal(r[1].Sub(r[0]))
		nB := leftNormal(r[len(r)-1].Sub(r[len(r)-2]))
		for _, ln := range lines {
			key[ln] = float64(lineIndex[ln]) * 1e-6
			if p, ok := end(ln, lk.a, k); ok {
				q := p.Sub(r[0])
				key[ln] += float64(q.X*nA.X) + float64(q.Y*nA.Y)
			} else if p, ok := end(ln, lk.b, k); ok {
				q := p.Sub(r[len(r)-1])
				key[ln] += float64(q.X*nB.X) + float64(q.Y*nB.Y)
			} else {
				// Nothing drawn next to it yet: a line that comes from (or
				// goes on to) the left of this link goes on its left.
				if d, ok := l.neighbourDir(ln, lk.a, lk.b); ok && d.Len() > 0 {
					key[ln] += (float64(d.X*nA.X) + float64(d.Y*nA.Y)) / d.Len()
				}
				if d, ok := l.neighbourDir(ln, lk.b, lk.a); ok && d.Len() > 0 {
					key[ln] += (float64(d.X*nB.X) + float64(d.Y*nB.Y)) / d.Len()
				}
			}
		}
		sort.SliceStable(lines, func(i, j int) bool { return key[lines[i]] < key[lines[j]] })
		widths := make([]float64, len(lines))
		total := 0.0
		for i, ln := range lines {
			widths[i] = l.lineWidth(ln)
			total += widths[i]
		}
		gap := l.opt.lineGap()
		total += float64(gap * float64(len(lines)-1))
		x := -total / 2
		for i, ln := range lines {
			slots[slotKey{k, ln}] = x + widths[i]/2
			x += widths[i] + gap
		}
		done[k] = true
	}
	return slots
}

func (l *layout) lineWidth(ln *scene.Line) float64 {
	w := l.s.LineStyle(ln).StrokeWidth
	if w <= 0 {
		w = 1
	}
	return w
}

// leftNormal is the unit normal to the left of d (y down: left of east
// is north).
func leftNormal(d geom.Point) geom.Point {
	n := d.Len()
	if n == 0 {
		return geom.Point{}
	}
	return geom.Pt(d.Y/n, -d.X/n)
}

// sizeStations makes each station wide enough to cover the lines drawn
// side by side through it.
func (l *layout) sizeStations(slots map[slotKey]float64) {
	reach := make([]float64, len(l.verts))
	for k, lk := range l.links {
		if lk.free() {
			continue
		}
		for _, ln := range lk.lines {
			r := math.Abs(slots[slotKey{k, ln}]) + l.lineWidth(ln)/2
			reach[lk.a] = math.Max(reach[lk.a], r)
			reach[lk.b] = math.Max(reach[lk.b], r)
		}
	}
	for v, vt := range l.verts {
		if vt.hub != nil {
			continue
		}
		d := l.markerSize(v, reach[v])
		vt.nodes[0].Size = geom.Pt(d, d)
	}
}

// markerSize is the size a station's marker is drawn at, the lines it
// carries reaching reach from its centre: a tick reaches its marker
// size past the lines, on the side of its name (the box covers either
// side); a station grows to hold its bundle, and two pt more for more
// than one line.
func (l *layout) markerSize(v int, reach float64) float64 {
	nd := l.verts[v].nodes[0]
	if nd.Shape == scene.Tick {
		return float64(2*reach) + float64(2*nd.Size.X)
	}
	d := math.Max(nd.Size.X, 2*reach+3)
	if len(l.linesAt(v)) > 1 {
		d = math.Max(d, nd.Size.X+2)
	}
	return d
}

// bundleReach is how far the lines at v reach from its centre once
// bundled: half the widest bundle of its links (lines and the gaps
// between them; the slots bundle gives, whatever their order).
func (l *layout) bundleReach(v int) float64 {
	r := 0.0
	gap := l.opt.lineGap()
	for _, lk := range l.links {
		if lk.free() || (lk.a != v && lk.b != v) || len(lk.lines) == 0 {
			continue
		}
		total := float64(gap * float64(len(lk.lines)-1))
		for _, ln := range lk.lines {
			total += l.lineWidth(ln)
		}
		r = math.Max(r, total/2)
	}
	return r
}

// linesAt lists the non-ferry lines with a link at v.
func (l *layout) linesAt(v int) []*scene.Line {
	var out []*scene.Line
	seen := map[*scene.Line]bool{}
	for _, lk := range l.links {
		if lk.a != v && lk.b != v {
			continue
		}
		for _, ln := range lk.lines {
			if !seen[ln] && ln.Mode != "ferry" {
				seen[ln] = true
				out = append(out, ln)
			}
		}
	}
	return out
}

// edgePoints is an edge's drawn polyline: its link's route, offset to
// its line's slot, oriented From to To, with ends moved onto hub
// members.
func (l *layout) edgePoints(lk *link, e *scene.Edge, slots map[slotKey]float64) []geom.Point {
	k := l.linkOf[[2]int{lk.a, lk.b}]
	off := 0.0
	if ln := l.s.Line(e.Line); ln != nil && len(lk.lines) > 1 {
		off = slots[slotKey{k, ln}]
	}
	pts := offsetPolyline(lk.route, off)
	if l.vertOf[e.From] != lk.a {
		for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
			pts[i], pts[j] = pts[j], pts[i]
		}
	}
	if from := l.s.Node(e.From); from != nil && l.verts[l.vertOf[e.From]].hub != nil {
		pts = attach(pts, from.Pos)
	}
	if to := l.s.Node(e.To); to != nil && l.verts[l.vertOf[e.To]].hub != nil {
		reverse(pts)
		pts = attach(pts, to.Pos)
		reverse(pts)
	}
	return pts
}

func reverse(p []geom.Point) {
	for i, j := 0, len(p)-1; i < j; i, j = i+1, j-1 {
		p[i], p[j] = p[j], p[i]
	}
}

// offsetPolyline shifts a polyline sideways by off along its left
// normal, mitring the corners.
func offsetPolyline(p []geom.Point, off float64) []geom.Point {
	out := make([]geom.Point, len(p))
	if off == 0 || len(p) < 2 {
		copy(out, p)
		return out
	}
	for i := range p {
		switch i {
		case 0:
			out[i] = p[0].Add(leftNormal(p[1].Sub(p[0])).Scale(off))
		case len(p) - 1:
			out[i] = p[i].Add(leftNormal(p[i].Sub(p[i-1])).Scale(off))
		default:
			n1 := leftNormal(p[i].Sub(p[i-1]))
			n2 := leftNormal(p[i+1].Sub(p[i]))
			m := n1.Add(n2)
			cos := (float64(m.X*n1.X) + float64(m.Y*n1.Y)) / math.Max(m.Len(), 1e-9)
			if m.Len() < 1e-9 || cos < 0.2 {
				out[i] = p[i].Add(n1.Scale(off))
				continue
			}
			out[i] = p[i].Add(m.Scale(off / m.Len() / cos))
		}
	}
	return out
}

// attach moves the start of a polyline onto q (a hub member beside the
// hub's centre). With a corner to spare, the first piece shifts sideways
// to pass through q, mitred against the next; a single straight piece
// instead leaves q at 45° and joins the original line a little further
// on, so every piece stays at a multiple of 45°.
func attach(p []geom.Point, q geom.Point) []geom.Point {
	if len(p) < 2 || p[0].Dist(q) < 0.25 {
		return p
	}
	d := p[1].Sub(p[0])
	u := d.Scale(1 / d.Len())
	n := leftNormal(d)
	delta := q.Sub(p[0])
	along := float64(delta.X*u.X) + float64(delta.Y*u.Y)
	side := float64(delta.X*n.X) + float64(delta.Y*n.Y)
	if len(p) == 2 {
		join := along + math.Abs(side)
		if math.Abs(side) < 0.25 || join >= d.Len()-0.5 {
			return []geom.Point{q, p[1]}
		}
		return []geom.Point{q, p[0].Add(u.Scale(join)), p[1]}
	}
	a1 := p[1].Add(n.Scale(side))
	if x, ok := intersect(q, q.Add(d), p[1], p[2]); ok {
		a1 = x
	}
	return append([]geom.Point{q, a1}, p[2:]...)
}

// intersect is where the lines ab and cd meet.
func intersect(a, b, c, d geom.Point) (geom.Point, bool) {
	r, s := b.Sub(a), d.Sub(c)
	den := float64(r.X*s.Y) - float64(r.Y*s.X)
	if math.Abs(den) < 1e-9 {
		return geom.Point{}, false
	}
	t := (float64((c.X-a.X)*s.Y) - float64((c.Y-a.Y)*s.X)) / den
	return a.Add(r.Scale(t)), true
}

// toBezier turns a polyline into cubic Bézier control points: straight
// pieces as degenerate cubics, each corner rounded with radius r (less
// where the pieces are short).
func toBezier(p []geom.Point, r float64) geom.Bezier {
	if len(p) < 2 {
		return nil
	}
	line := func(out geom.Bezier, a, b geom.Point) geom.Bezier {
		return append(out, a.Add(b.Sub(a).Scale(1.0/3)), a.Add(b.Sub(a).Scale(2.0/3)), b)
	}
	out := geom.Bezier{p[0]}
	cur := p[0]
	for i := 1; i < len(p)-1; i++ {
		in, outd := p[i].Sub(p[i-1]), p[i+1].Sub(p[i])
		rr := math.Min(r, math.Min(in.Len(), outd.Len())/2)
		if rr < 0.5 || angleBetween(in, outd) < 1e-3 {
			out = line(out, cur, p[i])
			cur = p[i]
			continue
		}
		a := p[i].Sub(in.Scale(rr / in.Len()))
		b := p[i].Add(outd.Scale(rr / outd.Len()))
		out = line(out, cur, a)
		// A cubic through the corner's tangent points: controls part way to
		// the corner (0.55 for a quarter circle).
		out = append(out, a.Add(p[i].Sub(a).Scale(0.55)), b.Add(p[i].Sub(b).Scale(0.55)), b)
		cur = b
	}
	return line(out, cur, p[len(p)-1])
}

// smooth is an edge drawn as one cubic from p0 to p3 (its ends, offset
// to its line's slot) whose ends follow the line's direction through
// its stops: at a stop between two others the mean of the directions
// in and out, at a terminus the link's own. Neighbouring links of a
// line so join without a corner. Lines drawn side by side on a link
// share their ends' directions, so they stay side by side and never
// cross on it: where they part at a stop (or one ends there) the curve
// leaves the stop in the link's own direction, and they bend apart on
// the links beyond.
func (l *layout) smooth(lk *link, e *scene.Edge, p0, p3 geom.Point) geom.Bezier {
	from, to := l.vertOf[e.From], l.vertOf[e.To]
	a, b := l.verts[from].pos, l.verts[to].pos
	d := b.Sub(a)
	n := d.Len()
	if n < 1e-9 {
		return toBezier([]geom.Point{p0, p3}, 0)
	}
	u := d.Scale(1 / n)
	ta, tb := u, u
	if own, ok := lk.leaving(a); ok && own.Len() > 0 {
		ta = unit(own)
	}
	if own, ok := lk.leaving(b); ok && own.Len() > 0 {
		tb = unit(own).Scale(-1)
	}
	if ln := l.s.Line(e.Line); ln != nil {
		if prev, ok := l.sharedDir(lk, ln, from, to); ok {
			ta = unit(u.Sub(prev.Scale(1 / prev.Len())))
		}
		if next, ok := l.sharedDir(lk, ln, to, from); ok {
			tb = unit(u.Add(next.Scale(1 / next.Len())))
		}
	}
	if ta == (geom.Point{}) {
		ta = u
	}
	if tb == (geom.Point{}) {
		tb = u
	}
	k := p3.Sub(p0).Len() / 3
	return geom.Bezier{p0, p0.Add(ta.Scale(k)), p3.Sub(tb.Scale(k)), p3}
}

// sharedDir is the direction line ln goes on in from vertex at, away
// from other (neighbourDir), when every line drawn on the link lk goes
// on to the same vertex there; ok is false when ln ends at at or the
// link's lines part there.
func (l *layout) sharedDir(lk *link, ln *scene.Line, at, other int) (geom.Point, bool) {
	o, ok := l.neighbourVert(ln, at, other)
	if !ok {
		return geom.Point{}, false
	}
	for _, x := range lk.lines {
		if x == ln {
			continue
		}
		if ox, ok := l.neighbourVert(x, at, other); !ok || ox != o {
			return geom.Point{}, false
		}
	}
	d, ok := l.neighbourDir(ln, at, other)
	if !ok || d.Len() == 0 {
		return geom.Point{}, false
	}
	return d, true
}

// neighbourVert is the vertex line ln goes on to from at, away from
// other; ok is false where it ends.
func (l *layout) neighbourVert(ln *scene.Line, at, other int) (int, bool) {
	var vs []int
	for _, st := range ln.Stops {
		v, ok := l.vertOf[st]
		if ok && (len(vs) == 0 || vs[len(vs)-1] != v) {
			vs = append(vs, v)
		}
	}
	for i := range vs {
		if vs[i] != at {
			continue
		}
		for _, j := range []int{i - 1, i + 1} {
			if j >= 0 && j < len(vs) && vs[j] != other {
				return vs[j], true
			}
		}
	}
	return 0, false
}

func unit(p geom.Point) geom.Point {
	n := p.Len()
	if n < 1e-9 {
		return geom.Point{}
	}
	return p.Scale(1 / n)
}

// leaving is the direction the link's route leaves p in, when p is one
// of its ends.
func (lk *link) leaving(p geom.Point) (geom.Point, bool) {
	r := lk.route
	switch {
	case r[0].Dist(p) < 0.01:
		return r[1].Sub(r[0]), true
	case r[len(r)-1].Dist(p) < 0.01:
		return r[len(r)-2].Sub(r[len(r)-1]), true
	}
	return geom.Point{}, false
}

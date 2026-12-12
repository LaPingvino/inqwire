package metro

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Context lines: a line shown for orientation beside the network a map
// is about (a main-line railway between two hubs of a light-metro map).
// Drawn as its own link it would take the shortest octilinear way
// between its stops, an invented route across the map; instead it runs
// alongside the corridor of other lines that already joins its stops,
// on the side its own straight way lies, passing beside (not through)
// the stations it does not call at. It takes no part in the schematic
// optimisation, as a ferry does not.

// contextGap is the space between a context line and the bundle it runs
// beside, in points: enough to clear the stations' outlines.
const contextGap = 3.0

// corridorStraight is how much longer than the straight way between
// its stops the corridor of other lines may be for a two-stop line to be
// drawn beside it by default. Longer, and the line is drawn as its own
// link: Lisboa–Évora is not drawn via Faro because Lisboa–Faro and
// Faro–Évora are lines too.
const corridorStraight = 1.3

// pathLength is the projected length of a path of links.
func (l *layout) pathLength(path []int) float64 {
	t := 0.0
	for _, j := range path {
		t += l.p0[l.links[j].a].Dist(l.p0[l.links[j].b])
	}
	return t
}

// corridors finds, for every link of a context line, the path of other
// links between its ends.
func (l *layout) corridors() {
	for k, lk := range l.links {
		if lk.ferry || len(lk.lines) != 1 {
			continue
		}
		ln := lk.lines[0]
		switch ln.Context {
		case "corridor":
		case "":
			if len(l.lineVerts(ln.Stops)) != 2 {
				continue
			}
		default:
			continue
		}
		path := l.corridorPath(k)
		if len(path) < 2 {
			continue // nothing to run beside: an ordinary link
		}
		if ln.Context == "" && l.pathLength(path) > corridorStraight*l.p0[lk.a].Dist(l.p0[lk.b])+1e-6 {
			continue // the others go round about: its own straight way is the corridor
		}
		lk.context = path
	}
}

// corridorPath is the shortest path (by projected length) from link k's
// a to its b over the other non-ferry, non-context links, as link
// indices; nil when there is none.
func (l *layout) corridorPath(k int) []int {
	from, to := l.links[k].a, l.links[k].b
	n := len(l.verts)
	dist := make([]float64, n)
	prev := make([]int, n)
	done := make([]bool, n)
	for i := range dist {
		dist[i], prev[i] = math.Inf(1), -1
	}
	dist[from] = 0
	for {
		u := -1
		for v := range dist {
			if !done[v] && !math.IsInf(dist[v], 1) && (u < 0 || dist[v] < dist[u]) {
				u = v
			}
		}
		if u < 0 || u == to {
			break
		}
		done[u] = true
		for j, o := range l.links {
			if j == k || o.ferry || o.context != nil || (o.a != u && o.b != u) || isContext(o) {
				continue
			}
			v := o.a
			if v == u {
				v = o.b
			}
			if d := dist[u] + l.p0[u].Dist(l.p0[v]); d < dist[v]-1e-9 {
				dist[v], prev[v] = d, j
			}
		}
	}
	if math.IsInf(dist[to], 1) {
		return nil
	}
	var path []int
	for v := to; v != from; {
		j := prev[v]
		path = append([]int{j}, path...)
		if l.links[j].a == v {
			v = l.links[j].b
		} else {
			v = l.links[j].a
		}
	}
	return path
}

// isContext reports whether every line on a link is marked as a
// context line drawn alongside others (a candidate, before corridors
// are found).
func isContext(lk *link) bool {
	if len(lk.lines) == 0 {
		return false
	}
	for _, ln := range lk.lines {
		if ln.Context != "corridor" {
			return false
		}
	}
	return true
}

// free reports whether a link is left out of the schematic
// optimisation: a ferry, or a context line running beside a corridor.
func (lk *link) free() bool { return lk.ferry || lk.context != nil }

// contextRoute is the centre line of a context link's corridor, from
// its a to its b.
func (l *layout) contextRoute(lk *link) []geom.Point {
	var pts []geom.Point
	at := lk.a
	for _, j := range lk.context {
		r := append([]geom.Point(nil), l.links[j].route...)
		next := l.links[j].b
		if l.links[j].a != at {
			reverse(r)
			next = l.links[j].a
		}
		if len(pts) > 0 {
			r = r[1:]
		}
		pts = append(pts, r...)
		at = next
	}
	return pts
}

// contextPoints is a context edge's drawn polyline: beside each
// corridor link, past the lines bundled there, on the side the context
// line's own straight way lies; oriented From to To, ends on hub
// members.
func (l *layout) contextPoints(lk *link, e *scene.Edge, slots map[slotKey]float64) []geom.Point {
	ln := l.s.Line(e.Line)
	w := 1.0
	if ln != nil {
		w = l.lineWidth(ln)
	}
	// The side: where the straight way's middle lies, seen from the
	// corridor's middle.
	centre := lk.route
	a, b := l.verts[lk.a].pos, l.verts[lk.b].pos
	mid := a.Add(b).Scale(0.5)
	var best geom.Point
	bestD := math.Inf(1)
	side := 1.0
	for i := 1; i < len(centre); i++ {
		p0, p1 := centre[i-1], centre[i]
		if d := geom.SegmentDist(p0, p1, mid); d < bestD {
			bestD = d
			best = leftNormal(p1.Sub(p0))
			q := mid.Sub(p0)
			if q.X*best.X+q.Y*best.Y < 0 {
				side = -1
			} else {
				side = 1
			}
		}
	}
	// One offset along the whole corridor, past its widest bundle, so the
	// corners mitre cleanly.
	reach := 0.0
	for _, j := range lk.context {
		c := l.links[j]
		for _, o := range c.lines {
			off := 0.0
			if len(c.lines) > 1 {
				off = slots[slotKey{j, o}]
			}
			reach = math.Max(reach, math.Abs(off)+l.lineWidth(o)/2)
		}
	}
	pts := offsetPolyline(centre, side*(reach+contextGap+w/2))
	pts = dedupe(pts)
	if l.vertOf[e.From] != lk.a {
		reverse(pts)
	}
	// Each end joins its station (a hub member) straight: shifting the
	// first piece onto it, as an ordinary link does, would put the line
	// on the wrong side of the bundle.
	if from := l.s.Node(e.From); from != nil {
		pts = append([]geom.Point{from.Pos}, pts...)
	}
	if to := l.s.Node(e.To); to != nil {
		pts = append(pts, to.Pos)
	}
	return dedupe(pts)
}

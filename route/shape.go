package route

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
)

// clearOf reports whether segment ab keeps clear of every node box
// (its own ends' boxes it may touch, never enter) and title, and
// crosses no group frame more often than the run of the path it
// replaces (pts[i..j]) does.
func (r *router) clearOf(j *job, a, b geom.Point, pts geom.Polyline, i, k int) bool {
	for n, box := range r.nodes {
		g := box.Inset(-(Clear - 1))
		if n == j.tail.node || n == j.head.node {
			g = box.Inset(0.5)
		}
		if geom.SegmentLengthIn(a, b, g) > 0 {
			return false
		}
	}
	for _, t := range r.titles {
		if geom.SegmentLengthIn(a, b, t.Inset(-1)) > 0 {
			return false
		}
	}
	for _, f := range r.frames {
		if frameCrossings(f, geom.Polyline{a, b}) > frameCrossings(f, pts[i:k+1]) {
			return false
		}
	}
	return true
}

// frameCrossings counts how often p crosses the frame of box f.
func frameCrossings(f geom.Rect, p geom.Polyline) int {
	n := 0
	in := f.Contains(p[0])
	for _, q := range p[1:] {
		if f.Contains(q) != in {
			n++
			in = !in
		}
	}
	return n
}

// pull pulls a path taut: from its tail's stub, straight to the
// furthest later corner it can reach clear of the obstacles, and so on
// to the head's stub; the ports and stubs stay, so the path still
// leaves and enters its nodes square to their sides.
func (r *router) pull(j *job, pts geom.Polyline) geom.Polyline {
	if len(pts) <= 4 {
		return pts
	}
	last := len(pts) - 2 // the head's stub
	out := geom.Polyline{pts[0], pts[1]}
	i := 1
	for i < last {
		next := i + 1
		for k := last; k > i+1; k-- {
			if r.clearOf(j, pts[i], pts[k], pts, i, k) {
				next = k
				break
			}
		}
		out = append(out, pts[next])
		i = next
	}
	out = append(out, pts[len(pts)-1])
	return out
}

// round is a path with its corners rounded: each corner a cubic from a
// point before it to one after it, as far as half of each straight
// run and cornerMax, and less where the curve would cut into a node.
func (r *router) round(j *job, p geom.Polyline) geom.Bezier {
	if len(p) < 3 {
		return geom.Straight(p)
	}
	out := geom.Bezier{p[0]}
	cur := p[0]
	line := func(to geom.Point) {
		d := to.Sub(cur)
		out = append(out, cur.Add(d.Scale(1.0/3)), cur.Add(d.Scale(2.0/3)), to)
		cur = to
	}
	for i := 1; i+1 < len(p); i++ {
		v, a, b := p[i], p[i-1], p[i+1]
		la, lb := v.Dist(a), v.Dist(b)
		if la == 0 || lb == 0 {
			continue
		}
		ra := la / 2
		if i == 1 {
			ra = la // the first run is the stub: may be curved all along
		}
		rb := lb / 2
		if i+2 == len(p) {
			rb = lb
		}
		rad := math.Min(cornerMax, math.Min(ra, rb))
		for ; rad > 0.5; rad /= 2 {
			p1 := snapPt(v.Add(a.Sub(v).Scale(rad / la)))
			p2 := snapPt(v.Add(b.Sub(v).Scale(rad / lb)))
			c1 := snapPt(p1.Add(v.Sub(p1).Scale(0.6)))
			c2 := snapPt(p2.Add(v.Sub(p2).Scale(0.6)))
			curve := geom.Bezier{p1, c1, c2, p2}.Flatten(6)
			ok := true
			for k := 0; k+1 < len(curve) && ok; k++ {
				ok = r.clearOf(j, curve[k], curve[k+1], geom.Polyline{curve[k], curve[k+1]}, 0, 1)
			}
			if ok {
				line(p1)
				out = append(out, c1, c2, p2)
				cur = p2
				break
			}
		}
		if rad <= 0.5 {
			line(v)
		}
	}
	line(p[len(p)-1])
	return out
}

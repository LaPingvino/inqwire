package geom

import (
	"math"
	"sort"
)

// Difference is the part of the subject (rings filled even-odd) outside
// the clip (rings filled even-odd): its rings, filled even-odd. It is a
// boolean difference of concave polygons with holes, made by cutting
// every edge where the two meet and keeping the subject's edges outside
// the clip and the clip's inside the subject, joined into rings.
//
// So that two subjects sharing a border (neighbouring regions) cut it
// alike, each crossing is computed from the subject's segment in a
// canonical order of its ends: the same segment, walked either way,
// gives the same point to the last bit, and the cut borders still meet
// vertex for vertex (geom.Topology joins them). Products are rounded
// on their own (no fused multiply-add) and the pieces are kept by a
// containment test of their midpoints, so the answer is the same on
// every machine.
//
// Degenerate input is settled by a fixed rule, not exactly: an edge of
// the subject lying along an edge of the clip is kept or not by its
// midpoint's containment, and a ring that cannot be closed (which that
// can make) is dropped. Rings of less than three points or no area are
// dropped. A subject the clip does not meet is returned as it is.
func Difference(subject, clip []Polygon) []Polygon {
	if len(subject) == 0 {
		return nil
	}
	if len(clip) == 0 {
		return subject
	}
	cb := Rect{}
	for i, c := range clip {
		if i == 0 {
			cb = c.Bounds()
		} else {
			cb = cb.Union(c.Bounds())
		}
	}
	sb := Rect{}
	for i, s := range subject {
		if i == 0 {
			sb = s.Bounds()
		} else {
			sb = sb.Union(s.Bounds())
		}
	}
	if !boxesMeet(sb, cb) {
		return subject
	}
	type cut struct {
		at  Point
		key float64 // order along the edge
	}
	type edge struct {
		a, b Point
		cuts []cut
	}
	edges := func(rings []Polygon) []edge {
		var out []edge
		for _, r := range rings {
			o := openRing(r)
			for i := range o {
				a, b := o[i], o[(i+1)%len(o)]
				if a != b {
					out = append(out, edge{a: a, b: b})
				}
			}
		}
		return out
	}
	se, ce := edges(subject), edges(clip)
	crossed := false
	for i := range se {
		s := &se[i]
		sbox := segBox(s.a, s.b)
		for j := range ce {
			c := &ce[j]
			if !boxesMeet(sbox, segBox(c.a, c.b)) {
				continue
			}
			p, ok := crossing(s.a, s.b, c.a, c.b)
			if !ok {
				continue
			}
			crossed = true
			if p != s.a && p != s.b {
				s.cuts = append(s.cuts, cut{p, dist2(s.a, p)})
			}
			if p != c.a && p != c.b {
				c.cuts = append(c.cuts, cut{p, dist2(c.a, p)})
			}
		}
	}
	if !crossed {
		// no border meets: the subject is wholly in the clip, wholly
		// outside it, or round it (the clip a hole in it)
		in := 0
		for _, s := range subject {
			if s.inside(clip) {
				in++
			}
		}
		if in == len(subject) {
			return nil
		}
		if in == 0 {
			out := append([]Polygon(nil), subject...)
			for _, c := range clip {
				if len(c) > 0 && evenOdd(subject, c[0]) {
					out = append(out, c)
				}
			}
			return out
		}
	}
	type piece struct{ a, b Point }
	split := func(e edge) []piece {
		sort.SliceStable(e.cuts, func(i, j int) bool { return e.cuts[i].key < e.cuts[j].key })
		var out []piece
		prev := e.a
		for _, c := range e.cuts {
			if c.at != prev {
				out = append(out, piece{prev, c.at})
				prev = c.at
			}
		}
		if prev != e.b {
			out = append(out, piece{prev, e.b})
		}
		return out
	}
	var kept []piece
	for _, e := range se {
		for _, p := range split(e) {
			if !evenOdd(clip, mid(p.a, p.b)) {
				kept = append(kept, p)
			}
		}
	}
	for _, e := range ce {
		for _, p := range split(e) {
			if evenOdd(subject, mid(p.a, p.b)) {
				kept = append(kept, p)
			}
		}
	}
	// join the pieces into rings: at every point the pieces meeting
	// there, in the order kept (subject before clip, each in order)
	at := map[Point][]int{}
	for i, p := range kept {
		at[p.a] = append(at[p.a], i)
		at[p.b] = append(at[p.b], i)
	}
	used := make([]bool, len(kept))
	var out []Polygon
	for i := range kept {
		if used[i] {
			continue
		}
		used[i] = true
		start := kept[i].a
		ring := Polygon{kept[i].a}
		cur := kept[i].b
		ok := true
		for cur != start {
			ring = append(ring, cur)
			next := -1
			for _, k := range at[cur] {
				if !used[k] {
					next = k
					break
				}
			}
			if next < 0 {
				ok = false
				break
			}
			used[next] = true
			if kept[next].a == cur {
				cur = kept[next].b
			} else {
				cur = kept[next].a
			}
		}
		if ok && len(ring) >= 3 && ring.Area() > 0 {
			out = append(out, ring)
		}
	}
	return out
}

// crossing is where segment a–b meets segment c–d, ends included; ok
// false when they do not meet or run parallel. The point is computed
// from a–b with its ends in canonical order, so a–b and b–a give the
// same point.
func crossing(a, b, c, d Point) (Point, bool) {
	if less(b, a) {
		a, b = b, a
	}
	if less(d, c) {
		c, d = d, c
	}
	r := b.Sub(a)
	s := d.Sub(c)
	den := float64(r.X*s.Y) - float64(r.Y*s.X)
	if den == 0 {
		return Point{}, false
	}
	qp := c.Sub(a)
	t := (float64(qp.X*s.Y) - float64(qp.Y*s.X)) / den
	u := (float64(qp.X*r.Y) - float64(qp.Y*r.X)) / den
	if t < 0 || t > 1 || u < 0 || u > 1 {
		return Point{}, false
	}
	switch {
	case t == 0:
		return a, true
	case t == 1:
		return b, true
	case u == 0:
		return c, true
	case u == 1:
		return d, true
	}
	return Point{a.X + float64(t*r.X), a.Y + float64(t*r.Y)}, true
}

// evenOdd reports whether p lies inside rings filled even-odd.
func evenOdd(rings []Polygon, p Point) bool {
	in := false
	for _, r := range rings {
		if r.Contains(p) {
			in = !in
		}
	}
	return in
}

// inside reports whether ring r lies in the clip (by its first point
// not on the clip's border: the rings do not cross).
func (pg Polygon) inside(clip []Polygon) bool {
	if len(pg) == 0 {
		return false
	}
	return evenOdd(clip, pg[0])
}

func mid(a, b Point) Point { return Point{(a.X + b.X) / 2, (a.Y + b.Y) / 2} }

func dist2(a, b Point) float64 {
	d := b.Sub(a)
	return float64(d.X*d.X) + float64(d.Y*d.Y)
}

func segBox(a, b Point) Rect {
	return Rect{Point{math.Min(a.X, b.X), math.Min(a.Y, b.Y)}, Point{math.Max(a.X, b.X), math.Max(a.Y, b.Y)}}
}

// boxesMeet reports whether two boxes meet, edges included (a segment's
// box may have no area).
func boxesMeet(a, b Rect) bool {
	return a.Min.X <= b.Max.X && b.Min.X <= a.Max.X && a.Min.Y <= b.Max.Y && b.Min.Y <= a.Max.Y
}

package metro

import "github.com/LaPingvino/inqwire/geom"

// Areas (water, land, parks) are projected like the stations, then moved
// by the same displacement the schematic layout gave the stations near
// them (inverse-distance weighting), so a shore keeps its place between
// the stations on either side of it. Then each ring is simplified
// (Douglas–Peucker within the tolerance) and, in the schematic layout,
// every remaining piece is drawn as at most two pieces at multiples of
// 45°, the corner on the side where the original shore runs. The
// tolerance is small (a third of the grid by default), so a coast is
// simplified but stays recognisable: bays and peninsulas wider than the
// tolerance survive.

func (l *layout) areas() {
	tol := l.opt.Simplify
	if tol <= 0 {
		tol = l.grid / 3
	}
	for _, a := range l.s.Areas {
		a.Rings = nil
		for _, gr := range a.GeoRings {
			ring := make([]geom.Point, len(gr))
			for i, g := range gr {
				ring[i] = l.warp(l.toPage(g))
			}
			if l.opt.Schematic {
				ring = octiRing(ring, tol)
			}
			a.Rings = append(a.Rings, geom.Polygon(ring))
		}
		if a.GeoAnchor != nil {
			p := l.warp(l.toPage(*a.GeoAnchor))
			a.Anchor = &p
		}
	}
}

// warp moves a page point by the stations' displacement around it.
func (l *layout) warp(p geom.Point) geom.Point {
	if !l.opt.Schematic || len(l.verts) == 0 {
		return p
	}
	soft := sq(l.grid)
	var sum geom.Point
	wsum := 0.0
	for v, vt := range l.verts {
		d := vt.pos.Sub(l.p0[v])
		dist2 := sq(p.X-l.p0[v].X) + sq(p.Y-l.p0[v].Y)
		w := 1 / sq(dist2+soft)
		sum = sum.Add(d.Scale(w))
		wsum += w
	}
	return p.Add(sum.Scale(1 / wsum))
}

// simplify returns the indices Douglas–Peucker keeps of an open
// polyline, ends included.
func simplify(p []geom.Point, tol float64) []int {
	if len(p) < 3 {
		idx := make([]int, len(p))
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	keep := make([]bool, len(p))
	keep[0], keep[len(p)-1] = true, true
	var rec func(i, j int)
	rec = func(i, j int) {
		best, bestD := -1, tol
		for k := i + 1; k < j; k++ {
			if d := geom.SegmentDist(p[i], p[j], p[k]); d > bestD {
				best, bestD = k, d
			}
		}
		if best >= 0 {
			keep[best] = true
			rec(i, best)
			rec(best, j)
		}
	}
	rec(0, len(p)-1)
	var out []int
	for i, k := range keep {
		if k {
			out = append(out, i)
		}
	}
	return out
}

// octiRing simplifies a closed ring and draws each kept piece at
// multiples of 45°.
func octiRing(ring []geom.Point, tol float64) []geom.Point {
	n := len(ring)
	if n < 4 {
		return ring
	}
	// Split the ring at its point farthest from the first one, so both
	// halves are simplified as open lines.
	far, farD := 0, -1.0
	for i, p := range ring {
		if d := p.Dist(ring[0]); d > farD {
			far, farD = i, d
		}
	}
	open := append(append([]geom.Point(nil), ring...), ring[0])
	var kept []int
	for _, half := range [][2]int{{0, far}, {far, n}} {
		idx := simplify(open[half[0]:half[1]+1], tol)
		for _, i := range idx[:len(idx)-1] {
			kept = append(kept, half[0]+i)
		}
	}
	if len(kept) < 3 {
		return ring
	}
	var out []geom.Point
	for k, i := range kept {
		j := n
		if k+1 < len(kept) {
			j = kept[k+1]
		}
		a, b := open[i], open[j]
		out = append(out, a)
		if octilinear(b.Sub(a)) || a.Dist(b) < 1 {
			continue
		}
		// The corner on the side where the original shore between them
		// runs: nearer the original points' centre.
		var c geom.Point
		m := 0
		for t := i + 1; t < j; t++ {
			c = c.Add(open[t])
			m++
		}
		cs := corners(a, b)
		pick := cs[0]
		if m > 0 {
			c = c.Scale(1 / float64(m))
			if cs[1].Dist(c) < cs[0].Dist(c) {
				pick = cs[1]
			}
		} else {
			// No points between: the corner on the outer side of the ring
			// would bulge; take the one nearer the ring's straight piece.
			mid := a.Add(b).Scale(0.5)
			if cs[1].Dist(mid) < cs[0].Dist(mid) {
				pick = cs[1]
			}
		}
		out = append(out, pick)
	}
	return dedupe(out)
}

func dedupe(p []geom.Point) []geom.Point {
	var out []geom.Point
	for _, q := range p {
		if len(out) == 0 || out[len(out)-1].Dist(q) > 0.01 {
			out = append(out, q)
		}
	}
	if len(out) > 1 && out[0].Dist(out[len(out)-1]) < 0.01 {
		out = out[:len(out)-1]
	}
	return out
}

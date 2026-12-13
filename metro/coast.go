package metro

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
)

// Areas (water, land, parks) are projected like the stations, then moved
// by the same displacement the schematic layout gave the stations near
// them (inverse-distance weighting), so a shore keeps its place between
// the stations on either side of it. A ring far bigger than the map (a
// whole estuary behind a town map) is first clipped to the canvas and a
// margin around it. Then each ring is simplified (Douglas–Peucker within
// the tolerance) and, in the schematic layout, every remaining piece is
// drawn at multiples of 45°, the corner on the side where the original
// shore runs, and the corners are rounded as the lines' are. The
// tolerance is small (a third of the grid by default), so bays and
// peninsulas wider than it survive; and no simplification or corner may
// put a station on the other side of the shore than the full ring has
// it: where one would, more of the shore is kept.

func (l *layout) areas() {
	tol := l.opt.Simplify
	if tol <= 0 {
		tol = l.grid / 3
	}
	clip := l.s.Canvas.Inset(-3 * l.grid)
	keep := l.keepDry()
	for _, a := range l.s.Areas {
		if a.Region || len(a.Members) > 0 || a.SectorOf != "" {
			if a.GeoAnchor != nil && a.SectorOf == "" {
				p := l.warp(l.toPage(*a.GeoAnchor))
				a.Anchor = &p
			}
			continue // regions (regions.go)
		}
		a.Rings = nil
		for _, gr := range a.GeoRings {
			ring := make([]geom.Point, len(gr))
			for i, g := range gr {
				ring[i] = l.warp(l.toPage(g))
			}
			if !clip.Empty() {
				ring = clipRing(ring, clip)
			}
			if len(ring) < 3 {
				continue
			}
			if l.opt.Schematic {
				ring = roundRing(setRing(ring, tol, keep, l.opt.step()), l.grid/2)
			}
			a.Rings = append(a.Rings, geom.Polygon(ring))
		}
		if a.GeoAnchor != nil {
			p := l.warp(l.toPage(*a.GeoAnchor))
			a.Anchor = &p
		}
	}
	l.regions()
	l.dryStations()
}

// keepDry lists the places a simplified ring must keep on the same side
// as the full ring: every station (a little ring around it, so a shore
// does not graze it either) and the anchors of named features.
func (l *layout) keepDry() []geom.Point {
	var pts []geom.Point
	r := 0.7 * StationRadius
	for _, v := range l.verts {
		for _, nd := range v.nodes {
			p := v.pos
			if nd.Pinned && nd.Positioned {
				p = nd.Pos
			}
			pts = append(pts, p)
			for _, d := range [][2]float64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				pts = append(pts, p.Add(geom.Pt(d[0]*r, d[1]*r)))
			}
		}
	}
	for _, f := range l.s.Areas {
		if f.GeoAnchor != nil {
			pts = append(pts, l.warp(l.toPage(*f.GeoAnchor)))
		}
	}
	return pts
}

// StationRadius is the radius around a station the shore keeps clear of,
// in points (a station's circle and a little more).
const StationRadius = 6.0

// dryStations is the last word on the shore: a station that ended up on
// the other side of a water ring than its geographic position has (the
// warp could not keep a shore between two stations moved apart) gets the
// ring pushed back around it, the nearest ring points moved just past
// it.
func (l *layout) dryStations() {
	for _, a := range l.s.Areas {
		if len(a.GeoRings) == 0 || a.Kind != "water" {
			continue
		}
		for _, v := range l.verts {
			for _, nd := range v.nodes {
				if nd.Geo == nil {
					continue
				}
				wetGeo := false
				for _, gr := range a.GeoRings {
					ring := make(geom.Polygon, len(gr))
					for i, g := range gr {
						ring[i] = l.toPage(g)
					}
					if ring.Contains(l.toPage(*nd.Geo)) {
						wetGeo = !wetGeo
					}
				}
				p := nd.Pos
				if !nd.Positioned {
					p = v.pos
				}
				for ri, ring := range a.Rings {
					if ring.Contains(p) == wetGeo || wetGeo {
						continue
					}
					a.Rings[ri] = pushOut(ring, p, StationRadius)
				}
			}
		}
	}
}

// pushOut moves the ring points that lie within reach of p, inside the
// ring, out along the direction from p until they are r from it, so p
// lies outside the ring with r to spare.
func pushOut(ring geom.Polygon, p geom.Point, r float64) geom.Polygon {
	out := append(geom.Polygon(nil), ring...)
	for iter := 0; iter < 4 && out.Contains(p); iter++ {
		// The nearest edge: move its two ends across p.
		best, bestD := 0, math.Inf(1)
		for i := range out {
			j := (i + 1) % len(out)
			if d := geom.SegmentDist(out[i], out[j], p); d < bestD {
				best, bestD = i, d
			}
		}
		i, j := best, (best+1)%len(out)
		// The edge's normal pointing from p towards the edge.
		e := out[j].Sub(out[i])
		n := geom.Pt(-e.Y, e.X)
		if n.Len() == 0 {
			break
		}
		n = n.Scale(1 / n.Len())
		mid := out[i].Add(e.Scale(0.5))
		if (mid.X-p.X)*n.X+(mid.Y-p.Y)*n.Y < 0 {
			n = n.Scale(-1)
		}
		// Shift the edge so that it passes r beyond p, on the far side.
		cur := float64((out[i].X-p.X)*n.X) + float64((out[i].Y-p.Y)*n.Y)
		shift := -(cur + r)
		out[i] = out[i].Add(n.Scale(shift))
		out[j] = out[j].Add(n.Scale(shift))
	}
	return out
}

// warp moves a page point by the stations' displacement around it. The
// weighting is sharp near a station (a shore beside it moves with it)
// and smooth between stations.
func (l *layout) warp(p geom.Point) geom.Point {
	if !l.opt.Schematic || len(l.verts) == 0 {
		return p
	}
	soft := sq(0.5 * l.grid)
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

// clipRing clips a closed ring to a rectangle (Sutherland–Hodgman). A
// concave ring may come out with pieces running along the rectangle's
// edge; the rectangle is past the canvas, so those are never seen.
func clipRing(ring []geom.Point, r geom.Rect) []geom.Point {
	inside := []func(geom.Point) bool{
		func(p geom.Point) bool { return p.X >= r.Min.X },
		func(p geom.Point) bool { return p.X <= r.Max.X },
		func(p geom.Point) bool { return p.Y >= r.Min.Y },
		func(p geom.Point) bool { return p.Y <= r.Max.Y },
	}
	cross := []func(a, b geom.Point) geom.Point{
		func(a, b geom.Point) geom.Point { return lerpX(a, b, r.Min.X) },
		func(a, b geom.Point) geom.Point { return lerpX(a, b, r.Max.X) },
		func(a, b geom.Point) geom.Point { return lerpY(a, b, r.Min.Y) },
		func(a, b geom.Point) geom.Point { return lerpY(a, b, r.Max.Y) },
	}
	out := ring
	for k := range inside {
		in := out
		out = nil
		for i, cur := range in {
			prev := in[(i+len(in)-1)%len(in)]
			ci, pi := inside[k](cur), inside[k](prev)
			switch {
			case ci && pi:
				out = append(out, cur)
			case ci && !pi:
				out = append(out, cross[k](prev, cur), cur)
			case !ci && pi:
				out = append(out, cross[k](prev, cur))
			}
		}
		if len(out) == 0 {
			return nil
		}
	}
	return dedupe(out)
}

func lerpX(a, b geom.Point, x float64) geom.Point {
	t := (x - a.X) / (b.X - a.X)
	return geom.Pt(x, a.Y+t*(b.Y-a.Y))
}

func lerpY(a, b geom.Point, y float64) geom.Point {
	t := (y - a.Y) / (b.Y - a.Y)
	return geom.Pt(a.X+t*(b.X-a.X), y)
}

// simplify returns the indices Douglas–Peucker keeps of an open
// polyline, ends included. A piece is also split when one of the keep
// points lies between it and the original line (the shore would move
// across it).
func simplify(p []geom.Point, tol float64, keep []geom.Point) []int {
	if len(p) < 3 {
		idx := make([]int, len(p))
		for i := range idx {
			idx[i] = i
		}
		return idx
	}
	kept := make([]bool, len(p))
	kept[0], kept[len(p)-1] = true, true
	var rec func(i, j int)
	rec = func(i, j int) {
		best, bestD := -1, tol
		for k := i + 1; k < j; k++ {
			if d := geom.SegmentDist(p[i], p[j], p[k]); d > bestD {
				best, bestD = k, d
			}
		}
		if best < 0 && j > i+1 && between(p[i:j+1], keep) {
			// Within the tolerance, but a station would change sides: keep
			// the farthest point all the same.
			bestD = -1
			for k := i + 1; k < j; k++ {
				if d := geom.SegmentDist(p[i], p[j], p[k]); d > bestD {
					best, bestD = k, d
				}
			}
		}
		if best >= 0 {
			kept[best] = true
			rec(i, best)
			rec(best, j)
		}
	}
	rec(0, len(p)-1)
	var out []int
	for i, k := range kept {
		if k {
			out = append(out, i)
		}
	}
	return out
}

// between reports whether a keep point lies in the region between the
// open polyline p and its chord (the polygon p closes with the chord).
func between(p []geom.Point, keep []geom.Point) bool {
	pg := geom.Polygon(p)
	b := pg.Bounds()
	for _, q := range keep {
		if b.Contains(q) && pg.Contains(q) {
			return true
		}
	}
	return false
}

// octiRing simplifies a closed ring and draws each kept piece at
// multiples of 45°, never moving the shore across a keep point.
func octiRing(ring []geom.Point, tol float64, keep []geom.Point) []geom.Point {
	return setRing(ring, tol, keep, Octilinear)
}

// setRing is octiRing in the angle set of step degrees.
func setRing(ring []geom.Point, tol float64, keep []geom.Point, step float64) []geom.Point {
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
		idx := simplify(open[half[0]:half[1]+1], tol, keep)
		for _, i := range idx[:len(idx)-1] {
			kept = append(kept, half[0]+i)
		}
	}
	if len(kept) < 3 {
		return ring
	}
	// orient is the ring's winding: +1 counter-clockwise, -1 clockwise
	// (in the plane's own axes), so "inside" is well defined.
	area := 0.0
	for i := range ring {
		p, q := ring[i], ring[(i+1)%n]
		area += float64(p.X*q.Y) - float64(q.X*p.Y)
	}
	orient := 1.0
	if area < 0 {
		orient = -1
	}
	var out []geom.Point
	for k, i := range kept {
		j := n
		if k+1 < len(kept) {
			j = kept[k+1]
		}
		a, b := open[i], open[j]
		out = append(out, a)
		if inSet(b.Sub(a), step) || a.Dist(b) < 1 {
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
		cs := cornersIn(a, b, step)
		order := [2]int{0, 1}
		// The two corners lie symmetric about a–b, so a choice by
		// distance can tie; ties must not fall to rounding (arm64's fused
		// multiply-add rounds differently), so they go to a fixed rule.
		const eps = 1e-6
		inside := func(k int) bool { // corner k on the ring's inner side
			d := b.Sub(a)
			e := cs[k].Sub(a)
			return (d.X*e.Y-d.Y*e.X)*orient > 0
		}
		if m > 0 {
			c = c.Scale(1 / float64(m))
			d0, d1 := cs[0].Dist(c), cs[1].Dist(c)
			if d1 < d0-eps || (d1 <= d0+eps && inside(1) && !inside(0)) {
				order = [2]int{1, 0}
			}
		} else if inside(1) && !inside(0) {
			// No points between: the corner inside the ring, so the area
			// is cut back rather than bulged out over what's beside it.
			order = [2]int{1, 0}
		}
		// A corner whose triangle holds a keep point would move the shore
		// across it: try the other, else stay straight.
		for _, o := range order {
			if !between([]geom.Point{a, cs[o], b}, keep) {
				out = append(out, cs[o])
				break
			}
		}
	}
	return dedupe(out)
}

// roundRing rounds a closed ring's corners with radius r (less where
// the pieces are short), as the lines' corners are: each corner becomes
// a few points along a quarter-circle-like curve.
func roundRing(ring []geom.Point, r float64) []geom.Point {
	n := len(ring)
	if n < 3 || r <= 0 {
		return ring
	}
	var out []geom.Point
	for i := range ring {
		prev, cur, next := ring[(i+n-1)%n], ring[i], ring[(i+1)%n]
		in, outd := cur.Sub(prev), next.Sub(cur)
		rr := math.Min(r, math.Min(in.Len(), outd.Len())/2)
		if rr < 0.5 || angleBetween(in, outd) < 1e-3 {
			out = append(out, cur)
			continue
		}
		a := cur.Sub(in.Scale(rr / in.Len()))
		b := cur.Add(outd.Scale(rr / outd.Len()))
		// A quadratic Bézier from a to b with control point cur.
		for _, t := range []float64{0, 0.25, 0.5, 0.75, 1} {
			u := 1 - t
			out = append(out, a.Scale(u*u).Add(cur.Scale(2*u*t)).Add(b.Scale(t*t)))
		}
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

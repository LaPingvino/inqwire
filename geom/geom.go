// Package geom holds the plane geometry InqWire works in: points,
// rectangles, polylines, polygons and cubic Bézier routes. Coordinates
// are points (1/72 inch) with y growing downwards, as in SVG.
//
// Every product that feeds a sum is rounded on its own (an explicit float64 conversion), so no platform
// fuses it into a multiply-add and every platform computes the same
// values; lengths use math.Sqrt, which is exact on all of them, not
// math.Hypot, which is not the same code everywhere.
package geom

import "math"

// Point is a position in the plane.
type Point struct{ X, Y float64 }

// Pt is shorthand for Point{x, y}.
func Pt(x, y float64) Point { return Point{x, y} }

// Add returns p+q.
func (p Point) Add(q Point) Point { return Point{p.X + q.X, p.Y + q.Y} }

// Sub returns p-q.
func (p Point) Sub(q Point) Point { return Point{p.X - q.X, p.Y - q.Y} }

// Scale returns p*f.
func (p Point) Scale(f float64) Point { return Point{float64(p.X * f), float64(p.Y * f)} }

// Len is the distance of p from the origin.
func (p Point) Len() float64 { return math.Sqrt(float64(p.X*p.X) + float64(p.Y*p.Y)) }

// Dist is the distance between p and q.
func (p Point) Dist(q Point) float64 { return p.Sub(q).Len() }

// Rect is an axis-aligned rectangle; Min is the top-left corner.
type Rect struct{ Min, Max Point }

// R builds a rectangle from its top-left corner and size.
func R(x, y, w, h float64) Rect { return Rect{Point{x, y}, Point{x + w, y + h}} }

// Centered builds a rectangle of size w×h around c.
func Centered(c Point, w, h float64) Rect {
	return Rect{Point{c.X - w/2, c.Y - h/2}, Point{c.X + w/2, c.Y + h/2}}
}

// W is the width.
func (r Rect) W() float64 { return r.Max.X - r.Min.X }

// H is the height.
func (r Rect) H() float64 { return r.Max.Y - r.Min.Y }

// Center is the middle point.
func (r Rect) Center() Point { return Point{(r.Min.X + r.Max.X) / 2, (r.Min.Y + r.Max.Y) / 2} }

// Empty reports whether r has no area.
func (r Rect) Empty() bool { return r.Max.X <= r.Min.X || r.Max.Y <= r.Min.Y }

// Area is the area, 0 for an empty rectangle.
func (r Rect) Area() float64 {
	if r.Empty() {
		return 0
	}
	return float64(r.W() * r.H())
}

// Inset shrinks r by d on every side (grows it for negative d).
func (r Rect) Inset(d float64) Rect {
	return Rect{Point{r.Min.X + d, r.Min.Y + d}, Point{r.Max.X - d, r.Max.Y - d}}
}

// Translate moves r by d.
func (r Rect) Translate(d Point) Rect { return Rect{r.Min.Add(d), r.Max.Add(d)} }

// Intersect is the common part of r and s (empty if none).
func (r Rect) Intersect(s Rect) Rect {
	out := Rect{
		Point{math.Max(r.Min.X, s.Min.X), math.Max(r.Min.Y, s.Min.Y)},
		Point{math.Min(r.Max.X, s.Max.X), math.Min(r.Max.Y, s.Max.Y)},
	}
	if out.Empty() {
		return Rect{}
	}
	return out
}

// Union is the smallest rectangle holding r and s. The zero Rect counts
// as nothing, so Union can start from it.
func (r Rect) Union(s Rect) Rect {
	if r == (Rect{}) {
		return s
	}
	if s == (Rect{}) {
		return r
	}
	return Rect{
		Point{math.Min(r.Min.X, s.Min.X), math.Min(r.Min.Y, s.Min.Y)},
		Point{math.Max(r.Max.X, s.Max.X), math.Max(r.Max.Y, s.Max.Y)},
	}
}

// Overlap is the area r and s share.
func (r Rect) Overlap(s Rect) float64 { return r.Intersect(s).Area() }

// Contains reports whether p lies in r (edges included).
func (r Rect) Contains(p Point) bool {
	return p.X >= r.Min.X && p.X <= r.Max.X && p.Y >= r.Min.Y && p.Y <= r.Max.Y
}

// ContainsRect reports whether s lies wholly in r.
func (r Rect) ContainsRect(s Rect) bool { return r.Contains(s.Min) && r.Contains(s.Max) }

// OutsideArea is the area of s that lies outside r.
func (r Rect) OutsideArea(s Rect) float64 { return s.Area() - r.Overlap(s) }

// Gap is the distance between the nearest points of r and s, 0 if they
// touch or overlap.
func (r Rect) Gap(s Rect) float64 {
	dx := math.Max(0, math.Max(s.Min.X-r.Max.X, r.Min.X-s.Max.X))
	dy := math.Max(0, math.Max(s.Min.Y-r.Max.Y, r.Min.Y-s.Max.Y))
	return Point{dx, dy}.Len()
}

// DistToPoint is the distance from p to the nearest point of r.
func (r Rect) DistToPoint(p Point) float64 { return r.Gap(Rect{p, p}) }

// Polyline is an open chain of points.
type Polyline []Point

// Length is the total length.
func (pl Polyline) Length() float64 {
	l := 0.0
	for i := 1; i < len(pl); i++ {
		l += pl[i-1].Dist(pl[i])
	}
	return l
}

// Bounds is the bounding box.
func (pl Polyline) Bounds() Rect {
	if len(pl) == 0 {
		return Rect{}
	}
	r := Rect{pl[0], pl[0]}
	for _, p := range pl[1:] {
		r.Min.X, r.Min.Y = math.Min(r.Min.X, p.X), math.Min(r.Min.Y, p.Y)
		r.Max.X, r.Max.Y = math.Max(r.Max.X, p.X), math.Max(r.Max.Y, p.Y)
	}
	return r
}

// At returns the point at fraction t (0..1) of the length, and the unit
// direction of the segment it lies on.
func (pl Polyline) At(t float64) (Point, Point) {
	if len(pl) == 0 {
		return Point{}, Point{1, 0}
	}
	if len(pl) == 1 {
		return pl[0], Point{1, 0}
	}
	total := pl.Length()
	want := math.Max(0, math.Min(1, t)) * total
	for i := 1; i < len(pl); i++ {
		seg := pl[i-1].Dist(pl[i])
		if seg == 0 {
			continue
		}
		if want <= seg || i == len(pl)-1 {
			f := math.Min(1, want/seg)
			d := pl[i].Sub(pl[i-1]).Scale(1 / seg)
			return pl[i-1].Add(pl[i].Sub(pl[i-1]).Scale(f)), d
		}
		want -= seg
	}
	return pl[len(pl)-1], Point{1, 0}
}

// LengthIn is the length of the polyline that runs inside r.
func (pl Polyline) LengthIn(r Rect) float64 {
	l := 0.0
	for i := 1; i < len(pl); i++ {
		l += SegmentLengthIn(pl[i-1], pl[i], r)
	}
	return l
}

// DistToPoint is the distance from p to the nearest point of the chain.
func (pl Polyline) DistToPoint(p Point) float64 {
	if len(pl) == 1 {
		return pl[0].Dist(p)
	}
	best := math.Inf(1)
	for i := 1; i < len(pl); i++ {
		best = math.Min(best, SegmentDist(pl[i-1], pl[i], p))
	}
	return best
}

// SegmentDist is the distance from p to the segment ab.
func SegmentDist(a, b, p Point) float64 {
	d := b.Sub(a)
	l2 := float64(d.X*d.X) + float64(d.Y*d.Y)
	if l2 == 0 {
		return a.Dist(p)
	}
	t := (float64((p.X-a.X)*d.X) + float64((p.Y-a.Y)*d.Y)) / l2
	t = math.Max(0, math.Min(1, t))
	return a.Add(d.Scale(t)).Dist(p)
}

// SegmentLengthIn clips the segment ab to r (Liang–Barsky) and returns
// the length of the part inside.
func SegmentLengthIn(a, b Point, r Rect) float64 {
	t0, t1 := 0.0, 1.0
	d := b.Sub(a)
	clip := func(p, q float64) bool {
		if p == 0 {
			return q >= 0
		}
		t := q / p
		if p < 0 {
			if t > t1 {
				return false
			}
			if t > t0 {
				t0 = t
			}
		} else {
			if t < t0 {
				return false
			}
			if t < t1 {
				t1 = t
			}
		}
		return true
	}
	if clip(-d.X, a.X-r.Min.X) && clip(d.X, r.Max.X-a.X) &&
		clip(-d.Y, a.Y-r.Min.Y) && clip(d.Y, r.Max.Y-a.Y) && t1 > t0 {
		return float64((t1 - t0) * d.Len())
	}
	return 0
}

// Polygon is a closed ring of points.
type Polygon []Point

// Contains reports whether p lies inside the ring (even–odd rule).
func (pg Polygon) Contains(p Point) bool {
	in := false
	for i, j := 0, len(pg)-1; i < len(pg); j, i = i, i+1 {
		a, b := pg[i], pg[j]
		if (a.Y > p.Y) != (b.Y > p.Y) && p.X < float64(float64((b.X-a.X)*(p.Y-a.Y))/(b.Y-a.Y))+a.X {
			in = !in
		}
	}
	return in
}

// Bounds is the bounding box.
func (pg Polygon) Bounds() Rect { return Polyline(pg).Bounds() }

// CoverOf estimates the fraction of r covered by the polygon by sampling
// a grid of n×n points (n ≥ 2).
func (pg Polygon) CoverOf(r Rect, n int) float64 {
	if r.Overlap(pg.Bounds()) == 0 {
		return 0
	}
	in := 0
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			p := Point{r.Min.X + float64(float64(r.W()*(float64(i)+0.5))/float64(n)), r.Min.Y + float64(float64(r.H()*(float64(j)+0.5))/float64(n))}
			if pg.Contains(p) {
				in++
			}
		}
	}
	return float64(in) / float64(n*n)
}

// Bezier is a chain of cubic Bézier segments: a start point followed by
// three points (two controls and an end) per segment, as Graphviz writes
// them.
type Bezier []Point

// Flatten turns the curve into a polyline with steps points per segment.
// A chain whose length is not 3n+1 is treated as a polyline.
func (b Bezier) Flatten(steps int) Polyline {
	if len(b) < 4 || (len(b)-1)%3 != 0 {
		return Polyline(append([]Point(nil), b...))
	}
	out := Polyline{b[0]}
	for i := 0; i+3 < len(b); i += 3 {
		p0, p1, p2, p3 := b[i], b[i+1], b[i+2], b[i+3]
		for s := 1; s <= steps; s++ {
			t := float64(s) / float64(steps)
			u := 1 - t
			// Each term rounded on its own: no fused multiply-add, so
			// every platform computes the same points.
			b0, b1, b2, b3 := float64(u*u*u), float64(3*u*u*t), float64(3*u*t*t), float64(t*t*t)
			out = append(out, Point{
				float64(b0*p0.X) + float64(b1*p1.X) + float64(b2*p2.X) + float64(b3*p3.X),
				float64(b0*p0.Y) + float64(b1*p1.Y) + float64(b2*p2.Y) + float64(b3*p3.Y),
			})
		}
	}
	return out
}

// SegmentsCross reports whether segments ab and cd cross properly: each
// pair of ends strictly on opposite sides of the other segment, so
// segments that only touch, or overlap along one line, do not cross.
// Each product is rounded on its own (no fused multiply-add).
func SegmentsCross(a, b, c, d Point) bool {
	o := func(p, q, r Point) float64 { return float64((q.X-p.X)*(r.Y-p.Y)) - float64((q.Y-p.Y)*(r.X-p.X)) }
	d1, d2, d3, d4 := o(c, d, a), o(c, d, b), o(a, b, c), o(a, b, d)
	return ((d1 > 1e-9 && d2 < -1e-9) || (d1 < -1e-9 && d2 > 1e-9)) && ((d3 > 1e-9 && d4 < -1e-9) || (d3 < -1e-9 && d4 > 1e-9))
}

// Straight is the polyline p as a Bézier chain: each segment a cubic
// with its controls a third and two thirds along it, so a writer or
// Flatten that reads routes as cubics draws straight segments.
func Straight(p Polyline) Bezier {
	if len(p) < 2 {
		return nil
	}
	out := Bezier{p[0]}
	for i := 1; i < len(p); i++ {
		a, b := p[i-1], p[i]
		d := b.Sub(a)
		out = append(out, a.Add(d.Scale(1.0/3)), a.Add(d.Scale(2.0/3)), b)
	}
	return out
}

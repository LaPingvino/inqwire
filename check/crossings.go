package check

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Crossings counts the places where two edges' drawn paths cross: a
// measure of how tangled a drawing is, for judging routing (it is not
// a problem: a dense graph crosses). Two edges that share a node do not
// count where they cross inside that node's box grown by a few points,
// where their ends meet; edges running along each other do not cross.
func Crossings(s *scene.Scene) int {
	type path struct {
		p    geom.Polyline
		box  geom.Rect
		ends [2]string
	}
	paths := make([]path, 0, len(s.Edges))
	for _, e := range s.Edges {
		p := s.EdgePath(e)
		if len(p) < 2 {
			continue
		}
		paths = append(paths, path{p, p.Bounds(), [2]string{e.From, e.To}})
	}
	n := 0
	for i := range paths {
		a := paths[i]
		for j := i + 1; j < len(paths); j++ {
			b := paths[j]
			if a.box.Min.X > b.box.Max.X || b.box.Min.X > a.box.Max.X || a.box.Min.Y > b.box.Max.Y || b.box.Min.Y > a.box.Max.Y {
				continue
			}
			var shared []geom.Rect
			for _, x := range a.ends {
				for _, y := range b.ends {
					if x == y {
						if nd := s.Node(x); nd != nil {
							shared = append(shared, nd.Bounds().Inset(-4))
						}
					}
				}
			}
			for k := 0; k+1 < len(a.p); k++ {
				p, q := a.p[k], a.p[k+1]
				for m := 0; m+1 < len(b.p); m++ {
					r, t := b.p[m], b.p[m+1]
					if math.Max(p.X, q.X) < math.Min(r.X, t.X) || math.Max(r.X, t.X) < math.Min(p.X, q.X) ||
						math.Max(p.Y, q.Y) < math.Min(r.Y, t.Y) || math.Max(r.Y, t.Y) < math.Min(p.Y, q.Y) {
						continue
					}
					if !geom.SegmentsCross(p, q, r, t) {
						continue
					}
					at := crossPoint(p, q, r, t)
					near := false
					for _, sh := range shared {
						near = near || sh.Contains(at)
					}
					if !near {
						n++
					}
				}
			}
		}
	}
	return n
}

// crossPoint is where the lines through pq and rt meet (they cross).
func crossPoint(p, q, r, t geom.Point) geom.Point {
	d1, d2 := q.Sub(p), t.Sub(r)
	den := float64(d1.X*d2.Y) - float64(d1.Y*d2.X)
	if den == 0 {
		return p
	}
	u := (float64((r.X-p.X)*d2.Y) - float64((r.Y-p.Y)*d2.X)) / den
	return p.Add(d1.Scale(u))
}

package label

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// FreeCell is the side of the cells FreeBox looks for room in, in
// canvas points.
const FreeCell = 2.0

// FreeBox finds the largest box of aspect (width over height) inside
// the scene's canvas, pad points in from its edge, that covers nothing
// drawn: no area with a fill but water (a panel may sit on the sea, not
// on the land), no node, no edge, no keep-out box and not the
// attribution, each kept pad points clear. It reads the drawing's
// geometry only, not its names or legend, so it can be asked before
// they are placed. Among the places of the largest size it takes the
// one whose centre is nearest near (nil: the canvas's bottom-right
// corner, where a legend seldom goes first), ties to the first in
// rows from the top. ok is false when there is no room at all.
//
// The search is on a grid of FreeCell: a cell is taken when anything
// drawn reaches into it; the largest free box of the aspect is found
// by halving on its height, each height checked with a summed-area
// table, so the answer is exact on the grid and the same everywhere.
func FreeBox(s *scene.Scene, aspect, pad float64, near *geom.Point) (geom.Rect, bool) {
	c := s.Canvas.Inset(pad)
	if c.Empty() || aspect <= 0 {
		return geom.Rect{}, false
	}
	nx, ny := int(math.Floor(c.W()/FreeCell)), int(math.Floor(c.H()/FreeCell))
	if nx < 1 || ny < 1 {
		return geom.Rect{}, false
	}
	taken := make([]bool, nx*ny)
	cellOf := func(r geom.Rect) (x0, y0, x1, y1 int) {
		x0 = int(math.Floor((r.Min.X - c.Min.X) / FreeCell))
		y0 = int(math.Floor((r.Min.Y - c.Min.Y) / FreeCell))
		x1 = int(math.Ceil((r.Max.X-c.Min.X)/FreeCell)) - 1
		y1 = int(math.Ceil((r.Max.Y-c.Min.Y)/FreeCell)) - 1
		return max(x0, 0), max(y0, 0), min(x1, nx-1), min(y1, ny-1)
	}
	mark := func(r geom.Rect) {
		x0, y0, x1, y1 := cellOf(r.Inset(-pad))
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				taken[y*nx+x] = true
			}
		}
	}
	// Areas, row by row: the spans inside a ring (even-odd, every ring
	// of the area together), widened by pad.
	for _, a := range s.Areas {
		if !fills(a) {
			continue
		}
		for y := 0; y < ny; y++ {
			yc := c.Min.Y + (float64(y)+0.5)*FreeCell
			var xs []float64
			for _, ring := range a.Rings {
				for i := range ring {
					p, q := ring[i], ring[(i+1)%len(ring)]
					if (p.Y > yc) != (q.Y > yc) {
						t := (yc - p.Y) / (q.Y - p.Y)
						xs = append(xs, p.X+float64(t*(q.X-p.X)))
					}
				}
			}
			sort.Float64s(xs)
			for i := 0; i+1 < len(xs); i += 2 {
				mark(geom.Rect{Min: geom.Pt(xs[i], yc), Max: geom.Pt(xs[i+1], yc)})
			}
		}
		for _, ring := range a.Rings { // thin parts the rows miss
			for i := range ring {
				p, q := ring[i], ring[(i+1)%len(ring)]
				markSegment(mark, p, q)
			}
		}
	}
	for _, n := range s.Nodes {
		if n.Positioned && !n.Anchor {
			mark(n.Bounds())
		}
	}
	for _, e := range s.Edges {
		p := s.EdgePath(e)
		for i := 1; i < len(p); i++ {
			markSegment(mark, p[i-1], p[i])
		}
	}
	for _, g := range s.Groups {
		if g.Visible() && !g.Bounds.Empty() {
			mark(g.Bounds)
		}
	}
	for _, k := range s.KeepOut {
		mark(k)
	}
	// summed-area table of taken cells
	sum := make([]int, (nx+1)*(ny+1))
	for y := 0; y < ny; y++ {
		for x := 0; x < nx; x++ {
			v := 0
			if taken[y*nx+x] {
				v = 1
			}
			sum[(y+1)*(nx+1)+x+1] = v + sum[y*(nx+1)+x+1] + sum[(y+1)*(nx+1)+x] - sum[y*(nx+1)+x]
		}
	}
	free := func(x, y, w, h int) bool {
		return sum[(y+h)*(nx+1)+x+w]-sum[y*(nx+1)+x+w]-sum[(y+h)*(nx+1)+x]+sum[y*(nx+1)+x] == 0
	}
	widthOf := func(h int) int { return int(math.Floor(float64(float64(h)*aspect) + 1e-9)) }
	fits := func(h int) bool {
		w := widthOf(h)
		if w < 1 || w > nx || h > ny {
			return false
		}
		for y := 0; y+h <= ny; y++ {
			for x := 0; x+w <= nx; x++ {
				if free(x, y, w, h) {
					return true
				}
			}
		}
		return false
	}
	lo, hi := 0, ny // lo fits (0 trivially), hi+1 does not
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(mid) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo < 1 || widthOf(lo) < 1 {
		return geom.Rect{}, false
	}
	h, w := lo, widthOf(lo)
	target := c.Max
	if near != nil {
		target = *near
	}
	var best geom.Rect
	bestD := math.Inf(1)
	for y := 0; y+h <= ny; y++ {
		for x := 0; x+w <= nx; x++ {
			if !free(x, y, w, h) {
				continue
			}
			r := geom.R(c.Min.X+float64(x)*FreeCell, c.Min.Y+float64(y)*FreeCell, float64(w)*FreeCell, float64(h)*FreeCell)
			if d := r.Center().Dist(target); d < bestD-1e-9 {
				best, bestD = r, d
			}
		}
	}
	return best, true
}

// fills reports whether an area covers the canvas where it lies for
// FreeBox: any area with rings but water (and notes, which are text).
func fills(a *scene.Area) bool {
	return len(a.Rings) > 0 && a.Kind != "water" && a.Kind != "note" && a.In == ""
}

// markSegment marks the cells a segment runs through, a point every
// half cell along it.
func markSegment(mark func(geom.Rect), p, q geom.Point) {
	n := int(math.Ceil(p.Dist(q)/(FreeCell/2))) + 1
	for i := 0; i <= n; i++ {
		t := float64(i) / float64(n)
		pt := geom.Pt(p.X+float64(t*(q.X-p.X)), p.Y+float64(t*(q.Y-p.Y)))
		mark(geom.Rect{Min: pt, Max: pt})
	}
}

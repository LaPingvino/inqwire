package route

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
)

// seg is one straight run of a routed path, for nudging.
type seg struct {
	job, i   int     // the run from pts[i] to pts[i+1] of job
	line     float64 // its y (horizontal) or x (vertical)
	lo, hi   float64 // its extent along the line
	fixed    bool    // it ends at a stub: it cannot move
	key      int     // which way its ends turn, for the order of tracks
	sub      float64 // tie-break within key
	offset   float64
	assigned bool
}

// nudge moves apart the runs of different edges that lie on one grid
// line and overlap: each gets its own track, Sep apart (less where the
// channel is narrow), in an order that keeps them from crossing where
// they turn off. Bundled, related edges share a track: their trunk.
func (r *router) nudge() {
	for _, horiz := range []bool{true, false} {
		var segs []*seg
		for k, j := range r.jobs {
			p := j.pts
			if p == nil {
				continue
			}
			for i := 0; i+1 < len(p); i++ {
				a, b := p[i], p[i+1]
				if horiz && a.Y != b.Y || !horiz && a.X != b.X || a == b {
					continue
				}
				sg := &seg{job: k, i: i}
				if horiz {
					sg.line, sg.lo, sg.hi = a.Y, math.Min(a.X, b.X), math.Max(a.X, b.X)
				} else {
					sg.line, sg.lo, sg.hi = a.X, math.Min(a.Y, b.Y), math.Max(a.Y, b.Y)
				}
				sg.fixed = i <= 1 || i+1 >= len(p)-2
				// the turns at its low and high ends: -1 towards smaller
				// coordinates across the line, +1 larger
				lo, hi := i, i+1
				if horiz && a.X > b.X || !horiz && a.Y > b.Y {
					lo, hi = i+1, i
				}
				turn := func(at, other int) int {
					if other < 0 || other >= len(p) {
						return 0
					}
					q := p[other]
					d := q.Y - p[at].Y
					if !horiz {
						d = q.X - p[at].X
					}
					switch {
					case d < 0:
						return -1
					case d > 0:
						return 1
					}
					return 0
				}
				nb := func(at int) int {
					if at == i {
						return i - 1
					}
					return i + 2
				}
				tl, th := turn(lo, nb(lo)), turn(hi, nb(hi))
				sg.key = tl + th
				switch {
				case tl < 0:
					sg.sub = -sg.lo
				case tl > 0:
					sg.sub = sg.lo
				case th < 0:
					sg.sub = sg.hi
				default:
					sg.sub = -sg.hi
				}
				segs = append(segs, sg)
			}
		}
		sort.SliceStable(segs, func(a, b int) bool {
			if segs[a].line != segs[b].line {
				return segs[a].line < segs[b].line
			}
			return segs[a].lo < segs[b].lo
		})
		// clusters of overlapping runs on one line
		for a := 0; a < len(segs); {
			b, reach := a+1, segs[a].hi
			for b < len(segs) && segs[b].line == segs[a].line && segs[b].lo < reach {
				reach = math.Max(reach, segs[b].hi)
				b++
			}
			if b-a > 1 {
				r.tracks(segs[a:b], horiz)
			}
			a = b
		}
		for _, sg := range segs {
			if sg.offset == 0 {
				continue
			}
			p := r.jobs[sg.job].pts
			for _, i := range []int{sg.i, sg.i + 1} {
				if horiz {
					p[i].Y = snap(p[i].Y + sg.offset)
				} else {
					p[i].X = snap(p[i].X + sg.offset)
				}
			}
		}
	}
}

// tracks orders a cluster of overlapping runs on one line into tracks
// and sets each run's offset.
func (r *router) tracks(c []*seg, horiz bool) {
	order := append([]*seg(nil), c...)
	sort.SliceStable(order, func(a, b int) bool {
		if order[a].key != order[b].key {
			return order[a].key < order[b].key
		}
		if order[a].sub != order[b].sub {
			return order[a].sub < order[b].sub
		}
		return order[a].job < order[b].job
	})
	// tracks: a run joins the track of a related run when bundled
	var tracks [][]*seg
	for _, sg := range order {
		placed := false
		if r.bundle {
			for t, tr := range tracks {
				ok := true
				for _, o := range tr {
					ok = ok && r.related(sg.job, o.job)
				}
				if ok {
					tracks[t] = append(tracks[t], sg)
					placed = true
					break
				}
			}
		}
		if !placed {
			tracks = append(tracks, []*seg{sg})
		}
	}
	if len(tracks) < 2 {
		return
	}
	centre := float64(len(tracks)-1) / 2
	for t, tr := range tracks {
		for _, sg := range tr {
			if sg.fixed {
				centre = float64(t)
			}
		}
	}
	// room: from the line to the nearest node box across it, within
	// the cluster's extent
	lo, hi := c[0].lo, c[0].hi
	for _, sg := range c {
		lo, hi = math.Min(lo, sg.lo), math.Max(hi, sg.hi)
	}
	line := c[0].line
	below, above := math.Inf(1), math.Inf(1) // room towards larger, smaller coordinates
	for _, b := range r.nodes {
		bl, bh, cl, ch := b.Min.X, b.Max.X, b.Min.Y, b.Max.Y
		if !horiz {
			bl, bh, cl, ch = b.Min.Y, b.Max.Y, b.Min.X, b.Max.X
		}
		if bh <= lo || bl >= hi {
			continue
		}
		if cl >= line {
			below = math.Min(below, cl-line)
		}
		if ch <= line {
			above = math.Min(above, line-ch)
		}
	}
	for _, t := range r.titles {
		bl, bh, cl, ch := t.Min.X, t.Max.X, t.Min.Y, t.Max.Y
		if !horiz {
			bl, bh, cl, ch = t.Min.Y, t.Max.Y, t.Min.X, t.Max.X
		}
		if bh <= lo || bl >= hi {
			continue
		}
		if cl >= line {
			below = math.Min(below, cl-line)
		}
		if ch <= line {
			above = math.Min(above, line-ch)
		}
	}
	sep := Sep
	nUp, nDown := centre, float64(len(tracks)-1)-centre
	if nUp > 0 {
		sep = math.Min(sep, (above-1)/nUp)
	}
	if nDown > 0 {
		sep = math.Min(sep, (below-1)/nDown)
	}
	if sep <= 0.05 {
		return
	}
	for t, tr := range tracks {
		off := snap(float64((float64(t) - centre) * sep))
		for _, sg := range tr {
			if !sg.fixed {
				sg.offset = off
			}
		}
	}
}

var _ = geom.Pt

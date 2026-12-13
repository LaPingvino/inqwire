package label

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Legend placement costs: what a legend box may not cover, and what it
// should rather leave free.
const (
	legendNodeCost  = 1000 // a station or hub under it
	legendLineCost  = 20   // per point of line under it
	legendRoomCost  = 4    // per station within two font sizes (its name needs room)
	legendFeatCost  = 60   // a named place of an area (its name goes there)
	legendStepCost  = 0.01 // per step away from the chosen corner along the edge
	legendSteps     = 8    // places along each side of the canvas
	legendClearance = 3    // kept free around the box, in points
)

// PlaceLegend finds where a w×h legend goes on a fixed canvas: along the
// canvas edge, inside the margin of LegendPad, at the place that covers
// the least; the chosen corner first, then places along the edge further
// and further from it. Stations, hubs and lines under the box cost most,
// then named places of areas, then stations close to it (their names
// need the room). Ties go to the place nearer the chosen corner, then
// to the earlier place in a fixed order, so the choice does not depend
// on rounding.
func PlaceLegend(s *scene.Scene, w, h float64, corner scene.Compass) geom.Rect {
	return legendPlaces(s, w, h, corner, 1)[0]
}

// legendTries is how many free places for the legend the solver weighs
// (legendChoice).
const legendTries = 3

// legendPlaces are the n best places for the legend, best first: places
// that cover a station or a hub only when no other place is left.
func legendPlaces(s *scene.Scene, w, h float64, corner scene.Compass, n int) []geom.Rect {
	in := s.Canvas.Inset(LegendPad)
	if in.W() < w || in.H() < h {
		return []geom.Rect{cornerBox(in, w, h, corner)}
	}
	var paths []geom.Polyline
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 {
			paths = append(paths, p)
		}
	}
	fs := FontOf(s.Default).Size
	start := cornerBox(in, w, h, corner).Center()
	type place struct {
		box  geom.Rect
		cost float64
	}
	var ps []place
	for _, b := range edgePlaces(in, w, h, corner) {
		c := legendCost(s, b, paths, fs)
		c += b.Center().Dist(start) / math.Max(fs, 1) * legendStepCost
		ps = append(ps, place{b, Q(c)})
	}
	// Costs in whole units of 1/4096 (Q), compared exactly: a strict
	// order on every platform, equal costs keeping the fixed order (an
	// epsilon in the comparison is no order at all: a < b and b < c
	// need not give a < c, and the sort may then pick by its own path).
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].cost < ps[j].cost })
	var out []geom.Rect
	for i, p := range ps {
		if i > 0 && (len(out) >= n || p.cost >= legendNodeCost) {
			break
		}
		dup := false
		for _, o := range out {
			dup = dup || o.Overlap(p.box) > 0.5*p.box.Area()
		}
		if !dup {
			out = append(out, p.box)
		}
	}
	return out
}

// cornerBox is a w×h box in corner c of r (a side's middle for n, e, s,
// w).
func cornerBox(r geom.Rect, w, h float64, c scene.Compass) geom.Rect {
	dx, dy := c.Vector()
	x := r.Min.X + (r.W()-w)/2
	switch {
	case dx < 0:
		x = r.Min.X
	case dx > 0:
		x = r.Max.X - w
	}
	y := r.Min.Y + (r.H()-h)/2
	switch {
	case dy < 0:
		y = r.Min.Y
	case dy > 0:
		y = r.Max.Y - h
	}
	return geom.R(x, y, w, h)
}

// edgePlaces are the places tried: the chosen corner, the other
// corners, then legendSteps places along each side.
func edgePlaces(r geom.Rect, w, h float64, corner scene.Compass) []geom.Rect {
	out := []geom.Rect{cornerBox(r, w, h, corner)}
	for _, c := range []scene.Compass{scene.SE, scene.SW, scene.NE, scene.NW} {
		if c != corner {
			out = append(out, cornerBox(r, w, h, c))
		}
	}
	for i := 1; i < legendSteps; i++ {
		t := float64(i) / legendSteps
		x := r.Min.X + t*(r.W()-w)
		y := r.Min.Y + t*(r.H()-h)
		out = append(out,
			geom.R(x, r.Max.Y-h, w, h), geom.R(x, r.Min.Y, w, h),
			geom.R(r.Min.X, y, w, h), geom.R(r.Max.X-w, y, w, h))
	}
	return out
}

// legendBand grows a canvas whose height is free (a map fitted to a
// width: its target gives no height) by a band for the legend, when
// every place along the edge covers a station, a hub or a line
// (legendCovers) and style property legend.band is on: below
// the map, or above it for a north corner, at the corner's side, clear
// by legendClearance of everything drawn (a station at the canvas edge
// included: the give step spacing narrows the margin). It returns the
// legend's box in the band; ok false changes nothing.
func legendBand(s *scene.Scene, best geom.Rect, w, h float64, corner scene.Compass) (geom.Rect, bool) {
	if !s.KnobOn(scene.KnobLegendBand) || s.Target.Width <= 0 || s.Target.Height > 0 || !legendCovers(s, best) {
		return geom.Rect{}, false
	}
	if s.Canvas.W()-2*LegendPad < w {
		return geom.Rect{}, false // no wider than the canvas
	}
	if in := s.Canvas.Inset(LegendPad); in.H() >= h {
		for _, b := range edgePlaces(in, w, h, corner) {
			if !legendCovers(s, b) {
				return geom.Rect{}, false // a clear place, if not the cheapest
			}
		}
	}
	_, dy := corner.Vector()
	c := s.Canvas
	top, bottom := drawnRows(s)
	var box geom.Rect
	if dy < 0 {
		// above the map, clear of the highest thing drawn (a station the
		// give step spacing has brought to the canvas edge)
		y := math.Min(c.Min.Y, float64(top-legendClearance))
		box = geom.R(c.Min.X+LegendPad, y-h, c.W()-2*LegendPad, h)
		c.Min.Y = y - h - LegendPad
	} else {
		y := math.Max(c.Max.Y, float64(bottom+legendClearance))
		box = geom.R(c.Min.X+LegendPad, y, c.W()-2*LegendPad, h)
		c.Max.Y = y + h + LegendPad
	}
	s.Canvas = c
	return cornerBox(box, w, h, corner), true
}

// drawnRows are the highest and lowest y a station, hub, box or line
// reaches (the canvas's when nothing is drawn).
func drawnRows(s *scene.Scene) (top, bottom float64) {
	top, bottom = s.Canvas.Max.Y, s.Canvas.Min.Y
	take := func(r geom.Rect) {
		top, bottom = math.Min(top, r.Min.Y), math.Max(bottom, r.Max.Y)
	}
	for _, n := range s.Nodes {
		if n.Positioned {
			take(n.Bounds())
		}
	}
	for _, g := range s.Groups {
		if g.Kind == "hub" || g.Kind == "box" {
			take(g.Bounds)
		}
	}
	for _, e := range s.Edges {
		for _, p := range s.EdgePath(e) {
			take(geom.Rect{Min: p, Max: p})
		}
	}
	if top > bottom {
		return s.Canvas.Min.Y, s.Canvas.Max.Y
	}
	return top, bottom
}

// legendCovers reports whether a legend at b covers a station, a hub or
// a line (within legendClearance).
func legendCovers(s *scene.Scene, b geom.Rect) bool {
	clear := b.Inset(-legendClearance)
	for _, k := range s.KeepOut {
		if k.Overlap(clear) > 0 {
			return true
		}
	}
	for _, n := range s.Nodes {
		if n.Positioned && n.Bounds().Overlap(clear) > 0 {
			return true
		}
	}
	for _, g := range s.Groups {
		if (g.Kind == "hub" || g.Kind == "box") && g.Bounds.Overlap(clear) > 0 {
			return true
		}
	}
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 && p.LengthIn(clear) > 0 {
			return true
		}
	}
	return false
}

// legendCostAt is what the legend at b covers (legendCost).
func legendCostAt(s *scene.Scene, b geom.Rect) float64 {
	var paths []geom.Polyline
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 {
			paths = append(paths, p)
		}
	}
	return legendCost(s, b, paths, FontOf(s.Default).Size)
}

func legendCost(s *scene.Scene, b geom.Rect, paths []geom.Polyline, fs float64) float64 {
	cost := 0.0
	clear := b.Inset(-legendClearance)
	room := b.Inset(-2 * fs)
	for _, k := range s.KeepOut {
		if k.Overlap(clear) > 0 {
			cost += legendNodeCost * 4 // never over a panel where it can help it
		}
	}
	for _, n := range s.Nodes {
		if !n.Positioned {
			continue
		}
		switch {
		case n.Bounds().Overlap(clear) > 0:
			cost += legendNodeCost
		case room.Contains(n.Pos):
			cost += legendRoomCost
		}
	}
	for _, g := range s.Groups {
		if (g.Kind == "hub" || g.Kind == "box") && g.Bounds.Overlap(clear) > 0 {
			cost += legendNodeCost
		}
	}
	for _, p := range paths {
		cost += p.LengthIn(clear) * legendLineCost
	}
	for _, a := range s.Areas {
		if a.Anchor != nil && a.Label != nil && a.Label.Text != "" && clear.Contains(*a.Anchor) {
			cost += legendFeatCost
		}
	}
	return cost
}

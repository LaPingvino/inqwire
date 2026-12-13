package metro

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Regions: areas that tile a figure (municipalities, departments,
// rooms; scene.Area.Region). Their rings form one topology: a border
// two regions share is one arc, projected and moved with the stations
// as a shore is, and simplified once, so both neighbours draw the same
// border (simplified ring by ring, a shared border comes out twice,
// differently, with slivers between). A group of regions is drawn as
// the outline of its members (the arcs only one of them uses), so every
// border it draws is a source border. A sector is its parent's cell of
// the Voronoi diagram of its siblings' seeds, clipped to the parent.
// Regions keep their shape in a schematic layout: setting them at
// multiples of 45° is done ring by ring and would part shared borders.

// RegionTolerance is the simplification tolerance for region borders
// when the map sets none, in points.
const RegionTolerance = 1.0

// geoPt is a geographic position as a point (exact: the topology
// matches vertices by equality).
func geoPt(g scene.GeoPos) geom.Point { return geom.Pt(g.Lon, g.Lat) }

// regions lays out the region areas, their groups and sectors, and
// anchors each one's name at its pole of inaccessibility unless it has
// an anchor of its own.
func (l *layout) regions() {
	var rings []geom.Polygon
	ringsOf := map[*scene.Area][]int{}
	byID := map[string]*scene.Area{}
	for _, a := range l.s.Areas {
		byID[a.ID] = a
		if !a.Region || len(a.Members) > 0 || a.SectorOf != "" {
			continue
		}
		for _, gr := range a.GeoRings {
			ring := make(geom.Polygon, len(gr))
			for i, g := range gr {
				ring[i] = geoPt(g)
			}
			ringsOf[a] = append(ringsOf[a], len(rings))
			rings = append(rings, ring)
		}
	}
	if len(rings) > 0 {
		tol := l.opt.Simplify
		if tol <= 0 {
			tol = RegionTolerance
		}
		top := geom.NewTopology(rings).Map(func(p geom.Point) geom.Point {
			return l.warp(l.toPage(scene.GeoPos{Lon: p.X, Lat: p.Y}))
		}).Simplify(tol)
		for _, a := range l.s.Areas {
			idx, ok := ringsOf[a]
			if !ok {
				continue
			}
			a.Rings, a.Arcs = nil, nil
			seen := map[int]bool{}
			for _, i := range idx {
				a.Rings = append(a.Rings, top.Ring(i))
				for _, r := range top.Rings[i] {
					if !seen[r.Arc] {
						seen[r.Arc] = true
						a.Arcs = append(a.Arcs, geom.Polyline(top.Arcs[r.Arc]))
					}
				}
			}
		}
		for _, a := range l.s.Areas {
			if len(a.Members) == 0 {
				continue
			}
			var idx []int
			for _, m := range a.Members {
				if ma := byID[m]; ma != nil {
					idx = append(idx, ringsOf[ma]...)
				}
			}
			a.Rings = top.Outline(idx)
			a.Arcs = nil
			count := map[int]int{}
			for _, i := range idx {
				for _, r := range top.Rings[i] {
					count[r.Arc]++
				}
			}
			for _, i := range idx {
				for _, r := range top.Rings[i] {
					if count[r.Arc] == 1 {
						a.Arcs = append(a.Arcs, geom.Polyline(top.Arcs[r.Arc]))
						count[r.Arc] = 0 // once
					}
				}
			}
		}
	}
	l.sectors(byID)
	for _, a := range l.s.Areas {
		if !a.Region && len(a.Members) == 0 && a.SectorOf == "" || len(a.Rings) == 0 {
			continue
		}
		if a.GeoAnchor != nil && a.SectorOf == "" {
			continue // its own anchor (areas() set it)
		}
		p, _ := geom.PoleOfInaccessibility(a.Rings, 0.25)
		a.Anchor = &p
	}
}

// sectors gives each sector its cell of its parent: the parent's rings
// cut by the half-planes nearer the sector's seed (its at) than any
// sibling's. The cells tile the parent.
func (l *layout) sectors(byID map[string]*scene.Area) {
	kids := map[string][]*scene.Area{}
	var order []string
	for _, a := range l.s.Areas {
		if a.SectorOf == "" || a.GeoAnchor == nil {
			continue
		}
		if _, ok := kids[a.SectorOf]; !ok {
			order = append(order, a.SectorOf)
		}
		kids[a.SectorOf] = append(kids[a.SectorOf], a)
	}
	for _, pid := range order {
		parent := byID[pid]
		if parent == nil {
			continue
		}
		seeds := make([]geom.Point, len(kids[pid]))
		for i, k := range kids[pid] {
			seeds[i] = l.warp(l.toPage(*k.GeoAnchor))
		}
		for i, k := range kids[pid] {
			k.Rings, k.Arcs = nil, nil
			for _, ring := range parent.Rings {
				cell := ring
				for j, o := range seeds {
					if j == i || len(cell) < 3 {
						continue
					}
					// the perpendicular bisector of seeds i and j
					m := seeds[i].Add(o).Scale(0.5)
					d := o.Sub(seeds[i])
					n := geom.Pt(-d.Y, d.X)
					cell = cell.ClipHalf(m, m.Add(n), seeds[i])
				}
				if len(cell) >= 3 && cell.Area() > 1e-6 {
					k.Rings = append(k.Rings, cell)
				}
			}
		}
	}
}

// regionExtent is the box of the region areas' positions in projected
// kilometres (expanded), for the layout's fit; ok is false without
// any.
func (l *layout) regionExtent() (geom.Rect, bool) {
	var b geom.Rect
	ok := false
	for _, a := range l.s.Areas {
		if !a.Region {
			continue
		}
		for _, gr := range a.GeoRings {
			for _, g := range gr {
				p := l.warpKm(l.toKm(g))
				r := geom.Rect{Min: p, Max: p}
				if !ok {
					b, ok = r, true
					continue
				}
				b = geom.Rect{Min: geom.Pt(math.Min(b.Min.X, p.X), math.Min(b.Min.Y, p.Y)),
					Max: geom.Pt(math.Max(b.Max.X, p.X), math.Max(b.Max.Y, p.Y))}
			}
		}
	}
	return b, ok
}

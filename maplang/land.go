package maplang

import (
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Land. Administrative boundaries often reach into water (a
// municipality's border runs down the middle of an estuary), so a map of
// regions under a [water] area drew them over it. A region's drawn
// shape is now its land part: its rings less the map's water areas
// (geom.Difference), cut once when the map is read, before the
// topology is built, so the cut is part of every border it draws and
// neighbours cut alike. Groups, sectors, the pole a name goes to and
// every assertion read the land part. clip = false, on a source or a
// region, keeps the rings whole.

// clipRegions cuts every region by the map's water (the rings of every
// water area), unless it says clip = false. A region cut is marked so,
// and written with clip = false: what is written is already its land.
func (r *reader) clipRegions() {
	s := r.m.Scene
	var water []geom.Polygon
	for _, a := range s.Areas {
		if a.Kind != "water" {
			continue
		}
		for _, ring := range a.GeoRings {
			water = append(water, geoPolygon(ring))
		}
	}
	if len(water) == 0 {
		return
	}
	for _, a := range s.Areas {
		if !a.Region || len(a.Members) > 0 || a.SectorOf != "" || a.Extra["map:clip"] == "false" || len(a.GeoRings) == 0 {
			continue
		}
		polys := make([]geom.Polygon, len(a.GeoRings))
		for i, ring := range a.GeoRings {
			polys[i] = geoPolygon(ring)
		}
		cut := geom.Difference(polys, water)
		if sameRings(cut, polys) {
			continue
		}
		a.GeoRings = a.GeoRings[:0:0]
		for _, p := range cut {
			ring := make([]scene.GeoPos, len(p))
			for i, q := range p {
				ring[i] = scene.GeoPos{Lon: q.X, Lat: q.Y}
			}
			a.GeoRings = append(a.GeoRings, ring)
		}
		if a.Extra == nil {
			a.Extra = scene.Props{}
		}
		a.Extra["map:clip"] = "false"
	}
}

func geoPolygon(ring []scene.GeoPos) geom.Polygon {
	p := make(geom.Polygon, len(ring))
	for i, g := range ring {
		p[i] = geom.Pt(g.Lon, g.Lat)
	}
	return p
}

// sameRings reports whether a and b are the same rings, point for
// point (the clip did not meet them).
func sameRings(a, b []geom.Polygon) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if len(a[i]) != len(b[i]) {
			return false
		}
		for j := range a[i] {
			if a[i][j] != b[i][j] {
				return false
			}
		}
	}
	return true
}

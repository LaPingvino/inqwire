package maplang

import (
	"fmt"
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Input checks: what the author may have got wrong in the geography,
// found before anything is laid out, each with how to fix it. They are
// about the source, not the drawing, so a map that draws cleanly can
// still have them.

// A station further from the stations' median position than
// check.far-out-factor times their median distance from it, and
// further than check.far-out-km (so a small map's spread does not make
// a station a few streets off "far"), is station_far_out; both are
// style properties (scene.Properties).

// validate checks the map's geographic input.
func validate(m *Map) []check.Problem {
	var out []check.Problem
	add := func(sev, code, subject, format string, a ...any) {
		out = append(out, check.Problem{Severity: sev, Code: code, Subject: subject, Message: fmt.Sprintf(format, a...)})
	}
	s := m.Scene
	// The station that is far from the rest (Read rejects positions off
	// the globe, saying when the numbers are swapped).
	var geo []*scene.Node
	for _, n := range s.Nodes {
		if n.Geo == nil {
			continue
		}
		geo = append(geo, n)
	}
	if len(geo) >= 4 {
		lons, lats := make([]float64, len(geo)), make([]float64, len(geo))
		for i, n := range geo {
			lons[i], lats[i] = n.Geo.Lon, n.Geo.Lat
		}
		c := scene.GeoPos{Lon: median(lons), Lat: median(lats)}
		ds := make([]float64, len(geo))
		for i, n := range geo {
			ds[i] = geoKm(c, *n.Geo)
		}
		md := median(ds)
		limit := math.Max(m.Scene.Knob(scene.KnobFarOutFactor)*md, m.Scene.Knob(scene.KnobFarOutKm))
		for i, n := range geo {
			if ds[i] <= limit+1e-9 {
				continue
			}
			sw := scene.GeoPos{Lon: n.Geo.Lat, Lat: n.Geo.Lon}
			if math.Abs(sw.Lat) <= 90 && geoKm(c, sw) <= limit {
				add(check.Warning, check.CodeGeoSwapped, n.ID, "lies %.0f km from the other stations, but with its numbers swapped it lies among them: positions are [longitude, latitude], so write at = [%s, %s]",
					ds[i], num(sw.Lon), num(sw.Lat))
				continue
			}
			add(check.Warning, check.CodeStationFarOut, n.ID, "lies %.0f km from the middle of the other stations, where half of them lie within %.1f km: check its position (a digit off, or another place of the same name?)",
				ds[i], md)
		}
	}
	// Rings.
	for _, a := range s.Areas {
		for k, ring := range a.GeoRings {
			where := a.ID
			if len(a.GeoRings) > 1 {
				where = fmt.Sprintf("%s ring %d", a.ID, k+1)
			}
			out = append(out, ringProblems(where, ring)...)
		}
		if a.Kind == "water" && len(a.GeoRings) > 0 && len(geo) >= 4 {
			wet := 0
			for _, n := range geo {
				if geoInside(a.GeoRings, *n.Geo) {
					wet++
				}
			}
			if 2*wet > len(geo) {
				add(check.Warning, check.CodeRingCoversStations, a.ID, "holds %d of the %d %s: a water ring that holds most of the land is likely closed along the wrong shore (it must run along the coast and close round the water, not round the town)", wet, len(geo), scene.Plural(len(geo), "station", "stations"))
			}
		}
	}
	return out
}

// ringProblems finds what is wrong with one ring of [lon, lat] points:
// too few distinct points, no area, edges that cross, or a point lying
// on an edge it does not belong to (a ring that comes back along its
// own shore draws a slab).
func ringProblems(where string, ring []scene.GeoPos) []check.Problem {
	var out []check.Problem
	pts := make([]scene.GeoPos, 0, len(ring))
	for _, p := range ring {
		if len(pts) == 0 || !sameGeo(pts[len(pts)-1], p) {
			pts = append(pts, p)
		}
	}
	if len(pts) > 1 && sameGeo(pts[0], pts[len(pts)-1]) {
		pts = pts[:len(pts)-1] // closed by repeating the first point: fine
	}
	if len(pts) < 3 {
		return append(out, check.Problem{Severity: check.Error, Code: check.CodeRingDegenerate, Subject: where,
			Message: fmt.Sprintf("has %d distinct %s; a ring needs three or more, going once round the area", len(pts), scene.Plural(len(pts), "point", "points"))})
	}
	// All on one line: no point off the line through the first two
	// distinct ones (a signed area would also be zero for a bow tie).
	flat := true
	for _, p := range pts[2:] {
		ax, ay := pts[1].Lon-pts[0].Lon, pts[1].Lat-pts[0].Lat
		bx, by := p.Lon-pts[0].Lon, p.Lat-pts[0].Lat
		if math.Abs(ax*by-ay*bx) > 1e-12 {
			flat = false
		}
	}
	if flat {
		return append(out, check.Problem{Severity: check.Error, Code: check.CodeRingDegenerate, Subject: where,
			Message: "encloses no area: its points lie on one line"})
	}
	n := len(pts)
	// A point on an edge that is not its own.
	for i, p := range pts {
		for j := 0; j < n; j++ {
			a, b := pts[j], pts[(j+1)%n]
			if j == i || (j+1)%n == i {
				continue
			}
			if onSegment(a, b, p) {
				out = append(out, check.Problem{Severity: check.Warning, Code: check.CodeRingSelfTouch, Subject: where,
					Message: fmt.Sprintf("point %d [%s, %s] lies on its own edge from point %d to %d: the ring comes back along itself, which fills a slab or leaves a sliver; go round the area once and let the ring close itself", i+1, num(p.Lon), num(p.Lat), j+1, (j+1)%n+1)})
				return out
			}
		}
	}
	// Edges that cross.
	for i := 0; i < n; i++ {
		a, b := pts[i], pts[(i+1)%n]
		for j := i + 2; j < n; j++ {
			if i == 0 && j == n-1 {
				continue // neighbours through the closing edge
			}
			c, d := pts[j], pts[(j+1)%n]
			if geoCross(a, b, c, d) {
				out = append(out, check.Problem{Severity: check.Warning, Code: check.CodeRingSelfCross, Subject: where,
					Message: fmt.Sprintf("crosses itself: its edge from point %d to %d crosses the one from %d to %d, so part of it is filled inside out (a figure eight); reorder the points to go round the area once", i+1, (i+1)%n+1, j+1, (j+1)%n+1)})
				return out
			}
		}
	}
	return out
}

// geoEps is the tolerance, in degrees (about a metre), within which two
// positions are the same and a point lies on an edge.
const geoEps = 1e-5

func sameGeo(a, b scene.GeoPos) bool {
	return math.Abs(a.Lon-b.Lon) <= geoEps && math.Abs(a.Lat-b.Lat) <= geoEps
}

// onSegment reports whether p lies on segment ab, away from its ends.
func onSegment(a, b, p scene.GeoPos) bool {
	if sameGeo(a, p) || sameGeo(b, p) {
		return false
	}
	dx, dy := b.Lon-a.Lon, b.Lat-a.Lat
	l2 := dx*dx + dy*dy
	if l2 < geoEps*geoEps {
		return false
	}
	t := ((p.Lon-a.Lon)*dx + (p.Lat-a.Lat)*dy) / l2
	if t <= 0 || t >= 1 {
		return false
	}
	qx, qy := a.Lon+t*dx, a.Lat+t*dy
	return geom.Pt(p.Lon-qx, p.Lat-qy).Len() <= geoEps
}

// geoCross reports whether segments ab and cd cross properly.
func geoCross(a, b, c, d scene.GeoPos) bool {
	o := func(p, q, r scene.GeoPos) float64 {
		return (q.Lon-p.Lon)*(r.Lat-p.Lat) - (q.Lat-p.Lat)*(r.Lon-p.Lon)
	}
	const e = 1e-12
	d1, d2, d3, d4 := o(c, d, a), o(c, d, b), o(a, b, c), o(a, b, d)
	return ((d1 > e && d2 < -e) || (d1 < -e && d2 > e)) && ((d3 > e && d4 < -e) || (d3 < -e && d4 > e))
}

// geoInside reports whether g is inside the rings (even–odd).
func geoInside(rings [][]scene.GeoPos, g scene.GeoPos) bool {
	in := false
	for _, ring := range rings {
		n := len(ring)
		for i, j := 0, n-1; i < n; j, i = i, i+1 {
			a, b := ring[i], ring[j]
			if (a.Lat > g.Lat) != (b.Lat > g.Lat) && g.Lon < (b.Lon-a.Lon)*(g.Lat-a.Lat)/(b.Lat-a.Lat)+a.Lon {
				in = !in
			}
		}
	}
	return in
}

// geoKm is the distance between two positions in kilometres
// (equirectangular, plenty for "far from the others").
func geoKm(a, b scene.GeoPos) float64 {
	x := (b.Lon - a.Lon) * math.Cos((a.Lat+b.Lat)/2*math.Pi/180)
	y := b.Lat - a.Lat
	return geom.Pt(x, y).Len() * math.Pi / 180 * 6371
}

func median(xs []float64) float64 {
	ys := append([]float64(nil), xs...)
	sort.Float64s(ys)
	n := len(ys)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return ys[n/2]
	}
	return (ys[n/2-1] + ys[n/2]) / 2
}

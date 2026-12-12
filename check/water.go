package check

import (
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Water over the map: a station drawn in the water although it stands
// on land (the shore was simplified or moved across it), and a station's
// name set mostly on the water (fine with a halo, but worth a look when
// the shore is the reason).

// geoWet reports whether a geographic position lies in an area's
// geographic rings (even–odd); ok is false when the area has none.
func geoWet(a *scene.Area, g scene.GeoPos) (wet, ok bool) {
	if len(a.GeoRings) == 0 {
		return false, false
	}
	p := geom.Pt(g.Lon, g.Lat)
	for _, gr := range a.GeoRings {
		ring := make(geom.Polygon, len(gr))
		for i, q := range gr {
			ring[i] = geom.Pt(q.Lon, q.Lat)
		}
		if ring.Contains(p) {
			wet = !wet
		}
	}
	return wet, true
}

func (c *checker) water() {
	for _, a := range c.s.Areas {
		if a.Kind != "water" || len(a.Rings) == 0 {
			continue
		}
		for _, n := range c.s.Nodes {
			if !n.Positioned || n.Geo == nil {
				continue
			}
			wetGeo, ok := geoWet(a, *n.Geo)
			if !ok || wetGeo {
				continue // a pier or a station in the water by its position
			}
			if a.Contains(n.Pos) {
				c.add(Warning, CodeWaterOverStation, c.nodeName(n.ID), "is drawn in %s but stands on land", areaName(a))
			}
			if l := n.XLabel; l != nil && l.Placed && label.Cover(a, l.Box) > 0.5 {
				c.add(Info, CodeWaterOverLabel, c.nodeName(n.ID), "its name lies mostly on %s (%d%%)%s", areaName(a), int(label.Cover(a, l.Box)*100+0.5),
					c.why(scene.LabelRef{Label: l, Kind: scene.NodeOutside, Node: n}))
			}
		}
	}
}

func areaName(a *scene.Area) string {
	if a.Name != "" {
		return a.Name
	}
	return "area " + a.ID
}

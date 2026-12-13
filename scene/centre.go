package scene

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
)

// CentreNodes are the IDs of the nodes in the drawing's crowded centre
// and how it was found: "expand", the nodes within centre.reach times
// Core's radius of its middle; "densest", without a Core, the node
// with the most others within that share of the nodes' extent which the
// automatic enlargement looks within (expand.auto-radius, times
// centre.reach), by geographic position when the nodes have one, else
// on the page, and those others; "" for too few nodes (nil).
func (s *Scene) CentreNodes() (map[string]bool, string) {
	reach := s.Knob(KnobCentreReach)
	var geo, drawn []*Node
	for _, n := range s.Nodes {
		if !n.Positioned {
			continue
		}
		drawn = append(drawn, n)
		if n.Geo != nil {
			geo = append(geo, n)
		}
	}
	if s.Core != nil && s.Core.Radius > 0 && len(geo) > 0 {
		cos := math.Cos(s.Core.At.Lat * math.Pi / 180)
		at := kmOf(s.Core.At, cos)
		r := float64(s.Core.Radius * reach)
		in := map[string]bool{}
		for _, n := range geo {
			if kmOf(*n.Geo, cos).Dist(at) <= r {
				in[n.ID] = true
			}
		}
		return in, "expand"
	}
	// The densest core, in kilometres when the nodes have geographic
	// positions (so every sheet measures the same stations), else on
	// the page.
	var pts []geom.Point
	var ids []string
	if len(geo) >= 3 && len(geo)*2 >= len(drawn) {
		lat := 0.0
		for _, n := range geo {
			lat += n.Geo.Lat
		}
		cos := math.Cos(lat / float64(len(geo)) * math.Pi / 180)
		for _, n := range geo {
			pts, ids = append(pts, kmOf(*n.Geo, cos)), append(ids, n.ID)
		}
	} else {
		for _, n := range drawn {
			pts, ids = append(pts, n.Pos), append(ids, n.ID)
		}
	}
	if len(pts) < 3 {
		return nil, ""
	}
	box := geom.Rect{Min: pts[0], Max: pts[0]}
	for _, p := range pts {
		box.Min = geom.Pt(math.Min(box.Min.X, p.X), math.Min(box.Min.Y, p.Y))
		box.Max = geom.Pt(math.Max(box.Max.X, p.X), math.Max(box.Max.Y, p.Y))
	}
	r := float64(math.Max(box.W(), box.H())*s.Knob(KnobExpandAutoRadius)) * reach
	if r <= 0 {
		return nil, ""
	}
	best, bestN := 0, -1
	for i, p := range pts {
		k := 0
		for _, q := range pts {
			if p.Dist(q) <= r {
				k++
			}
		}
		if k > bestN {
			best, bestN = i, k
		}
	}
	in := map[string]bool{}
	for i, q := range pts {
		if pts[best].Dist(q) <= r {
			in[ids[i]] = true
		}
	}
	return in, "densest"
}

// kmOf is a position in kilometres east and south (equirectangular,
// cos the cosine of the latitude it is true at).
func kmOf(g GeoPos, cos float64) geom.Point {
	return geom.Pt(float64(g.Lon*cos)*math.Pi/180*6371, -g.Lat*math.Pi/180*6371)
}

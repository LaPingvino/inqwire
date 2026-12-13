package maplang

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Connections and shaping points. A [connection.ID] is an edge between
// two areas, groups or stations that the map lists on purpose (a
// connection is not a shared border): a line of mode connection between
// their anchors, so the router draws it, and its label an edge label
// the solver places, on a pill. A line's stop list may hold [lon, lat]
// pairs: shaping points it is drawn through that are not stations.

// ModeConnection is the mode of a connection's line.
const ModeConnection = "connection"

// stopList reads a line's stops: station IDs or names, with [lon, lat]
// shaping points between them; vias[i] are the points before stop i.
func stopList(t *table, keys ...string) ([]string, map[int][]scene.GeoPos, error) {
	v, k, ok := t.get(keys...)
	if !ok {
		return nil, nil, nil
	}
	if s, ok := v.(string); ok {
		return []string{s}, nil, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, nil, &Error{Where: t.at(k), Msg: "wants a list of stations (with [longitude, latitude] shaping points between them)"}
	}
	var stops []string
	vias := map[int][]scene.GeoPos{}
	for i, x := range arr {
		w := fmt.Sprintf("%s[%d]", t.at(k), i)
		switch y := x.(type) {
		case string:
			stops = append(stops, y)
		case []any:
			g, err := geoOf(w, y)
			if err != nil {
				return nil, nil, err
			}
			if len(stops) == 0 {
				return nil, nil, &Error{Where: w, Msg: "a shaping point goes between two stations, not before the first"}
			}
			vias[len(stops)] = append(vias[len(stops)], *g)
		default:
			return nil, nil, &Error{Where: w, Msg: "wants a station, or a [longitude, latitude] shaping point"}
		}
	}
	if _, ok := vias[len(stops)]; ok {
		return nil, nil, &Error{Where: t.at(k), Msg: "a shaping point goes between two stations, not after the last"}
	}
	return stops, vias, nil
}

// readConnection reads [connection.ID].
func (r *reader) readConnection(id string, v any) error {
	where := "connection." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	s := r.m.Scene
	if s.Line(id) != nil {
		return &Error{Where: where, Msg: "a line, ferry or connection with this ID exists already"}
	}
	from, err := t.str("from")
	if err != nil {
		return err
	}
	to, err := t.str("to")
	if err != nil {
		return err
	}
	if from == "" || to == "" {
		return &Error{Where: where, Msg: "a connection wants from and to (an area, a group or a station)"}
	}
	text, err := t.str("label")
	if err != nil {
		return err
	}
	l := &scene.Line{ID: id, Mode: ModeConnection, Unlisted: true, Extra: scene.Props{"map:from": from, "map:to": to}}
	if l.Label, err = t.str("name"); err != nil {
		return err
	}
	if b, ok, err := t.boolean("legend"); err != nil {
		return err
	} else if ok && b {
		l.Unlisted = false
		if l.Label == "" {
			l.Label = id
		}
	}
	if l.Class, err = t.str("class"); err != nil {
		return err
	}
	if l.Style, err = styleOf(t); err != nil {
		return err
	}
	var via []scene.GeoPos
	if v, k, ok := t.get("via"); ok {
		arr, ok := v.([]any)
		if !ok {
			return &Error{Where: t.at(k), Msg: "wants a list of [longitude, latitude]"}
		}
		for i, x := range arr {
			g, err := geoOf(fmt.Sprintf("%s[%d]", t.at(k), i), x)
			if err != nil {
				return err
			}
			via = append(via, *g)
		}
	}
	if err := t.done(); err != nil {
		return err
	}
	a, err := r.anchor(where+".from", from)
	if err != nil {
		return err
	}
	b, err := r.anchor(where+".to", to)
	if err != nil {
		return err
	}
	if a == b {
		return &Error{Where: where, Msg: "from and to are the same place"}
	}
	l.Stops = []string{a, b}
	e := &scene.Edge{ID: id + ".1", From: a, To: b, Line: id, GeoVia: via}
	if text != "" {
		e.Label = &scene.Label{Text: text, Importance: scene.Key, Pill: true}
	}
	s.Edges = append(s.Edges, e)
	s.Lines = append(s.Lines, l)
	return nil
}

// anchor is the node a connection starts or ends at: a station (by ID
// or name) as it is, an area or group its anchor node, made once, at its
// at or its pole of inaccessibility.
func (r *reader) anchor(where, ref string) (string, error) {
	s := r.m.Scene
	if n := s.Node(ref); n != nil && !n.Anchor {
		return n.ID, nil
	}
	for _, n := range s.Nodes {
		if !n.Anchor && n.XLabel != nil && n.XLabel.Lines()[0] == ref {
			return n.ID, nil
		}
	}
	a := s.Area(ref)
	if a == nil {
		return "", &Error{Where: where, Msg: "no station, area or group " + ref}
	}
	id := "@" + a.ID
	if s.Node(id) != nil {
		return id, nil
	}
	g, ok := r.areaAnchor(a)
	if !ok {
		return "", &Error{Where: where, Msg: a.ID + " has no rings and no at to start a connection from"}
	}
	s.Nodes = append(s.Nodes, &scene.Node{ID: id, Shape: scene.Circle, Class: "anchor", Anchor: true, Geo: &g, Extra: scene.Props{"map:anchor": a.ID}})
	return id, nil
}

// areaAnchor is where an area's connections start: its at, else the
// pole of inaccessibility of its rings (a group's: of its members'
// outline), found in a plane where a degree of longitude is as long as
// on the ground.
func (r *reader) areaAnchor(a *scene.Area) (scene.GeoPos, bool) {
	if a.GeoAnchor != nil {
		return *a.GeoAnchor, true
	}
	s := r.m.Scene
	var rings [][]scene.GeoPos
	if len(a.Members) > 0 {
		for _, m := range a.Members {
			if ma := s.Area(m); ma != nil {
				rings = append(rings, ma.GeoRings...)
			}
		}
	} else {
		rings = a.GeoRings
	}
	if len(rings) == 0 {
		return scene.GeoPos{}, false
	}
	lat := 0.0
	n := 0
	for _, ring := range rings {
		for _, g := range ring {
			lat += g.Lat
			n++
		}
	}
	k := math.Cos(lat / float64(n) * math.Pi / 180)
	if r.m.Layout.Plane {
		k = 1
	}
	polys := make([]geom.Polygon, len(rings))
	for i, ring := range rings {
		polys[i] = make(geom.Polygon, len(ring))
		for j, g := range ring {
			polys[i][j] = geom.Pt(float64(g.Lon*k), g.Lat)
		}
	}
	if len(a.Members) > 0 {
		all := make([]int, len(polys))
		for i := range all {
			all[i] = i
		}
		polys = geom.NewTopology(polys).Outline(all)
	}
	p, _ := geom.PoleOfInaccessibility(polys, 1e-5)
	return scene.GeoPos{Lon: p.X / k, Lat: p.Y}, true
}

// connections writes the connections back as [connection] tables.
func (w *writer) connections() {
	for _, l := range w.s.Lines {
		if l.Mode != ModeConnection {
			continue
		}
		w.p("\n[connection.%s]\n", key(l.ID))
		w.p("from = %s\nto = %s\n", quote(l.Extra["map:from"]), quote(l.Extra["map:to"]))
		for _, e := range w.s.Edges {
			if e.Line != l.ID {
				continue
			}
			if e.Label != nil && e.Label.Text != "" {
				w.p("label = %s\n", quote(e.Label.Text))
			}
			if len(e.GeoVia) > 0 {
				pts := make([]string, len(e.GeoVia))
				for i, g := range e.GeoVia {
					pts[i] = geoPair(g)
				}
				w.p("via = [%s]\n", strings.Join(pts, ", "))
			}
		}
		if !l.Unlisted {
			w.p("legend = true\n")
			if l.Label != "" && l.Label != l.ID {
				w.p("name = %s\n", quote(l.Label))
			}
		}
		if l.Class != "" {
			w.p("class = %s\n", quote(l.Class))
		}
		w.style(l.Style)
	}
}

// stopsWithVias is a line's stop list as written: its stations, with
// each edge's shaping points before the stop they lead to.
func (w *writer) stopsWithVias(l *scene.Line, q []string) []string {
	via := map[string][]scene.GeoPos{}
	for _, e := range w.s.Edges {
		if e.Line == l.ID && len(e.GeoVia) > 0 {
			via[e.ID] = e.GeoVia
		}
	}
	if len(via) == 0 {
		return q
	}
	var out []string
	for i, x := range q {
		if i > 0 {
			for _, g := range via[fmt.Sprintf("%s.%d", l.ID, i)] {
				out = append(out, geoPair(g))
			}
		}
		out = append(out, x)
	}
	return out
}

var _ = sort.Strings

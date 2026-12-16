package maplang

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// Regions: [areas.ID] reads areas from a GeoJSON file next to the map,
// [group.ID] draws several areas as one, [scale] says how values are
// painted, [sector.ID] splits an area into parts. See docs/MAPS.md
// ("Regions, groups and values") and docs/DESIGN.md ("The areas
// round").

// Area kinds a map gives its regions.
const (
	KindRegion = "region" // an area that tiles the figure (scene.Area.Region)
	KindGroup  = "group"  // a group of regions drawn as one
	KindSector = "sector" // a part of a region or group
)

// Lookup finds a file a map names (a GeoJSON source, a sheet file):
// style.FSLookup(os.DirFS(dir)) for the map's folder.
type Lookup = style.Lookup

// ReadWith parses a map file whose [areas] tables name files, found
// with lookup. Read is ReadWith without a lookup: a map that names a
// file is then an error that says so.
func ReadWith(src []byte, lookup Lookup) (*Map, error) {
	return read(src, lookup)
}

// geoJSON is what a FeatureCollection holds that InqWire reads.
type geoJSON struct {
	Type     string `json:"type"`
	Features []struct {
		ID         any            `json:"id"`
		Properties map[string]any `json:"properties"`
		Geometry   struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

// readSource reads [areas.ID]: one region area per polygon feature of
// a GeoJSON file.
func (r *reader) readSource(id string, v any) error {
	where := "areas." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	file, err := t.str("geojson")
	if err != nil {
		return err
	}
	if file == "" {
		return &Error{Where: where, Msg: `wants geojson = "FILE.geojson" (a file next to the map)`}
	}
	idKey, err := t.str("id")
	if err != nil {
		return err
	}
	nameKey, err := t.str("name")
	if err != nil {
		return err
	}
	if nameKey == "" {
		nameKey = "name"
	}
	kind, err := t.str("kind")
	if err != nil {
		return err
	}
	if kind == "" {
		kind = KindRegion
	}
	groupBy, err := t.str("group-by")
	if err != nil {
		return err
	}
	attr, err := t.str("attribution")
	if err != nil {
		return err
	}
	class, err := t.str("class")
	if err != nil {
		return err
	}
	clip, clipSet, err := t.boolean("clip")
	if err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	if r.lookup == nil {
		return &Error{Where: where + ".geojson", Msg: "the map names a file, but was read without a way to find it (maplang.ReadWith, inqwire.Options.Lookup)"}
	}
	b, err := r.lookup(file)
	if err != nil {
		return &Error{Where: where + ".geojson", Msg: err.Error()}
	}
	var g geoJSON
	if err := json.Unmarshal(b, &g); err != nil {
		return &Error{Where: where + ".geojson", Msg: file + ": " + err.Error()}
	}
	if g.Type != "FeatureCollection" {
		return &Error{Where: where + ".geojson", Msg: file + ": wants a GeoJSON FeatureCollection"}
	}
	s := r.m.Scene
	groups := map[string]*scene.Area{}
	for i, f := range g.Features {
		fw := fmt.Sprintf("%s.geojson: %s, feature %d", where, file, i)
		name := propStr(f.Properties[nameKey])
		aid := ""
		switch {
		case idKey != "":
			aid = propStr(f.Properties[idKey])
		case f.ID != nil:
			aid = propStr(f.ID)
		}
		if aid == "" {
			aid = slug(name)
		}
		if aid == "" {
			return &Error{Where: fw, Msg: "no ID: give the feature an id, or a name, or say which property holds it (id = \"…\")"}
		}
		if s.Area(aid) != nil && s.Area(aid).ID == aid {
			return &Error{Where: fw, Msg: "a second area " + aid}
		}
		var rings [][]scene.GeoPos
		var polys [][][][2]float64
		switch f.Geometry.Type {
		case "Polygon":
			var p [][][2]float64
			if err := json.Unmarshal(f.Geometry.Coordinates, &p); err != nil {
				return &Error{Where: fw, Msg: err.Error()}
			}
			polys = [][][][2]float64{p}
		case "MultiPolygon":
			if err := json.Unmarshal(f.Geometry.Coordinates, &polys); err != nil {
				return &Error{Where: fw, Msg: err.Error()}
			}
		default:
			continue // points and lines are not areas
		}
		for _, p := range polys {
			for _, ring := range p {
				gr := make([]scene.GeoPos, 0, len(ring))
				for _, c := range ring {
					if c[0] < -180 || c[0] > 180 || c[1] < -90 || c[1] > 90 {
						return &Error{Where: fw, Msg: "a position off the globe: GeoJSON positions are [longitude, latitude]"}
					}
					gr = append(gr, scene.GeoPos{Lon: c[0], Lat: c[1]})
				}
				if len(gr) >= 4 && gr[0] == gr[len(gr)-1] {
					gr = gr[:len(gr)-1] // GeoJSON closes its rings; the map language does not
				}
				if len(gr) >= 3 {
					rings = append(rings, gr)
				}
			}
		}
		a := &scene.Area{ID: aid, Name: name, Kind: kind, Region: kind == KindRegion, GeoRings: rings, Class: class, Extra: scene.Props{}}
		if clipSet && !clip {
			a.Extra["map:clip"] = "false"
		}
		if name != "" {
			a.Label = &scene.Label{Text: name}
		}
		s.Areas = append(s.Areas, a)
		if groupBy != "" {
			key := propStr(f.Properties[groupBy])
			if key == "" {
				continue
			}
			gid := slug(key)
			grp := groups[gid]
			if grp == nil {
				grp = s.Area(gid)
				if grp == nil || grp.Kind != KindGroup {
					grp = &scene.Area{ID: gid, Name: key, Kind: KindGroup, Label: &scene.Label{Text: key}, Extra: scene.Props{}}
					r.byGroup = append(r.byGroup, grp)
				}
				groups[gid] = grp
			}
			grp.Members = append(grp.Members, aid)
		}
	}
	r.addAttribution(attr)
	return nil
}

// propStr is a GeoJSON property or id as text.
func propStr(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// addAttribution adds a source's credit line once.
func (r *reader) addAttribution(a string) {
	a = strings.TrimSpace(a)
	if a == "" {
		return
	}
	s := r.m.Scene
	for _, x := range strings.Split(s.Attribution, " · ") {
		if x == a {
			return
		}
	}
	if s.Attribution != "" {
		s.Attribution += " · "
	}
	s.Attribution += a
}

// valueOf reads value = 3 or value = [3, 4].
func valueOf(where string, v any) (float64, float64, error) {
	if f, ok := toFloat(v); ok {
		return f, f, nil
	}
	if arr, ok := v.([]any); ok && len(arr) == 2 {
		lo, ok1 := toFloat(arr[0])
		hi, ok2 := toFloat(arr[1])
		if ok1 && ok2 && lo <= hi {
			return lo, hi, nil
		}
	}
	return 0, 0, &Error{Where: where, Msg: "wants a number, or a range [low, high]"}
}

// regionKeys reads what areas, groups and sectors share: value and in.
func (r *reader) regionKeys(where string, a *scene.Area, t *table) error {
	if v, k, ok := t.get("value"); ok {
		lo, hi, err := valueOf(where+"."+k, v)
		if err != nil {
			return err
		}
		a.Value, a.ValueMax, a.HasValue = lo, hi, true
	}
	if a.Region {
		if clip, ok, err := t.boolean("clip"); err != nil {
			return err
		} else if ok && !clip {
			if a.Extra == nil {
				a.Extra = scene.Props{}
			}
			a.Extra["map:clip"] = "false"
		}
	}
	in, err := t.str("in")
	if err != nil {
		return err
	}
	if in != "" {
		if a.Kind == KindSector {
			a.SectorOf = in
		} else {
			r.inGroup = append(r.inGroup, [2]string{a.ID, in})
		}
	}
	return nil
}

// readGroup reads [group.ID]: areas drawn and named as one.
func (r *reader) readGroup(id string, v any) error {
	where := "group." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	a, err := r.areaBody(where, id, KindGroup, t)
	if err != nil {
		return err
	}
	if len(a.GeoRings) > 0 {
		return &Error{Where: where, Msg: "a group's outline is its members': it takes no ring"}
	}
	members, err := t.strs("areas")
	if err != nil {
		return err
	}
	prefix, err := t.str("prefix")
	if err != nil {
		return err
	}
	if err := r.regionKeys(where, a, t); err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	a.Members = members
	if prefix != "" {
		a.Extra["maplang:prefix"] = prefix
	}
	// a group the source's group-by made already: this table names it
	for i, g := range r.byGroup {
		if g.ID == id {
			a.Members = append(g.Members, a.Members...)
			r.byGroup = append(r.byGroup[:i], r.byGroup[i+1:]...)
			break
		}
	}
	r.m.Scene.Areas = append(r.m.Scene.Areas, a)
	return nil
}

// readSector reads [sector.ID]: a part of an area or group, the cell of
// its at among its siblings'.
func (r *reader) readSector(id string, v any) error {
	where := "sector." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	a, err := r.areaBody(where, id, KindSector, t)
	if err != nil {
		return err
	}
	if err := r.regionKeys(where, a, t); err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	if a.SectorOf == "" || a.GeoAnchor == nil || len(a.GeoRings) > 0 {
		return &Error{Where: where, Msg: "a sector wants in (the area it is a part of) and at (its seed), and no ring"}
	}
	r.m.Scene.Areas = append(r.m.Scene.Areas, a)
	return nil
}

// readScale reads [scale].
func (r *reader) readScale(v any) error {
	t, err := newTable("scale", v)
	if err != nil {
		return err
	}
	sc := &scene.Scale{}
	if sc.Title, err = t.str("title"); err != nil {
		return err
	}
	if v, k, ok := t.get("steps"); ok {
		arr, ok := v.([]any)
		if !ok {
			return &Error{Where: t.at(k), Msg: "wants a list of numbers"}
		}
		for i, x := range arr {
			f, ok := toFloat(x)
			if !ok {
				return &Error{Where: fmt.Sprintf("%s[%d]", t.at(k), i), Msg: "wants a number"}
			}
			sc.Steps = append(sc.Steps, f)
		}
	}
	if sc.Labels, err = t.strs("labels"); err != nil {
		return err
	}
	if sc.Colours, err = t.strs("colours", "colors"); err != nil {
		return err
	}
	if sc.None, err = t.str("none"); err != nil {
		return err
	}
	if sc.NoneColour, err = t.str("none-colour", "none-color"); err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	if len(sc.Labels) > 0 && len(sc.Steps) > 0 && len(sc.Labels) != len(sc.Steps) {
		return &Error{Where: "scale.labels", Msg: fmt.Sprintf("%d labels for %d steps", len(sc.Labels), len(sc.Steps))}
	}
	r.m.Scene.ValueScale = sc
	return nil
}

// resolveRegions joins groups and their members once every table is
// read: an area's in, a group's areas and prefix; then the scale's
// steps default to the values used.
func (r *reader) resolveRegions() error {
	s := r.m.Scene
	r.clipRegions()
	s.Areas = append(s.Areas, r.byGroup...)
	r.byGroup = nil
	for _, p := range r.inGroup {
		g := s.Area(p[1])
		if g == nil || g.Kind != KindGroup {
			return &Error{Where: "area." + p[0] + ".in", Msg: "no group " + p[1]}
		}
		g.Members = append(g.Members, p[0])
	}
	r.inGroup = nil
	for _, g := range s.Areas {
		if g.Kind != KindGroup {
			continue
		}
		if prefix := g.Extra["maplang:prefix"]; prefix != "" {
			delete(g.Extra, "maplang:prefix")
			for _, a := range s.Areas {
				if a.Region && strings.HasPrefix(a.ID, prefix) {
					g.Members = append(g.Members, a.ID)
				}
			}
		}
		seen := map[string]bool{}
		for _, m := range g.Members {
			a := s.Area(m)
			if a == nil || !a.Region {
				return &Error{Where: "group." + g.ID + ".areas", Msg: "no region " + m + " (an area of kind \"region\", or one from [areas])"}
			}
			if seen[a.ID] {
				continue
			}
			seen[a.ID] = true
			if a.In != "" && a.In != g.ID {
				return &Error{Where: "group." + g.ID + ".areas", Msg: a.ID + " is in group " + a.In + " already"}
			}
			a.In = g.ID
		}
		// in drawing order, however they were listed: the same group
		// read from any spelling of it is the same scene
		g.Members = g.Members[:0]
		for _, a := range s.Areas {
			if seen[a.ID] {
				g.Members = append(g.Members, a.ID)
			}
		}
	}
	for _, a := range s.Areas {
		if a.SectorOf != "" {
			if p := s.Area(a.SectorOf); p == nil || p.Kind == KindSector || p.ID == a.ID {
				return &Error{Where: "sector." + a.ID + ".in", Msg: "no area or group " + a.SectorOf}
			} else {
				a.SectorOf = p.ID
			}
		}
	}
	if s.ValueScale == nil {
		for _, a := range s.Areas {
			if a.HasValue {
				s.ValueScale = &scene.Scale{}
				break
			}
		}
	}
	if sc := s.ValueScale; sc != nil && len(sc.Steps) == 0 {
		seen := map[float64]bool{}
		for _, a := range s.Areas {
			if a.HasValue {
				for _, v := range []float64{a.Value, a.ValueMax} {
					if !seen[v] {
						seen[v] = true
						sc.Steps = append(sc.Steps, v)
					}
				}
			}
		}
		sort.Float64s(sc.Steps)
	}
	return nil
}

// writeRegions writes groups, sectors and the scale (regions are areas,
// written as [area] tables).
func (w *writer) regionKeys(a *scene.Area) {
	if a.HasValue {
		if a.ValueMax > a.Value {
			w.p("value = [%s, %s]\n", num(a.Value), num(a.ValueMax))
		} else {
			w.p("value = %s\n", num(a.Value))
		}
	}
	if a.Region && len(a.Members) == 0 && a.SectorOf == "" && a.Extra["map:clip"] == "false" {
		w.p("clip = false\n") // kept whole, or its rings already its land part
	}
	switch {
	case a.SectorOf != "":
		w.p("in = %s\n", quote(a.SectorOf))
	case a.In != "":
		w.p("in = %s\n", quote(a.In))
	}
}

func (w *writer) group(a *scene.Area) {
	w.p("\n[group.%s]\n", key(a.ID))
	w.areaBody(a)
	w.regionKeys(a)
}

func (w *writer) sector(a *scene.Area) {
	w.p("\n[sector.%s]\n", key(a.ID))
	w.areaBody(a)
	w.regionKeys(a)
}

func (w *writer) scale(sc *scene.Scale) {
	w.p("\n[scale]\n")
	if sc.Title != "" {
		w.p("title = %s\n", quote(sc.Title))
	}
	if len(sc.Steps) > 0 {
		parts := make([]string, len(sc.Steps))
		for i, v := range sc.Steps {
			parts[i] = num(v)
		}
		w.p("steps = [%s]\n", strings.Join(parts, ", "))
	}
	if len(sc.Labels) > 0 {
		w.p("labels = %s\n", strList(sc.Labels))
	}
	if len(sc.Colours) > 0 {
		w.p("colours = %s\n", strList(sc.Colours))
	}
	if sc.None != "" {
		w.p("none = %s\n", quote(sc.None))
	}
	if sc.NoneColour != "" {
		w.p("none-colour = %s\n", quote(sc.NoneColour))
	}
}

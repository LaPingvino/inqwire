// Package maplang reads and writes InqWire's map language: a TOML file
// of stations with geographic positions, lines over them, hubs, ferries,
// water with named features, styles and assertions. Read turns it into a
// scene (package scene) plus the options for the map layout (package
// metro); Write turns them back into the language. Draw runs the whole
// pipeline: read, lay out, place labels, check.
//
// docs/MAPS.md is the reference.
package maplang

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/internal/tomlpos"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
)

// Map is a map file as read: the scene and how to lay it out.
type Map struct {
	Scene  *scene.Scene
	Layout metro.Options
	// Implicit lists, per line, the stations a line named that have no
	// table of their own (a typo, or a station placed between its
	// neighbours on purpose); Draw reports each as a warning.
	Implicit []Implicit
	// Boxes are where the [box] tables put their boxes, by group ID.
	Boxes []*Box
	// Columns is how many boxes without pos go side by side (map key
	// columns; default 2).
	Columns int
	// Target is the size the map is drawn for ([map] size); zero for
	// the canvas as written. Options.Target overrides it.
	Target scene.Target
	// NoExpand ([map] expand = false) keeps a crowded centre as it is
	// (see AutoFactors).
	NoExpand bool
	// LayoutGiven says the source chose the layout ([map] layout), which
	// a style sheet's angles then leave alone.
	LayoutGiven bool
	// AnglesGiven says it named the angle set too ("octilinear",
	// "orthogonal", "hexalinear"; "schematic" leaves it to the sheet).
	AnglesGiven bool

	// Panels are the map's [panel] tables: drawn, it is a figure
	// (scene.Figure) of its main drawing and these.
	Panels []*Panel
	// figure is what the map was read from, without its panels, to
	// draw its main drawing and each panel from.
	figure *figureSource

	// typeScale is how fit scaled the map's lengths with its type (1
	// when not fitted): a style sheet's lengths in points scale alike.
	typeScale float64
	// styled says the style sheet's layout phase has been applied.
	styled bool
	// marginSet says the source gave [map] margin.
	marginSet bool
}

// Box is how a [box] table places its box: at Pos (top-left, points)
// with Size, or, without Pos, in Row (1 up; 0: the next free place) of
// the boxes flowed over the canvas.
type Box struct {
	ID   string
	Pos  *geom.Point
	Size geom.Point
	Row  int
}

// Implicit is a station made up from a name in a line.
type Implicit struct {
	Line, Station, Name string
}

// Defaults.
const (
	DefaultWidth    = 800.0
	DefaultHeight   = 600.0
	DefaultFontSize = 9.0
	DefaultMode     = "rail"
)

// Error is a mistake in a map file, with where it is.
type Error struct {
	Where string // "station.cacilhas.at"; "" for TOML that does not parse
	Msg   string
	// Line and Col are where in the source, from 1: of the key, or of
	// the TOML that does not parse; 0 when not known (Read sets them).
	Line, Col int
}

func (e *Error) Error() string {
	var parts []string
	if e.Line > 0 {
		parts = append(parts, fmt.Sprintf("line %d, column %d", e.Line, e.Col))
	}
	if e.Where != "" {
		parts = append(parts, e.Where)
	}
	return strings.Join(append(parts, e.Msg), ": ")
}

// Read parses a map file.
func Read(src []byte) (*Map, error) { return read(src, nil) }

func read(src []byte, lookup Lookup) (*Map, error) {
	var raw map[string]any
	md, err := toml.Decode(string(src), &raw)
	if err != nil {
		var pe toml.ParseError
		if errors.As(err, &pe) {
			e := &Error{Msg: pe.Message}
			e.Line, e.Col = tomlpos.Of(src, pe.Position.Start, pe.Position.Line, pe.Position.Col)
			return nil, e
		}
		return nil, &Error{Msg: err.Error()}
	}
	r := &reader{md: md, m: &Map{Scene: scene.New("")}, lookup: lookup}
	if err := r.read(raw); err != nil {
		var e *Error
		if errors.As(err, &e) && e.Line == 0 && e.Where != "" {
			e.Line, e.Col = tomlpos.Find(src, e.Where)
		}
		return nil, err
	}
	return r.m, nil
}

type reader struct {
	md toml.MetaData
	m  *Map
	// hubOf maps a station ID to its hub, for labels.
	hubOf map[string]string
	// lookup finds the files [areas] tables name.
	lookup Lookup
	// byGroup are the groups a source's group-by made, and inGroup the
	// areas that name their group (in), joined once all is read.
	byGroup []*scene.Area
	inGroup [][2]string
}

// table is a TOML table with its path, tracking which keys were used so
// that unknown keys are reported.
type table struct {
	path string
	v    map[string]any
	used map[string]bool
}

func newTable(path string, v any) (*table, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, &Error{Where: path, Msg: "wants a table"}
	}
	return &table{path: path, v: m, used: map[string]bool{}}, nil
}

func (t *table) at(key string) string {
	if t.path == "" {
		return key
	}
	return t.path + "." + key
}

func (t *table) get(keys ...string) (any, string, bool) {
	for _, k := range keys {
		if v, ok := t.v[k]; ok {
			t.used[k] = true
			return v, k, true
		}
	}
	return nil, "", false
}

func (t *table) str(keys ...string) (string, error) {
	v, k, ok := t.get(keys...)
	if !ok {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", &Error{Where: t.at(k), Msg: "wants a string"}
	}
	return s, nil
}

func (t *table) num(keys ...string) (float64, bool, error) {
	v, k, ok := t.get(keys...)
	if !ok {
		return 0, false, nil
	}
	f, ok := toFloat(v)
	if !ok {
		return 0, false, &Error{Where: t.at(k), Msg: "wants a number"}
	}
	return f, true, nil
}

func (t *table) boolean(key string) (bool, bool, error) {
	v, _, ok := t.get(key)
	if !ok {
		return false, false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, false, &Error{Where: t.at(key), Msg: "wants true or false"}
	}
	return b, true, nil
}

func (t *table) strs(keys ...string) ([]string, error) {
	v, k, ok := t.get(keys...)
	if !ok {
		return nil, nil
	}
	if s, ok := v.(string); ok {
		return []string{s}, nil
	}
	arr, ok := v.([]any)
	if !ok {
		return nil, &Error{Where: t.at(k), Msg: "wants a list of strings"}
	}
	out := make([]string, len(arr))
	for i, x := range arr {
		s, ok := x.(string)
		if !ok {
			return nil, &Error{Where: fmt.Sprintf("%s[%d]", t.at(k), i), Msg: "wants a string"}
		}
		out[i] = s
	}
	return out, nil
}

// done reports the first key that was never asked for.
func (t *table) done() error {
	var unknown []string
	for k := range t.v {
		if !t.used[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return &Error{Where: t.at(unknown[0]), Msg: "unknown key"}
}

func toFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case int64:
		return float64(x), true
	case float64:
		return x, true
	}
	return 0, false
}

// pair reads [a, b].
func pair(where string, v any) ([2]float64, error) {
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		return [2]float64{}, &Error{Where: where, Msg: "wants [x, y] (for a position: [longitude, latitude])"}
	}
	var out [2]float64
	for i, x := range arr {
		f, ok := toFloat(x)
		if !ok {
			return out, &Error{Where: where, Msg: "wants two numbers"}
		}
		out[i] = f
	}
	return out, nil
}

func geoOf(where string, v any) (*scene.GeoPos, error) {
	p, err := pair(where, v)
	if err != nil {
		return nil, err
	}
	if p[0] < -180 || p[0] > 180 || p[1] < -90 || p[1] > 90 {
		if p[0] >= -90 && p[0] <= 90 && p[1] >= -180 && p[1] <= 180 {
			return nil, &Error{Where: where, Msg: fmt.Sprintf("[%s, %s] is not on the globe, but [%s, %s] is: positions are [longitude, latitude], latitude second",
				num(p[0]), num(p[1]), num(p[1]), num(p[0]))}
		}
		return nil, &Error{Where: where, Msg: "wants [longitude, latitude] in degrees (longitude −180…180, latitude −90…90)"}
	}
	return &scene.GeoPos{Lon: p[0], Lat: p[1]}, nil
}

func ringOf(where string, v any) ([]scene.GeoPos, error) {
	arr, ok := v.([]any)
	if !ok {
		return nil, &Error{Where: where, Msg: "wants a list of [longitude, latitude]"}
	}
	if len(arr) < 3 {
		return nil, &Error{Where: where, Msg: "a ring needs at least 3 points"}
	}
	out := make([]scene.GeoPos, len(arr))
	for i, x := range arr {
		g, err := geoOf(fmt.Sprintf("%s[%d]", where, i), x)
		if err != nil {
			return nil, err
		}
		out[i] = *g
	}
	return out, nil
}

// dashOf reads "12 8" or [12, 8].
func dashOf(where string, v any) ([]float64, error) {
	var parts []any
	switch x := v.(type) {
	case string:
		for _, f := range strings.FieldsFunc(x, func(r rune) bool { return r == ' ' || r == ',' }) {
			parts = append(parts, f)
		}
	case []any:
		parts = x
	default:
		return nil, &Error{Where: where, Msg: `wants a dash pattern: "12 8" or [12, 8]`}
	}
	var out []float64
	for _, p := range parts {
		var f float64
		var ok bool
		if s, isStr := p.(string); isStr {
			var err error
			f, err = strconv.ParseFloat(s, 64)
			ok = err == nil
		} else {
			f, ok = toFloat(p)
		}
		if !ok || f < 0 {
			return nil, &Error{Where: where, Msg: `wants a dash pattern: "12 8" or [12, 8]`}
		}
		out = append(out, f)
	}
	return out, nil
}

// order lists the IDs of the tables under section (e.g. "station") in
// the order the file gives them.
func (r *reader) order(section string, v any) ([]string, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, &Error{Where: section, Msg: "wants tables: [" + section + ".ID]"}
	}
	seen := map[string]bool{}
	var out []string
	for _, k := range r.md.Keys() {
		if len(k) >= 2 && k[0] == section && !seen[k[1]] {
			if _, ok := m[k[1]]; ok {
				seen[k[1]] = true
				out = append(out, k[1])
			}
		}
	}
	// Anything the metadata did not list (it always should), sorted.
	var rest []string
	for id := range m {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	return append(out, rest...), nil
}

// subOrder lists the IDs under section.id.sub in file order.
func (r *reader) subOrder(path []string, m map[string]any) []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range r.md.Keys() {
		if len(k) > len(path) && equalPrefix(k, path) && !seen[k[len(path)]] {
			if _, ok := m[k[len(path)]]; ok {
				seen[k[len(path)]] = true
				out = append(out, k[len(path)])
			}
		}
	}
	var rest []string
	for id := range m {
		if !seen[id] {
			rest = append(rest, id)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}

func equalPrefix(k toml.Key, p []string) bool {
	for i, s := range p {
		if k[i] != s {
			return false
		}
	}
	return true
}

// Sections, in the order they are read.
var sections = []string{"map", "style", "station", "line", "ferry", "hub", "areas", "water", "area", "group", "sector", "scale", "connection", "note", "box", "panel"}

func (r *reader) read(raw map[string]any) error {
	for k := range raw {
		known := false
		for _, s := range sections {
			known = known || k == s
		}
		if !known {
			return &Error{Where: k, Msg: "unknown section (known: " + strings.Join(sections, ", ") + ")"}
		}
	}
	s := r.m.Scene
	s.Canvas = geom.R(0, 0, DefaultWidth, DefaultHeight)
	s.CanvasFixed = true
	s.Legend = scene.Legend{Show: true}
	for k, v := range Builtin {
		s.Styles[k] = v
	}
	s.Default = scene.Style{FontSize: DefaultFontSize}
	r.m.Layout = metro.Options{Schematic: true}
	var mapAsserts []string
	if v, ok := raw["map"]; ok {
		var err error
		if mapAsserts, err = r.readMap(v); err != nil {
			return err
		}
	}
	if v, ok := raw["style"]; ok {
		ids, err := r.order("style", v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readStyle(id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	// Hubs first, by membership only: a station in a hub has no label of
	// its own unless it names one.
	r.hubOf = map[string]string{}
	if v, ok := raw["hub"]; ok {
		if m, ok := v.(map[string]any); ok {
			for id, h := range m {
				if hm, ok := h.(map[string]any); ok {
					for _, key := range []string{"stations", "nodes"} {
						if arr, ok := hm[key].([]any); ok {
							for _, x := range arr {
								if st, ok := x.(string); ok {
									r.hubOf[st] = id
								}
							}
						}
					}
				}
			}
		}
	}
	if v, ok := raw["station"]; ok {
		ids, err := r.order("station", v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readStation(id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	for _, section := range []string{"line", "ferry"} {
		v, ok := raw[section]
		if !ok {
			continue
		}
		ids, err := r.order(section, v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readLine(section, id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	if v, ok := raw["hub"]; ok {
		ids, err := r.order("hub", v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readHub(id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	// water before the regions of [areas] sources and [area] tables:
	// drawn under them, and in the order Write gives back
	for _, section := range []string{"water", "areas", "area"} {
		if section == "areas" {
			if v, ok := raw["areas"]; ok {
				ids, err := r.order("areas", v)
				if err != nil {
					return err
				}
				for _, id := range ids {
					if err := r.readSource(id, v.(map[string]any)[id]); err != nil {
						return err
					}
				}
			}
			continue
		}
		v, ok := raw[section]
		if !ok {
			continue
		}
		ids, err := r.order(section, v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readArea(section, id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	for _, section := range []string{"group", "sector"} {
		v, ok := raw[section]
		if !ok {
			continue
		}
		ids, err := r.order(section, v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			var err error
			if section == "group" {
				err = r.readGroup(id, v.(map[string]any)[id])
			} else {
				err = r.readSector(id, v.(map[string]any)[id])
			}
			if err != nil {
				return err
			}
		}
	}
	if v, ok := raw["scale"]; ok {
		if err := r.readScale(v); err != nil {
			return err
		}
	}
	if err := r.resolveRegions(); err != nil {
		return err
	}
	if v, ok := raw["connection"]; ok {
		ids, err := r.order("connection", v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readConnection(id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
	}
	for _, section := range []string{"note", "box"} {
		v, ok := raw[section]
		if !ok {
			continue
		}
		ids, err := r.order(section, v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			var err error
			if section == "note" {
				err = r.readNote(id, v.(map[string]any)[id])
			} else {
				err = r.readBox(id, v.(map[string]any)[id])
			}
			if err != nil {
				return err
			}
		}
	}
	for _, a := range mapAsserts {
		s.Assertions = append(s.Assertions, scene.ParseAssertion(a))
	}
	if v, ok := raw["panel"]; ok {
		ids, err := r.order("panel", v)
		if err != nil {
			return err
		}
		for _, id := range ids {
			if err := r.readPanel(id, v.(map[string]any)[id]); err != nil {
				return err
			}
		}
		if err := r.checkPanels(); err != nil {
			return err
		}
		rest := map[string]any{}
		for k, x := range raw {
			if k != "panel" {
				rest[k] = x
			}
		}
		r.m.figure = &figureSource{raw: rest, md: r.md, lookup: r.lookup}
	}
	r.markInterchanges()
	r.rank()
	r.badges()
	r.holdTermini()
	return r.resolveExpand()
}

// holdTermini keeps the name of every station or hub a terminus
// assertion names off leader lines (scene.Label.NoLeader): the
// assertion holds it by its station, so a leader would only trade a
// name without a place for a failed assertion, and keep a fit from
// giving the way that brings it back.
func (r *reader) holdTermini() {
	s := r.m.Scene
	for _, a := range s.Assertions {
		if a.Kind != "terminus" || len(a.Args) != 2 {
			continue
		}
		ref := a.Args[1]
		for _, n := range s.Nodes {
			if n.XLabel != nil && (n.ID == ref || n.XLabel.Lines()[0] == ref) {
				n.XLabel.NoLeader = true
			}
		}
		for _, g := range s.Groups {
			if g.Label != nil && (g.ID == ref || g.Label.Lines()[0] == ref) {
				g.Label.NoLeader = true
			}
		}
	}
}

// rank gives every station's name its importance (scene.Importance),
// unless the station says it (importance = "…"): a terminus is Key; a
// junction (three or more neighbours over all lines), a station with
// other modes, and a hub are Major; a stop between two others is
// Normal, so on a drawing with a target size its name may give way.
func (r *reader) rank() {
	s := r.m.Scene
	nbrs := map[string]map[string]bool{}
	end := map[string]bool{}
	for _, l := range s.Lines {
		if l.Context == "badge" {
			continue
		}
		for i, st := range l.Stops {
			if nbrs[st] == nil {
				nbrs[st] = map[string]bool{}
			}
			if i > 0 && l.Stops[i-1] != st {
				nbrs[st][l.Stops[i-1]] = true
			}
			if i+1 < len(l.Stops) && l.Stops[i+1] != st {
				nbrs[st][l.Stops[i+1]] = true
			}
		}
		if l.Mode != "ferry" && l.Context == "" && len(l.Stops) > 1 && l.Stops[0] != l.Stops[len(l.Stops)-1] {
			end[l.Stops[0]], end[l.Stops[len(l.Stops)-1]] = true, true
		}
	}
	imp := map[string]scene.Importance{}
	for _, n := range s.Nodes {
		i := scene.Normal
		switch {
		case end[n.ID]:
			i = scene.Key
		case len(nbrs[n.ID]) >= 3 || len(n.Modes) > 0 || r.hubOf[n.ID] != "":
			i = scene.Major
		}
		imp[n.ID] = i
		if n.XLabel != nil && n.Extra["map:importance"] == "" {
			n.XLabel.Importance = i
		}
	}
	for _, g := range s.Groups {
		if g.Kind != "hub" || g.Label == nil || g.Extra["map:importance"] != "" {
			continue
		}
		i := scene.Major
		for _, m := range g.Members {
			i = max(i, imp[m])
		}
		g.Label.Importance = i
	}
}

func (r *reader) readMap(v any) ([]string, error) {
	t, err := newTable("map", v)
	if err != nil {
		return nil, err
	}
	s := r.m.Scene
	if s.Name, err = t.str("title", "name"); err != nil {
		return nil, err
	}
	if s.Legend.Subheading, err = t.str("subtitle"); err != nil {
		return nil, err
	}
	if s.Legend.Notes, err = t.strs("notes", "note"); err != nil {
		return nil, err
	}
	if c, ok, err := t.num("columns"); err != nil {
		return nil, err
	} else if ok {
		if c < 1 || c != float64(int(c)) {
			return nil, &Error{Where: "map.columns", Msg: "wants a whole number, 1 or more"}
		}
		r.m.Columns = int(c)
	}
	s.Legend.Heading = s.Name
	if b, ok, err := t.boolean("show_title"); err != nil {
		return nil, err
	} else if ok && !b {
		s.Legend.Heading, s.Legend.Subheading = "", ""
		s.Extra["map:show_title"] = "false"
		if sub, _ := t.str("subtitle"); sub != "" {
			s.Extra["map:subtitle"] = sub
		}
	}
	w, okw, err := t.num("width")
	if err != nil {
		return nil, err
	}
	h, okh, err := t.num("height")
	if err != nil {
		return nil, err
	}
	if okw || okh {
		if !okw {
			w = DefaultWidth
		}
		if !okh {
			h = DefaultHeight
		}
		if w <= 0 || h <= 0 {
			return nil, &Error{Where: "map", Msg: "width and height must be positive"}
		}
		s.Canvas = geom.R(0, 0, w, h)
	}
	if v, _, ok := t.get("size"); ok {
		if r.m.Target, err = targetOf("map.size", v); err != nil {
			return nil, err
		}
	}
	if gs, err := t.strs("give"); err != nil {
		return nil, err
	} else if gs != nil {
		order, err := scene.ParseGive(strings.Join(gs, ","))
		if err != nil {
			return nil, &Error{Where: "map.give", Msg: err.Error()}
		}
		if order == nil {
			order = []scene.GiveStep{} // give = []: nothing gives
		}
		s.GiveOrder = order
	}
	if v, ok, err := t.num("min-type"); err != nil {
		return nil, err
	} else if ok {
		if v <= 0 {
			return nil, &Error{Where: "map.min-type", Msg: "must be a positive type size in points"}
		}
		setKnobs(s, map[string]float64{scene.KnobMinType: v})
	}
	if m, ok, err := t.num("margin"); err != nil {
		return nil, err
	} else if ok {
		r.m.Layout.Margin = m
		r.m.marginSet = true
	}
	if g, ok, err := t.num("grid"); err != nil {
		return nil, err
	} else if ok {
		r.m.Layout.Grid = g
	}
	if g, ok, err := t.num("simplify"); err != nil {
		return nil, err
	} else if ok {
		r.m.Layout.Simplify = g
	}
	if s.StyleSheet, err = t.str("style"); err != nil {
		return nil, err
	}
	casing, err := t.str("casing")
	if err != nil {
		return nil, err
	}
	if casing == "auto" {
		casing = AutoCasing
	}
	r.m.Scene.Casing = casing
	proj, err := t.str("projection")
	if err != nil {
		return nil, err
	}
	switch proj {
	case "", "equirect":
	case "plane":
		r.m.Layout.Plane = true
	default:
		return nil, &Error{Where: "map.projection", Msg: `wants "equirect" (longitude and latitude) or "plane" (x and y in the map's own units)`}
	}
	if a, err := t.str("attribution"); err != nil {
		return nil, err
	} else {
		r.addAttribution(a)
	}
	layout, err := t.str("layout", "rules")
	if err != nil {
		return nil, err
	}
	r.m.LayoutGiven = layout != ""
	r.m.AnglesGiven = layout == "octilinear" || layout == "orthogonal" || layout == "hexalinear"
	switch layout {
	case "", "schematic", "tfl", "octilinear":
		r.m.Layout.Schematic = true
	case "orthogonal":
		r.m.Layout.Schematic, r.m.Layout.Angles = true, metro.Orthogonal
	case "hexalinear":
		r.m.Layout.Schematic, r.m.Layout.Angles = true, metro.Hexalinear
	case "geographic":
		r.m.Layout.Schematic = false
	default:
		return nil, &Error{Where: "map.layout", Msg: `wants "schematic" (or "octilinear"), "orthogonal", "hexalinear" or "geographic"`}
	}
	if v, _, ok := t.get("expand"); ok && v == false {
		r.m.NoExpand = true
	} else if ok {
		et, err := newTable("map.expand", v)
		if err != nil {
			return nil, err
		}
		e := &metro.Expand{Factor: 2, Radius: 3}
		if e.Centre, err = et.str("centre", "center"); err != nil {
			return nil, err
		}
		if v, _, ok := et.get("at"); ok {
			if e.At, err = geoOf("map.expand.at", v); err != nil {
				return nil, err
			}
		}
		if f, ok, err := et.num("factor"); err != nil {
			return nil, err
		} else if ok {
			e.Factor = f
		}
		if f, ok, err := et.num("radius"); err != nil {
			return nil, err
		} else if ok {
			e.Radius = f
		}
		if f, ok, err := et.num("outer"); err != nil {
			return nil, err
		} else if ok {
			if f <= 0 || f > 1 {
				return nil, &Error{Where: "map.expand.outer", Msg: "wants a number above 0, at most 1"}
			}
			e.Outer = f
		}
		if g, ok, err := et.boolean("grow"); err != nil {
			return nil, err
		} else if ok {
			e.Fixed = !g
		}
		if err := et.done(); err != nil {
			return nil, err
		}
		if e.Centre == "" && e.At == nil {
			return nil, &Error{Where: "map.expand", Msg: "wants centre (a station) or at ([longitude, latitude])"}
		}
		if e.Factor <= 0 || e.Radius <= 0 {
			return nil, &Error{Where: "map.expand", Msg: "factor and radius must be positive"}
		}
		r.m.Layout.Expand = e
	}
	if v, _, ok := t.get("font"); ok {
		ft, err := newTable("map.font", v)
		if err != nil {
			return nil, err
		}
		if s.Default.FontFamily, err = ft.str("family"); err != nil {
			return nil, err
		}
		s.GivenDefault.FontFamily = s.Default.FontFamily
		if f, ok, err := ft.num("size"); err != nil {
			return nil, err
		} else if ok {
			s.Default.FontSize = f
			s.GivenDefault.FontSize = f
		}
		if err := ft.done(); err != nil {
			return nil, err
		}
	}
	if v, _, ok := t.get("legend"); ok {
		switch x := v.(type) {
		case bool:
			s.Legend.Show = x
		case string:
			s.Legend.Title = x
		default:
			lt, err := newTable("map.legend", v)
			if err != nil {
				return nil, err
			}
			if b, ok, err := lt.boolean("show"); err != nil {
				return nil, err
			} else if ok {
				s.Legend.Show = b
			}
			if s.Legend.Title, err = lt.str("title"); err != nil {
				return nil, err
			}
			c, err := lt.str("corner")
			if err != nil {
				return nil, err
			}
			if c != "" {
				cc, ok := scene.ParseCompass(c)
				if !ok || cc == scene.C || cc == scene.N || cc == scene.E || cc == scene.S || cc == scene.W {
					return nil, &Error{Where: "map.legend.corner", Msg: "wants ne, nw, se or sw"}
				}
				s.Legend.Corner = cc
			}
			if err := lt.done(); err != nil {
				return nil, err
			}
		}
	}
	asserts, err := t.strs("assert")
	if err != nil {
		return nil, err
	}
	return asserts, t.done()
}

// targetOf reads [map] size: a class ("pocket", "page", "poster"),
// [width, height] in points, or { class, width, height }.
func targetOf(where string, v any) (scene.Target, error) {
	var t scene.Target
	switch x := v.(type) {
	case string:
		c, err := scene.ParseSizeClass(x)
		if err != nil {
			return t, &Error{Where: where, Msg: err.Error()}
		}
		t.Class = c
	case []any:
		p, err := pair(where, x)
		if err != nil {
			return t, err
		}
		t.Width, t.Height = p[0], p[1]
	default:
		tt, err := newTable(where, v)
		if err != nil {
			return t, err
		}
		c, err := tt.str("class")
		if err != nil {
			return t, err
		}
		if c != "" {
			if t.Class, err = scene.ParseSizeClass(c); err != nil {
				return t, &Error{Where: where + ".class", Msg: err.Error()}
			}
		}
		if f, ok, err := tt.num("width"); err != nil {
			return t, err
		} else if ok {
			t.Width = f
		}
		if f, ok, err := tt.num("height"); err != nil {
			return t, err
		} else if ok {
			t.Height = f
		}
		if err := tt.done(); err != nil {
			return t, err
		}
	}
	if t.Width < 0 || t.Height < 0 || (t.Height > 0 && t.Width == 0) {
		return t, &Error{Where: where, Msg: "width and height must be positive (height 0 or left out keeps the map's proportions)"}
	}
	return t, nil
}

func (r *reader) readStyle(id string, v any) error {
	t, err := newTable("style."+id, v)
	if err != nil {
		return err
	}
	st, err := styleOf(t)
	if err != nil {
		return err
	}
	if st.Legend, err = t.str("legend"); err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	r.m.Scene.Styles[id] = st
	if r.m.Scene.Given == nil {
		r.m.Scene.Given = map[string]bool{}
	}
	r.m.Scene.Given[id] = true
	return nil
}

// styleOf reads the drawing keys every element may have.
func styleOf(t *table) (scene.Style, error) {
	var st scene.Style
	var err error
	if st.Stroke, err = t.str("colour", "color", "stroke"); err != nil {
		return st, err
	}
	if st.Fill, err = t.str("fill"); err != nil {
		return st, err
	}
	if w, ok, err := t.num("width"); err != nil {
		return st, err
	} else if ok {
		st.StrokeWidth = w
	}
	if v, k, ok := t.get("dash"); ok {
		if st.Dash, err = dashOf(t.at(k), v); err != nil {
			return st, err
		}
	}
	if st.FontColor, err = t.str("text_colour", "text_color"); err != nil {
		return st, err
	}
	if st.Casing, err = t.str("casing"); err != nil {
		return st, err
	}
	if f, ok, err := t.num("text_size"); err != nil {
		return st, err
	} else if ok {
		st.FontSize = f
	}
	if b, ok, err := t.boolean("bold"); err != nil {
		return st, err
	} else if ok {
		st.Bold = b
	}
	if b, ok, err := t.boolean("italic"); err != nil {
		return st, err
	} else if ok {
		st.Italic = b
	}
	return st, nil
}

// labelOf reads label = "text" | false | { text, prefer, sublabel, offset }.
// It returns nil for label = false; name is the default text.
func labelOf(where, name string, v any, has bool) (*scene.Label, error) {
	return labelOfText(where, name, v, has, false)
}

// labelOfText is labelOf; allowText lets the label's text differ from
// the name (areas, whose name is kept apart from the label).
func labelOfText(where, name string, v any, has, allowText bool) (*scene.Label, error) {
	l := &scene.Label{Text: name}
	sub := ""
	if has {
		switch x := v.(type) {
		case bool:
			if !x {
				return nil, nil
			}
		case string:
			if !allowText {
				return nil, &Error{Where: where, Msg: "the text shown is the name; give name, or label = { prefer, sublabel, offset }"}
			}
			l.Text = x
		default:
			t, err := newTable(where, v)
			if err != nil {
				return nil, &Error{Where: where, Msg: `wants a string, false, or { text, prefer, sublabel, offset }`}
			}
			text, err := t.str("text")
			if err != nil {
				return nil, err
			}
			if text != "" && !allowText {
				return nil, &Error{Where: where + ".text", Msg: "the text shown is the name; set name instead"}
			}
			if text != "" {
				l.Text = text
			}
			prefer, err := t.strs("prefer")
			if err != nil {
				return nil, err
			}
			for _, p := range prefer {
				c, ok := scene.ParseCompass(p)
				if !ok || c == scene.C {
					return nil, &Error{Where: where + ".prefer", Msg: fmt.Sprintf("%q is not a compass side", p)}
				}
				l.Hint.Prefer = append(l.Hint.Prefer, c)
			}
			if sub, err = t.str("sublabel"); err != nil {
				return nil, err
			}
			if v, _, ok := t.get("offset"); ok {
				o, err := pair(where+".offset", v)
				if err != nil {
					return nil, err
				}
				l.Hint.Offset, l.Hint.HasOffset = geom.Pt(o[0], o[1]), true
			}
			if err := t.done(); err != nil {
				return nil, err
			}
		}
	}
	if strings.Contains(l.Text, "\n") {
		return nil, &Error{Where: where, Msg: "a name is one line; put a second line in sublabel"}
	}
	l.Sub = sub
	if l.Text == "" {
		return nil, nil
	}
	return l, nil
}

func (r *reader) readStation(id string, v any) error {
	where := "station." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	s := r.m.Scene
	if s.Node(id) != nil {
		return &Error{Where: where, Msg: "defined twice"}
	}
	n := &scene.Node{ID: id, Shape: scene.Circle, Class: "station", Size: geom.Pt(StationSize, StationSize), Extra: scene.Props{}}
	name, err := t.str("name")
	if err != nil {
		return err
	}
	if name == "" && r.hubOf[id] == "" {
		name = id
	}
	lv, _, has := t.get("label")
	if n.XLabel, err = labelOf(where+".label", name, lv, has); err != nil {
		return err
	}
	if v, _, ok := t.get("at"); ok {
		if n.Geo, err = geoOf(where+".at", v); err != nil {
			return err
		}
	}
	if v, _, ok := t.get("pos"); ok {
		p, err := pair(where+".pos", v)
		if err != nil {
			return err
		}
		n.Pos, n.Positioned, n.Pinned = geom.Pt(p[0], p[1]), true, true
	}
	if b, ok, err := t.boolean("pin"); err != nil {
		return err
	} else if ok && b {
		if n.Geo == nil && !n.Pinned {
			return &Error{Where: where + ".pin", Msg: "a pinned station needs at or pos"}
		}
		n.Pinned = true
	}
	if n.Modes, err = t.strs("modes", "mode"); err != nil {
		return err
	}
	if imp, err := t.str("importance"); err != nil {
		return err
	} else if imp != "" {
		i, err := scene.ParseImportance(imp)
		if err != nil {
			return &Error{Where: where + ".importance", Msg: err.Error()}
		}
		n.Extra["map:importance"] = imp
		if n.XLabel != nil {
			n.XLabel.Importance = i
		}
	}
	class, err := t.str("class")
	if err != nil {
		return err
	}
	if class != "" {
		n.Class += " " + class
	}
	if n.Style, err = styleOf(t); err != nil {
		return err
	}
	asserts, err := t.strs("assert")
	if err != nil {
		return err
	}
	for _, a := range asserts {
		s.Assertions = append(s.Assertions, scoped(a, id, stationScoped))
	}
	if err := t.done(); err != nil {
		return err
	}
	s.Nodes = append(s.Nodes, n)
	return nil
}

// StationSize is a station's diameter in points.
const StationSize = 7.0

// AutoCasing is the colour of casing = "auto" in [map]: a dark grey
// outline on every line too light to see on white.
const AutoCasing = "#4d4d4d"

// Assertion kinds whose first argument may be left out inside a line,
// station or hub table, which then supplies it.
var (
	lineScoped    = map[string]int{"on": 2, "not-via": 2, "terminus": 2}
	stationScoped = map[string]int{"only": 2, "exists": 1}
	hubScoped     = map[string]int{"connects": 1}
)

// scoped puts the table's ID in front of an assertion's arguments when
// the assertion, as written, leaves it out: "not-via:Rossio" inside
// [line.fertagus] is "not-via:fertagus:Rossio".
func scoped(text, id string, kinds map[string]int) scene.Assertion {
	a := scene.ParseAssertion(text)
	if want, ok := kinds[a.Kind]; ok && len(a.Args) == want-1 {
		return scene.ParseAssertion(a.Kind + ":" + strings.Join(append([]string{id}, a.Args...), ":"))
	}
	return a
}

// station finds a station by ID, then by name, else adds one with that
// name and no position (the layout puts it between its neighbours).
func (r *reader) station(ref string) *scene.Node {
	s := r.m.Scene
	if n := s.Node(ref); n != nil {
		return n
	}
	for _, n := range s.Nodes {
		if n.XLabel != nil && n.XLabel.Lines()[0] == ref {
			return n
		}
	}
	id := slug(ref)
	if n := s.Node(id); n != nil {
		return n
	}
	n := &scene.Node{ID: id, Shape: scene.Circle, Class: "station", Size: geom.Pt(StationSize, StationSize),
		XLabel: &scene.Label{Text: ref}, Extra: scene.Props{}}
	s.Nodes = append(s.Nodes, n)
	return n
}

// slug makes an ID from a name: lower case, letters and digits, other
// runs turned into one hyphen; accents are kept (IDs are Unicode).
func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, c := range strings.ToLower(name) {
		if unicode.IsLetter(c) || unicode.IsDigit(c) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(c)
			dash = false
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "station"
	}
	return b.String()
}

func (r *reader) readLine(section, id string, v any) error {
	where := section + "." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	s := r.m.Scene
	if s.Line(id) != nil {
		return &Error{Where: where, Msg: "a line or ferry with this ID exists already"}
	}
	l := &scene.Line{ID: id, Extra: scene.Props{}}
	if l.Label, err = t.str("name", "label"); err != nil {
		return err
	}
	if l.Label == "" {
		l.Label = id
	}
	if b, ok, err := t.boolean("legend"); err != nil {
		return err
	} else if ok && !b {
		l.Extra["map:legend"] = "false"
		l.Extra["map:name"] = l.Label
		l.Label = ""
		l.Unlisted = true
	}
	if v, _, ok := t.get("context"); ok {
		switch x := v.(type) {
		case bool:
			if x {
				return &Error{Where: where + ".context", Msg: `wants "corridor", "badge" or false`}
			}
			l.Context = "none"
		case string:
			if x != "corridor" && x != "badge" {
				return &Error{Where: where + ".context", Msg: fmt.Sprintf(`%q: wants "corridor", "badge" or false`, x)}
			}
			l.Context = x
		default:
			return &Error{Where: where + ".context", Msg: `wants "corridor", "badge" or false`}
		}
	}
	if l.Mode, err = t.str("mode"); err != nil {
		return err
	}
	if section == "ferry" {
		if l.Mode != "" && l.Mode != "ferry" {
			return &Error{Where: where + ".mode", Msg: "a ferry's mode is ferry"}
		}
		l.Mode = "ferry"
	} else if l.Mode == "" {
		l.Mode = DefaultMode
	}
	if l.Class, err = t.str("class", "style"); err != nil {
		return err
	}
	if l.Style, err = styleOf(t); err != nil {
		return err
	}
	stops, vias, err := stopList(t, "stations", "route", "stops")
	if err != nil {
		return err
	}
	if len(stops) < 2 {
		return &Error{Where: where, Msg: "a line needs at least two stations"}
	}
	for i, ref := range stops {
		known := len(s.Nodes)
		n := r.station(ref)
		if len(s.Nodes) > known {
			r.m.Implicit = append(r.m.Implicit, Implicit{Line: id, Station: n.ID, Name: ref})
		}
		l.Stops = append(l.Stops, n.ID)
		if i > 0 {
			if n.ID == l.Stops[i-1] {
				return &Error{Where: where, Msg: fmt.Sprintf("%s follows itself", ref)}
			}
			if l.Context != "badge" { // a badge line is not drawn
				s.Edges = append(s.Edges, &scene.Edge{ID: fmt.Sprintf("%s.%d", id, i), From: l.Stops[i-1], To: n.ID, Line: id, GeoVia: vias[i]})
			}
		}
	}
	asserts, err := t.strs("assert")
	if err != nil {
		return err
	}
	for _, a := range asserts {
		s.Assertions = append(s.Assertions, scoped(a, id, lineScoped))
	}
	if err := t.done(); err != nil {
		return err
	}
	s.Lines = append(s.Lines, l)
	return nil
}

func (r *reader) readHub(id string, v any) error {
	where := "hub." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	s := r.m.Scene
	g := &scene.Group{ID: id, Kind: "hub", Class: "hub", Extra: scene.Props{}}
	name, err := t.str("name")
	if err != nil {
		return err
	}
	if name == "" {
		name = id
	}
	sub, err := t.str("sublabel")
	if err != nil {
		return err
	}
	lv, _, has := t.get("label")
	if g.Label, err = labelOf(where+".label", name, lv, has); err != nil {
		return err
	}
	if imp, err := t.str("importance"); err != nil {
		return err
	} else if imp != "" {
		i, err := scene.ParseImportance(imp)
		if err != nil {
			return &Error{Where: where + ".importance", Msg: err.Error()}
		}
		g.Extra["map:importance"] = imp
		if g.Label != nil {
			g.Label.Importance = i
		}
	}
	if sub != "" && g.Label != nil {
		g.Label.Sub = sub
	}
	if g.Orient, err = t.str("capsule", "orient"); err != nil {
		return err
	}
	switch g.Orient {
	case "", "horizontal", "vertical":
	case "auto":
		g.Orient = ""
	default:
		return &Error{Where: where + ".capsule", Msg: `wants "horizontal", "vertical" or "auto"`}
	}
	members, err := t.strs("stations", "nodes")
	if err != nil {
		return err
	}
	if len(members) < 2 {
		return &Error{Where: where, Msg: "a hub joins at least two stations"}
	}
	for _, m := range members {
		n := s.Node(m)
		if n == nil {
			return &Error{Where: where + ".stations", Msg: fmt.Sprintf("no station %q (hubs name stations by ID)", m)}
		}
		g.Members = append(g.Members, n.ID)
	}
	class, err := t.str("class")
	if err != nil {
		return err
	}
	if class != "" {
		g.Class += " " + class
	}
	if g.Style, err = styleOf(t); err != nil {
		return err
	}
	asserts, err := t.strs("assert")
	if err != nil {
		return err
	}
	for _, a := range asserts {
		s.Assertions = append(s.Assertions, scoped(a, id, hubScoped))
	}
	if err := t.done(); err != nil {
		return err
	}
	s.Groups = append(s.Groups, g)
	return nil
}

func (r *reader) readArea(section, id string, v any) error {
	where := section + "." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	a, err := r.areaBody(where, id, section, t)
	if err != nil {
		return err
	}
	if section == "area" {
		a.Region = a.Kind == KindRegion
		if err := r.regionKeys(where, a, t); err != nil {
			return err
		}
	}
	var features []*scene.Area
	if v, _, ok := t.get("feature"); ok {
		fm, ok := v.(map[string]any)
		if !ok {
			return &Error{Where: where + ".feature", Msg: "wants tables: [" + where + ".feature.ID]"}
		}
		for _, fid := range r.subOrder([]string{section, id, "feature"}, fm) {
			fw := where + ".feature." + fid
			ft, err := newTable(fw, fm[fid])
			if err != nil {
				return err
			}
			kind := a.Kind
			if k, err := ft.str("kind"); err != nil {
				return err
			} else if k != "" {
				kind = k
			}
			f, err := r.areaBody(fw, fid, kind, ft)
			if err != nil {
				return err
			}
			f.Part = id
			if f.GeoAnchor == nil && len(f.GeoRings) == 0 {
				return &Error{Where: fw, Msg: "a feature needs at ([longitude, latitude]) or a ring"}
			}
			if err := ft.done(); err != nil {
				return err
			}
			features = append(features, f)
		}
	}
	if err := t.done(); err != nil {
		return err
	}
	if len(a.GeoRings) == 0 && a.GeoAnchor == nil {
		return &Error{Where: where, Msg: "an area needs a ring, rings or at"}
	}
	r.m.Scene.Areas = append(r.m.Scene.Areas, a)
	r.m.Scene.Areas = append(r.m.Scene.Areas, features...)
	return nil
}

// areaBody reads what areas and features share.
func (r *reader) areaBody(where, id, kind string, t *table) (*scene.Area, error) {
	s := r.m.Scene
	if s.Area(id) != nil && s.Area(id).ID == id {
		return nil, &Error{Where: where, Msg: "an area with this ID exists already"}
	}
	a := &scene.Area{ID: id, Kind: kind, Extra: scene.Props{}}
	if kind == "area" {
		k, err := t.str("kind")
		if err != nil {
			return nil, err
		}
		if k == "" {
			k = "land"
		}
		a.Kind = k
	}
	var err error
	if a.Name, err = t.str("name"); err != nil {
		return nil, err
	}
	lv, _, has := t.get("label")
	if a.Label, err = labelOfText(where+".label", a.Name, lv, has, true); err != nil {
		return nil, err
	}
	if v, _, ok := t.get("ring"); ok {
		ring, err := ringOf(where+".ring", v)
		if err != nil {
			return nil, err
		}
		a.GeoRings = append(a.GeoRings, ring)
	}
	if v, _, ok := t.get("rings"); ok {
		arr, ok := v.([]any)
		if !ok {
			return nil, &Error{Where: where + ".rings", Msg: "wants a list of rings"}
		}
		for i, x := range arr {
			ring, err := ringOf(fmt.Sprintf("%s.rings[%d]", where, i), x)
			if err != nil {
				return nil, err
			}
			a.GeoRings = append(a.GeoRings, ring)
		}
	}
	if v, _, ok := t.get("at"); ok {
		if a.GeoAnchor, err = geoOf(where+".at", v); err != nil {
			return nil, err
		}
	}
	if a.Class, err = t.str("class"); err != nil {
		return nil, err
	}
	if a.Style, err = styleOf(t); err != nil {
		return nil, err
	}
	return a, nil
}

// badges puts a badge for every line drawn as badges on the names of
// its stations (a hub member's on its hub's name), once per name.
func (r *reader) badges() {
	s := r.m.Scene
	for _, l := range s.Lines {
		if l.Context != "badge" {
			continue
		}
		name := l.Label
		if name == "" {
			name = l.Extra["map:name"]
		}
		if name == "" {
			name = l.ID
		}
		colour := s.LineStyle(l).Stroke
		if colour == "" {
			colour = "#444"
		}
		for _, st := range l.Stops {
			var lab *scene.Label
			if h := r.hubOf[st]; h != "" {
				if g := s.Group(h); g != nil {
					lab = g.Label
				}
			}
			if n := s.Node(st); lab == nil && n != nil {
				lab = n.XLabel
			}
			if lab == nil {
				continue
			}
			has := false
			for _, b := range lab.Badges {
				has = has || b.Text == name
			}
			if !has {
				lab.Badges = append(lab.Badges, scene.Badge{Text: name, Colour: colour})
			}
		}
	}
}

// markInterchanges adds the class "interchange" to stations served by
// more than one line and to hub members, so their names are bold, and
// "terminus" to the ends of lines; hub names are set a little larger.
func (r *reader) markInterchanges() {
	s := r.m.Scene
	count := map[string]int{}
	for _, l := range s.Lines {
		seen := map[string]bool{}
		for _, st := range l.Stops {
			if !seen[st] {
				seen[st] = true
				count[st]++
			}
		}
	}
	end := map[string]bool{}
	for _, l := range s.Lines {
		if l.Mode != "ferry" && l.Context == "" && len(l.Stops) > 0 {
			end[l.Stops[0]], end[l.Stops[len(l.Stops)-1]] = true, true
		}
	}
	for _, n := range s.Nodes {
		if count[n.ID] > 1 || r.hubOf[n.ID] != "" {
			n.Class = strings.Replace(n.Class, "station", "station interchange", 1)
		}
		// A terminus stands out: a bolder, larger circle and a bold name
		// (a hub member's hub does that already).
		if end[n.ID] && r.hubOf[n.ID] == "" {
			n.Class = strings.Replace(n.Class, "station", "station terminus", 1)
			if n.Size == geom.Pt(StationSize, StationSize) {
				n.Size = geom.Pt(TerminusSize, TerminusSize)
			}
		}
	}
	if st := s.Styles["hub"]; st.FontSize == 0 {
		st.FontSize = s.Default.FontSize * 1.1
		s.Styles["hub"] = st
	}
	if st := s.Styles["box"]; st.FontSize == 0 {
		st.FontSize = s.Default.FontSize * 1.3
		s.Styles["box"] = st
	}
	if st := s.Styles["note"]; st.FontSize == 0 {
		st.FontSize = s.Default.FontSize * 0.9
		s.Styles["note"] = st
	}
}

// TerminusSize is a terminus's diameter in points.
const TerminusSize = 9.0

// resolveExpand checks that the expand centre names a station.
func (r *reader) resolveExpand() error {
	e := r.m.Layout.Expand
	if e == nil || e.Centre == "" {
		return nil
	}
	s := r.m.Scene
	if s.Node(e.Centre) != nil {
		return nil
	}
	for _, n := range s.Nodes {
		if n.XLabel != nil && n.XLabel.Lines()[0] == e.Centre {
			return nil
		}
	}
	for _, g := range s.Groups {
		if g.ID == e.Centre || (g.Label != nil && g.Label.Lines()[0] == e.Centre) {
			return nil
		}
	}
	return &Error{Where: "map.expand.centre", Msg: fmt.Sprintf("no station %q", e.Centre)}
}

// Builtin are the styles every map starts with; a [style.NAME] table
// replaces one. Lines take the style named after their mode, areas the
// one named after their kind.
var Builtin = map[string]scene.Style{
	"station":     {Fill: "white", Stroke: "#222", StrokeWidth: 1.2},
	"interchange": {Bold: true, StrokeWidth: 1.6},
	"terminus":    {Bold: true, StrokeWidth: 2},
	"hub":         {Fill: "white", Stroke: "#222", StrokeWidth: 2, Bold: true},
	"box":         {Fill: "#eef3f8", Stroke: "#b9c9d6", StrokeWidth: 1, Bold: true},
	"note":        {FontColor: "#555555"},
	"rail":        {StrokeWidth: 4},
	"metro":       {StrokeWidth: 4},
	"tram":        {StrokeWidth: 3},
	"bus":         {StrokeWidth: 2},
	"ferry":       {Stroke: "#1f78b4", StrokeWidth: 1.5, Dash: []float64{5, 3}},
	"connection":  {Stroke: "#3d3d3d", StrokeWidth: 1.2},
	"water":       {Fill: "#dceef7", FontColor: "#2b6a94", Italic: true},
	"land":        {FontColor: "#6b5a3a", Italic: true},
	"park":        {Fill: "#d8ecd0", FontColor: "#3c6e2f", Italic: true},
}

// readNote reads [note.ID]: free text on the map, placed by the solver
// near at ([lon, lat]) or pos ([x, y] on the page), like an area's name.
func (r *reader) readNote(id string, v any) error {
	where := "note." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	if r.m.Scene.Area(id) != nil {
		return &Error{Where: where, Msg: "an area or note with this ID exists already"}
	}
	a := &scene.Area{ID: id, Kind: "note", Extra: scene.Props{}}
	text, err := t.str("text")
	if err != nil {
		return err
	}
	if text == "" {
		return &Error{Where: where + ".text", Msg: "a note needs text"}
	}
	a.Label = &scene.Label{Text: text}
	if lv, k, ok := t.get("label"); ok {
		lt, ok := lv.(map[string]any)
		if !ok {
			return &Error{Where: t.at(k), Msg: "wants { prefer = [...] }"}
		}
		l, err := labelOfText(where+".label", text, lt, true, false)
		if err != nil {
			return err
		}
		if l != nil {
			a.Label.Hint = l.Hint
		}
	}
	if v, _, ok := t.get("at"); ok {
		if a.GeoAnchor, err = geoOf(where+".at", v); err != nil {
			return err
		}
	}
	if v, _, ok := t.get("pos"); ok {
		p, err := pair(where+".pos", v)
		if err != nil {
			return err
		}
		pt := geom.Pt(p[0], p[1])
		a.Anchor = &pt
		a.Extra["map:pos"] = "true"
	}
	if a.GeoAnchor == nil && a.Anchor == nil {
		return &Error{Where: where, Msg: "a note needs at ([longitude, latitude]) or pos ([x, y])"}
	}
	if a.Class, err = t.str("class"); err != nil {
		return err
	}
	if a.Style, err = styleOf(t); err != nil {
		return err
	}
	if err := t.done(); err != nil {
		return err
	}
	r.m.Scene.Areas = append(r.m.Scene.Areas, a)
	return nil
}

// readBox reads [box.ID]: a heading and body text in a box, for
// diagrams (coverage areas, zones). items are body lines naming what
// the box contains (in:ITEM:BOX holds for them); text is free body
// text above them.
func (r *reader) readBox(id string, v any) error {
	where := "box." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	s := r.m.Scene
	if s.Group(id) != nil {
		return &Error{Where: where, Msg: "a hub or box with this ID exists already"}
	}
	g := &scene.Group{ID: id, Kind: "box", Class: "box", Extra: scene.Props{}}
	title, err := t.str("title", "name")
	if err != nil {
		return err
	}
	g.Label = &scene.Label{Text: title}
	body, err := t.str("text")
	if err != nil {
		return err
	}
	if g.Items, err = t.strs("items"); err != nil {
		return err
	}
	lines := []string{}
	if body != "" {
		lines = append(lines, body)
	}
	lines = append(lines, g.Items...)
	g.Body = &scene.Label{Text: strings.Join(lines, "\n")}
	if body != "" {
		g.Extra["map:text"] = body
	}
	b := &Box{ID: id}
	if v, _, ok := t.get("pos"); ok {
		p, err := pair(where+".pos", v)
		if err != nil {
			return err
		}
		pt := geom.Pt(p[0], p[1])
		b.Pos = &pt
	}
	if v, _, ok := t.get("size"); ok {
		p, err := pair(where+".size", v)
		if err != nil {
			return err
		}
		if p[0] <= 0 || p[1] <= 0 {
			return &Error{Where: where + ".size", Msg: "wants a positive width and height"}
		}
		b.Size = geom.Pt(p[0], p[1])
	}
	if row, ok, err := t.num("row"); err != nil {
		return err
	} else if ok {
		if row < 1 || row != float64(int(row)) {
			return &Error{Where: where + ".row", Msg: "wants a whole number, 1 or more"}
		}
		b.Row = int(row)
	}
	if c, err := t.str("class"); err != nil {
		return err
	} else if c != "" {
		g.Class = "box " + c
	}
	if g.Style, err = styleOf(t); err != nil {
		return err
	}
	asserts, err := t.strs("assert")
	if err != nil {
		return err
	}
	for _, text := range asserts {
		// in:ITEM inside [box.ID] is in:ITEM:ID.
		a := scene.ParseAssertion(text)
		if a.Kind == "in" && len(a.Args) == 1 {
			a = scene.ParseAssertion("in:" + a.Args[0] + ":" + id)
		}
		s.Assertions = append(s.Assertions, a)
	}
	if err := t.done(); err != nil {
		return err
	}
	s.Groups = append(s.Groups, g)
	r.m.Boxes = append(r.m.Boxes, b)
	return nil
}

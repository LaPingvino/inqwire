package maplang

import (
	"bytes"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
)

// Write turns a map, as read, back into the map language. Reading what
// it writes gives the same scene and layout options; writing that again
// gives the same bytes. Defaults are left out; assertions go back to the
// line, station or hub they name first, where that is shorter. Write a
// map before laying it out: a pinned station that has been laid out is
// written with its drawing position.
func Write(m *Map) []byte {
	w := &writer{m: m, s: m.Scene}
	w.write()
	return w.buf.Bytes()
}

type writer struct {
	m   *Map
	s   *scene.Scene
	buf bytes.Buffer
	// asserts left to write at map level, and those taken by a table.
	byLine, byStation, byHub map[string][]string
	mapLevel                 []string
	// implicit maps the stations a line made up to the name it used,
	// which is written back in the line instead of a station table.
	implicit map[string]string
}

func (w *writer) p(format string, a ...any) { fmt.Fprintf(&w.buf, format, a...) }

// quote writes a TOML basic string.
func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// key writes a bare key when it can, else a quoted one.
func key(s string) string {
	if s == "" {
		return `""`
	}
	for _, r := range s {
		bare := r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !bare {
			return quote(s)
		}
	}
	return s
}

func num(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func strList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = quote(x)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

func geoPair(g scene.GeoPos) string { return "[" + num(g.Lon) + ", " + num(g.Lat) + "]" }

// list writes key = [ ... ] over several lines when it is long.
func (w *writer) list(k string, items []string, perLine int) {
	if len(items) <= perLine {
		w.p("%s = [%s]\n", k, strings.Join(items, ", "))
		return
	}
	w.p("%s = [\n", k)
	for i := 0; i < len(items); i += perLine {
		end := min(i+perLine, len(items))
		w.p("  %s,\n", strings.Join(items[i:end], ", "))
	}
	w.p("]\n")
}

func (w *writer) write() {
	w.sortAsserts()
	w.mapTable()
	w.styles()
	implicit := map[string]string{}
	for _, im := range w.m.Implicit {
		implicit[im.Station] = im.Name
	}
	w.implicit = implicit
	for _, n := range w.s.Nodes {
		if _, ok := implicit[n.ID]; !ok && !n.Anchor {
			w.station(n)
		}
	}
	for _, l := range w.s.Lines {
		if l.Mode != ModeConnection {
			w.line(l)
		}
	}
	for _, g := range w.s.Groups {
		if g.Kind == "hub" {
			w.hub(g)
		}
	}
	// water first, as it is read ([water] before [area]): regions from
	// a GeoJSON source are read before both
	for _, water := range []bool{true, false} {
		for _, a := range w.s.Areas {
			if (a.Kind == "water") == water && a.Kind != "note" && a.Kind != KindGroup && a.Kind != KindSector && (a.Part == "" || w.s.Area(a.Part) == nil) {
				w.area(a)
			}
		}
	}
	for _, a := range w.s.Areas {
		if a.Kind == KindGroup {
			w.group(a)
		}
	}
	for _, a := range w.s.Areas {
		if a.Kind == KindSector {
			w.sector(a)
		}
	}
	if w.s.ValueScale != nil {
		w.scale(w.s.ValueScale)
	}
	w.connections()
	for _, a := range w.s.Areas {
		if a.Kind == "note" {
			w.note(a)
		}
	}
	for _, b := range w.m.Boxes {
		if g := w.s.Group(b.ID); g != nil {
			w.box(g, b)
		}
	}
	w.panels()
}

func (w *writer) note(a *scene.Area) {
	w.p("\n[note.%s]\n", key(a.ID))
	w.p("text = %s\n", quote(a.Label.Text))
	if h := a.Label.Hint; len(h.Prefer) > 0 {
		ps := make([]string, len(h.Prefer))
		for i, d := range h.Prefer {
			ps[i] = string(d)
		}
		w.p("label = { prefer = %s }\n", strList(ps))
	}
	if a.GeoAnchor != nil {
		w.p("at = %s\n", geoPair(*a.GeoAnchor))
	} else if a.Anchor != nil {
		w.p("pos = [%s, %s]\n", num(a.Anchor.X), num(a.Anchor.Y))
	}
	if a.Class != "" {
		w.p("class = %s\n", quote(a.Class))
	}
	w.style(a.Style)
}

func (w *writer) box(g *scene.Group, b *Box) {
	w.p("\n[box.%s]\n", key(g.ID))
	if g.Label != nil && g.Label.Text != "" {
		w.p("title = %s\n", quote(g.Label.Text))
	}
	if t := g.Extra["map:text"]; t != "" {
		w.p("text = %s\n", quote(t))
	}
	if len(g.Items) > 0 {
		w.list("items", quoteAll(g.Items), 4)
	}
	if b.Pos != nil {
		w.p("pos = [%s, %s]\n", num(b.Pos.X), num(b.Pos.Y))
	}
	if b.Size.X > 0 {
		w.p("size = [%s, %s]\n", num(b.Size.X), num(b.Size.Y))
	}
	if b.Row > 0 {
		w.p("row = %d\n", b.Row)
	}
	if c := userClass(g.Class, "box"); c != "" {
		w.p("class = %s\n", quote(c))
	}
	w.style(g.Style)
}

func quoteAll(xs []string) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = quote(x)
	}
	return out
}

// sortAsserts decides where each assertion is written.
func (w *writer) sortAsserts() {
	w.byLine, w.byStation, w.byHub = map[string][]string{}, map[string][]string{}, map[string][]string{}
	hubs := map[string]bool{}
	for _, g := range w.s.Groups {
		if g.Kind == "hub" {
			hubs[g.ID] = true
		}
	}
	for _, a := range w.s.Assertions {
		rest := func() string { return strings.Join(append([]string{a.Kind}, a.Args[1:]...), ":") }
		switch {
		case len(a.Args) == lineScoped[a.Kind] && len(a.Args) > 0 && w.s.Line(a.Args[0]) != nil:
			w.byLine[a.Args[0]] = append(w.byLine[a.Args[0]], rest())
		case len(a.Args) == stationScoped[a.Kind] && len(a.Args) > 0 && w.s.Node(a.Args[0]) != nil:
			w.byStation[a.Args[0]] = append(w.byStation[a.Args[0]], rest())
		case len(a.Args) == hubScoped[a.Kind] && len(a.Args) > 0 && hubs[a.Args[0]]:
			w.byHub[a.Args[0]] = append(w.byHub[a.Args[0]], rest())
		default:
			w.mapLevel = append(w.mapLevel, a.Source)
		}
	}
}

func (w *writer) mapTable() {
	s, lo := w.s, w.m.Layout
	w.p("[map]\n")
	if s.Name != "" {
		w.p("title = %s\n", quote(s.Name))
	}
	if sub := s.Legend.Subheading; sub != "" {
		w.p("subtitle = %s\n", quote(sub))
	} else if sub := s.Extra["map:subtitle"]; sub != "" {
		w.p("subtitle = %s\n", quote(sub))
	}
	if s.Extra["map:show_title"] == "false" {
		w.p("show_title = false\n")
	}
	if len(s.Legend.Notes) > 0 {
		w.p("notes = %s\n", strList(s.Legend.Notes))
	}
	if s.Attribution != "" {
		w.p("attribution = %s\n", quote(s.Attribution))
	}
	if w.m.Layout.Plane {
		w.p("projection = \"plane\"\n")
	}
	if w.m.Columns != 0 {
		w.p("columns = %d\n", w.m.Columns)
	}
	if s.Canvas.W() != DefaultWidth || s.Canvas.H() != DefaultHeight {
		w.p("width = %s\nheight = %s\n", num(s.Canvas.W()), num(s.Canvas.H()))
	}
	if t := w.m.Target; !t.IsZero() {
		switch {
		case t.Width == 0:
			w.p("size = %s\n", quote(string(t.Class)))
		case t.Class == "":
			w.p("size = [%s, %s]\n", num(t.Width), num(t.Height))
		default:
			parts := []string{"class = " + quote(string(t.Class)), "width = " + num(t.Width)}
			if t.Height > 0 {
				parts = append(parts, "height = "+num(t.Height))
			}
			w.p("size = { %s }\n", strings.Join(parts, ", "))
		}
	}
	if g := s.GiveOrder; g != nil {
		q := make([]string, len(g))
		for i, x := range g {
			q[i] = quote(string(x))
		}
		w.p("give = [%s]\n", strings.Join(q, ", "))
	}
	if v, ok := s.Knobs[scene.KnobMinType]; ok {
		w.p("min-type = %s\n", num(v))
	}
	if lo.Margin != 0 {
		w.p("margin = %s\n", num(lo.Margin))
	}
	switch {
	case !lo.Schematic:
		w.p("layout = \"geographic\"\n")
	case lo.Angles == metro.Orthogonal:
		w.p("layout = \"orthogonal\"\n")
	case lo.Angles == metro.Hexalinear:
		w.p("layout = \"hexalinear\"\n")
	case w.m.AnglesGiven:
		w.p("layout = \"octilinear\"\n")
	case w.m.LayoutGiven:
		w.p("layout = \"schematic\"\n")
	}
	if s.StyleSheet != "" {
		w.p("style = %s\n", quote(s.StyleSheet))
	}
	if lo.Grid != 0 {
		w.p("grid = %s\n", num(lo.Grid))
	}
	if s.Casing != "" {
		w.p("casing = %s\n", quote(s.Casing))
	}
	if lo.Simplify != 0 {
		w.p("simplify = %s\n", num(lo.Simplify))
	}
	if w.m.NoExpand {
		w.p("expand = false\n")
	}
	if e := lo.Expand; e != nil {
		var parts []string
		if e.Centre != "" {
			parts = append(parts, "centre = "+quote(e.Centre))
		}
		if e.At != nil {
			parts = append(parts, "at = "+geoPair(*e.At))
		}
		parts = append(parts, "factor = "+num(e.Factor), "radius = "+num(e.Radius))
		if e.Outer != 0 {
			parts = append(parts, "outer = "+num(e.Outer))
		}
		if e.Fixed {
			parts = append(parts, "grow = false")
		}
		w.p("expand = { %s }\n", strings.Join(parts, ", "))
	}
	var font []string
	if s.Default.FontFamily != "" {
		font = append(font, "family = "+quote(s.Default.FontFamily))
	}
	if s.Default.FontSize != DefaultFontSize || s.GivenDefault.FontSize != 0 {
		font = append(font, "size = "+num(s.Default.FontSize))
	}
	if len(font) > 0 {
		w.p("font = { %s }\n", strings.Join(font, ", "))
	}
	lg := s.Legend
	switch {
	case !lg.Show:
		w.p("legend = false\n")
	case lg.Title != "" || lg.Corner != "":
		var parts []string
		if lg.Title != "" {
			parts = append(parts, "title = "+quote(lg.Title))
		}
		if lg.Corner != "" {
			parts = append(parts, "corner = "+quote(string(lg.Corner)))
		}
		w.p("legend = { %s }\n", strings.Join(parts, ", "))
	}
	w.asserts(w.mapLevel)
}

func (w *writer) asserts(as []string) {
	if len(as) == 0 {
		return
	}
	q := make([]string, len(as))
	for i, a := range as {
		q[i] = quote(a)
	}
	w.list("assert", q, 3)
}

// derived are the built-in styles whose type size Read derives from the
// map's (markInterchanges).
var derived = map[string]bool{"hub": true, "box": true, "note": true}

func (w *writer) styles() {
	names := make([]string, 0, len(w.s.Styles))
	for n := range w.s.Styles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		st := w.s.Styles[n]
		if b, ok := Builtin[n]; ok && !w.s.Given[n] {
			// A built-in the source did not write: written only when
			// changed, apart from the type size Read derives for it.
			cmp := st
			if derived[n] {
				cmp.FontSize = b.FontSize
			}
			if reflect.DeepEqual(b, cmp) {
				continue
			}
		}
		w.p("\n[style.%s]\n", key(n))
		w.style(st)
		if st.Legend != "" {
			w.p("legend = %s\n", quote(st.Legend))
		}
	}
}

// style writes the drawing keys of a style.
func (w *writer) style(st scene.Style) {
	if st.Stroke != "" {
		w.p("colour = %s\n", quote(st.Stroke))
	}
	if st.Fill != "" {
		w.p("fill = %s\n", quote(st.Fill))
	}
	if st.StrokeWidth != 0 {
		w.p("width = %s\n", num(st.StrokeWidth))
	}
	if len(st.Dash) > 0 {
		d := make([]string, len(st.Dash))
		for i, x := range st.Dash {
			d[i] = num(x)
		}
		w.p("dash = [%s]\n", strings.Join(d, ", "))
	}
	if st.FontColor != "" {
		w.p("text_colour = %s\n", quote(st.FontColor))
	}
	if st.Casing != "" {
		w.p("casing = %s\n", quote(st.Casing))
	}
	if st.FontSize != 0 {
		w.p("text_size = %s\n", num(st.FontSize))
	}
	if st.Bold {
		w.p("bold = true\n")
	}
	if st.Italic {
		w.p("italic = true\n")
	}
}

// userClass drops the classes the reader adds by itself.
func userClass(class string, builtin ...string) string {
	var out []string
	for _, c := range strings.Fields(class) {
		skip := false
		for _, b := range builtin {
			skip = skip || c == b
		}
		if !skip {
			out = append(out, c)
		}
	}
	return strings.Join(out, " ")
}

func (w *writer) inHub(id string) bool {
	for _, g := range w.s.Groups {
		if g.Kind == "hub" {
			for _, m := range g.Members {
				if m == id {
					return true
				}
			}
		}
	}
	return false
}

// labelParts are the fields of a label table beyond the name: text
// (when the first line is not the name), prefer, sublabel, offset.
func labelParts(l *scene.Label, name string) []string {
	lines := strings.SplitN(l.Text, "\n", 2)
	var parts []string
	if lines[0] != name {
		parts = append(parts, "text = "+quote(lines[0]))
	}
	if len(l.Hint.Prefer) > 0 || (l.Hint.Dir != "" && l.Hint.Dir != scene.C) {
		var ps []string
		if l.Hint.Dir != "" && l.Hint.Dir != scene.C {
			ps = append(ps, string(l.Hint.Dir))
		}
		for _, d := range l.Hint.Prefer {
			ps = append(ps, string(d))
		}
		parts = append(parts, "prefer = "+strList(ps))
	}
	if l.Sub != "" {
		parts = append(parts, "sublabel = "+quote(l.Sub))
	}
	if l.Hint.HasOffset {
		parts = append(parts, fmt.Sprintf("offset = [%s, %s]", num(l.Hint.Offset.X), num(l.Hint.Offset.Y)))
	}
	return parts
}

// labelFields writes name and label for an element whose label text is
// name plus an optional sublabel line.
func (w *writer) labelFields(l *scene.Label, hidden bool) {
	if l == nil {
		if hidden {
			w.p("label = false\n")
		}
		return
	}
	name := strings.SplitN(l.Text, "\n", 2)[0]
	w.p("name = %s\n", quote(name))
	if parts := labelParts(l, name); len(parts) > 0 {
		w.p("label = { %s }\n", strings.Join(parts, ", "))
	}
}

func (w *writer) station(n *scene.Node) {
	w.p("\n[station.%s]\n", key(n.ID))
	w.labelFields(n.XLabel, !w.inHub(n.ID))
	if n.Geo != nil {
		w.p("at = %s\n", geoPair(*n.Geo))
	}
	switch {
	case n.Pinned && n.Positioned:
		w.p("pos = [%s, %s]\n", num(n.Pos.X), num(n.Pos.Y))
	case n.Pinned:
		w.p("pin = true\n")
	}
	if len(n.Modes) > 0 {
		w.p("modes = %s\n", strList(n.Modes))
	}
	if imp := n.Extra["map:importance"]; imp != "" {
		w.p("importance = %s\n", quote(imp))
	}
	if c := userClass(n.Class, "station", "interchange", "terminus"); c != "" {
		w.p("class = %s\n", quote(c))
	}
	w.style(n.Style)
	w.asserts(w.byStation[n.ID])
}

func (w *writer) line(l *scene.Line) {
	section := "line"
	if l.Mode == "ferry" {
		section = "ferry"
	}
	w.p("\n[%s.%s]\n", section, key(l.ID))
	switch {
	case l.Extra["map:legend"] == "false":
		if name := l.Extra["map:name"]; name != "" && name != l.ID {
			w.p("name = %s\n", quote(name))
		}
		w.p("legend = false\n")
	case l.Label != l.ID:
		w.p("name = %s\n", quote(l.Label))
	}
	if l.Mode != DefaultMode && l.Mode != "ferry" {
		w.p("mode = %s\n", quote(l.Mode))
	}
	switch l.Context {
	case "corridor", "badge":
		w.p("context = %s\n", quote(l.Context))
	case "none":
		w.p("context = false\n")
	}
	if l.Class != "" {
		w.p("class = %s\n", quote(l.Class))
	}
	w.style(l.Style)
	q := make([]string, len(l.Stops))
	for i, st := range l.Stops {
		if name, ok := w.implicit[st]; ok {
			st = name
		}
		q[i] = quote(st)
	}
	w.list("stations", w.stopsWithVias(l, q), 6)
	w.asserts(w.byLine[l.ID])
}

func (w *writer) hub(g *scene.Group) {
	w.p("\n[hub.%s]\n", key(g.ID))
	if g.Label == nil {
		w.p("label = false\n")
	} else {
		w.p("name = %s\n", quote(g.Label.Text))
		if g.Label.Sub != "" {
			w.p("sublabel = %s\n", quote(g.Label.Sub))
		}
		// The sublabel has its own key on a hub; the rest of the table
		// as for stations.
		l := *g.Label
		l.Sub = ""
		if parts := labelParts(&l, l.Text); len(parts) > 0 {
			w.p("label = { %s }\n", strings.Join(parts, ", "))
		}
	}
	if g.Orient != "" {
		w.p("capsule = %s\n", quote(g.Orient))
	}
	if imp := g.Extra["map:importance"]; imp != "" {
		w.p("importance = %s\n", quote(imp))
	}
	w.p("stations = %s\n", strList(g.Members))
	if c := userClass(g.Class, "hub"); c != "" {
		w.p("class = %s\n", quote(c))
	}
	w.style(g.Style)
	w.asserts(w.byHub[g.ID])
}

func (w *writer) area(a *scene.Area) {
	section := "area"
	if a.Kind == "water" {
		section = "water"
	}
	w.p("\n[%s.%s]\n", section, key(a.ID))
	if section == "area" && a.Kind != "land" {
		w.p("kind = %s\n", quote(a.Kind))
	}
	w.areaBody(a)
	if a.Region {
		w.regionKeys(a)
	}
	for _, f := range w.s.Areas {
		if f.Part != a.ID {
			continue
		}
		w.p("\n[%s.%s.feature.%s]\n", section, key(a.ID), key(f.ID))
		if f.Kind != a.Kind {
			w.p("kind = %s\n", quote(f.Kind))
		}
		w.areaBody(f)
	}
}

func (w *writer) areaBody(a *scene.Area) {
	if a.Name != "" {
		w.p("name = %s\n", quote(a.Name))
	}
	switch {
	case a.Label == nil && a.Name != "":
		w.p("label = false\n")
	case a.Label != nil:
		if parts := labelParts(a.Label, a.Name); len(parts) > 0 {
			w.p("label = { %s }\n", strings.Join(parts, ", "))
		}
	}
	if a.GeoAnchor != nil {
		w.p("at = %s\n", geoPair(*a.GeoAnchor))
	}
	ring := func(r []scene.GeoPos) []string {
		out := make([]string, len(r))
		for i, g := range r {
			out[i] = geoPair(g)
		}
		return out
	}
	switch len(a.GeoRings) {
	case 0:
	case 1:
		w.list("ring", ring(a.GeoRings[0]), 5)
	default:
		w.p("rings = [\n")
		for _, r := range a.GeoRings {
			pts := ring(r)
			w.p("  [\n")
			for i := 0; i < len(pts); i += 5 {
				w.p("    %s,\n", strings.Join(pts[i:min(i+5, len(pts))], ", "))
			}
			w.p("  ],\n")
		}
		w.p("]\n")
	}
	if a.Class != "" {
		w.p("class = %s\n", quote(a.Class))
	}
	w.style(a.Style)
}

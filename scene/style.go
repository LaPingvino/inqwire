package scene

import (
	"fmt"
	"sort"
	"strings"
)

// Style is how an element looks. Zero fields mean "not set" and fall
// through to the class style, then to the scene default, then to the
// writer's own defaults.
type Style struct {
	Stroke      string    // CSS colour of lines and outlines; "none" for none
	Fill        string    // CSS colour inside shapes; "none" for none
	StrokeWidth float64   // points
	Dash        []float64 // dash pattern in points; empty for solid
	FontFamily  string
	FontSize    float64 // points
	FontColor   string
	Bold        bool
	Italic      bool
	Arrow       string // edge head: "normal", "none", "open", "dot"
	ArrowTail   string // edge tail: "" none, or as Arrow
	// Legend is the text shown for this style in the legend.
	Legend string
	// Casing outlines a line in this colour (CasingWidth each side), so
	// a light line shows on white; "none" for none.
	Casing string
	// NotBold and NotItalic say the text is explicitly upright and of
	// normal weight: they turn off a Bold or Italic below them (a style
	// sheet's bold = false over a built-in bold interchange).
	NotBold, NotItalic bool
	// Halo is the colour of the outline drawn under text so it reads
	// across lines ("" white, "none" for none), HaloWidth its width as
	// a share of the type size (0: 0.28). Paint only: the label solver
	// never reads either, so a halo never moves a name.
	Halo      string
	HaloWidth float64
}

// Merge returns s with every field set in over replacing it.
func (s Style) Merge(over Style) Style {
	if over.Stroke != "" {
		s.Stroke = over.Stroke
	}
	if over.Fill != "" {
		s.Fill = over.Fill
	}
	if over.StrokeWidth != 0 {
		s.StrokeWidth = over.StrokeWidth
	}
	if len(over.Dash) > 0 {
		s.Dash = over.Dash
	}
	if over.FontFamily != "" {
		s.FontFamily = over.FontFamily
	}
	if over.FontSize != 0 {
		s.FontSize = over.FontSize
	}
	if over.FontColor != "" {
		s.FontColor = over.FontColor
	}
	s.Bold = (s.Bold || over.Bold) && !over.NotBold
	s.Italic = (s.Italic || over.Italic) && !over.NotItalic
	if over.NotBold {
		s.NotBold = true
	}
	if over.NotItalic {
		s.NotItalic = true
	}
	if over.Bold {
		s.NotBold = false
	}
	if over.Italic {
		s.NotItalic = false
	}
	if over.Halo != "" {
		s.Halo = over.Halo
	}
	if over.HaloWidth != 0 {
		s.HaloWidth = over.HaloWidth
	}
	if over.Arrow != "" {
		s.Arrow = over.Arrow
	}
	if over.ArrowTail != "" {
		s.ArrowTail = over.ArrowTail
	}
	if over.Casing != "" {
		s.Casing = over.Casing
	}
	if over.Legend != "" {
		s.Legend = over.Legend
	}
	return s
}

// Resolve gives the effective style of an element with the given class
// and inline style: the scene default, then the class, then the inline
// style. Several classes may be given separated by spaces. It knows no
// element, so no style sheet's layer: NodeStyle and GroupStyle add it.
func (s *Scene) Resolve(class string, inline Style) Style {
	st := s.Default
	for _, c := range strings.Fields(class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(inline)
}

// NodeStyle is a node's effective style: Resolve of its class and own
// style, then the style sheet's layer (Node.Sheet), which holds only
// what the source leaves unset.
func (s *Scene) NodeStyle(n *Node) Style { return s.Resolve(n.Class, n.Style).Merge(n.Sheet) }

// GroupStyle is a group's effective style, as NodeStyle.
func (s *Scene) GroupStyle(g *Group) Style { return s.Resolve(g.Class, g.Style).Merge(g.Sheet) }

// LineStyle is a line's effective style: the scene default, the style
// named after its mode (a "ferry" style styles every ferry), its
// classes, then its own.
func (s *Scene) LineStyle(l *Line) Style {
	st := s.Default
	if l.Mode != "" {
		st = st.Merge(s.Styles[l.Mode])
	}
	for _, c := range strings.Fields(l.Class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(l.Style).Merge(l.Sheet)
}

// AreaStyle is an area's effective style: the scene default, the style
// named after its kind (a "water" style styles every water area), its
// classes, then its own.
func (s *Scene) AreaStyle(a *Area) Style {
	st := s.Default
	if a.Kind != "" {
		st = st.Merge(s.Styles[a.Kind])
	}
	for _, c := range strings.Fields(a.Class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(a.Style).Merge(a.Sheet)
}

// EdgeStyle is an edge's effective style: its line's style under its own.
func (s *Scene) EdgeStyle(e *Edge) Style {
	st := s.Default
	if l := s.Line(e.Line); l != nil {
		st = s.LineStyle(l)
	}
	for _, c := range strings.Fields(e.Class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(e.Style).Merge(e.Sheet)
}

// LegendEntry is one row of the legend.
type LegendEntry struct {
	Text  string
	Style Style
	Kind  string // "line" (drawn as a stroke) or "box" (a filled swatch)
	// Lines are the IDs of the lines the entry stands for: one, or
	// several drawn alike (see LegendEntries); none for a style's entry.
	Lines []string
	// Class is the named style a style's entry stands for ("" for a
	// line's entry).
	Class string
}

// LegendEntries lists what the legend shows: every line with a Label,
// then every named style with Legend text that some element uses, in
// name order. A line uses the style named after its mode and its
// classes, listed or not, so twelve lines kept out of the legend one by
// one share one entry from their style ("CP lines"); the entry is drawn
// like the first of them when the style sets no stroke of its own. A
// style used through a listed line is not repeated.
//
// Lines drawn exactly alike (stroke, width, dash) share one entry, since
// a legend of eleven identical swatches tells the reader nothing: their
// names are joined, a common first word said once ("Tram 1, 2, 3"; see
// JoinNames).
//
// Once the legend is measured (FreezeLegend), the entries are those it
// was measured with, each drawn as its lines or style are now: paint
// applied after layout repaints the legend but never changes what it
// lists.
func (s *Scene) LegendEntries() []LegendEntry {
	if s.Legend.Rows == nil {
		return s.legendEntries()
	}
	fresh := s.legendEntries()
	out := make([]LegendEntry, len(s.Legend.Rows))
	for i, e := range s.Legend.Rows {
		out[i] = e
		for _, f := range fresh {
			if f.Kind == e.Kind && f.Class == e.Class && len(f.Lines) > 0 == (len(e.Lines) > 0) &&
				(len(e.Lines) == 0 || f.Lines[0] == e.Lines[0] || contains(f.Lines, e.Lines[0])) {
				out[i].Style = f.Style
				break
			}
		}
	}
	return out
}

// FreezeLegend keeps the legend's entries as they are now (the label
// solver measures the legend with them); later calls change nothing.
func (s *Scene) FreezeLegend() {
	if s.Legend.Rows == nil {
		s.Legend.Rows = s.legendEntries()
		if s.Legend.Rows == nil {
			s.Legend.Rows = []LegendEntry{}
		}
	}
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func (s *Scene) legendEntries() []LegendEntry {
	var out []LegendEntry
	var joined [][]string // per entry of out: the line names it joins
	viaLine := map[string]bool{}
	for _, l := range s.Lines {
		if l.Label == "" || l.Unlisted || l.Context == "badge" {
			continue
		}
		for _, c := range strings.Fields(l.Class) {
			viaLine[c] = true
		}
		st := s.LineStyle(l)
		if es := s.LineEdges(l.ID); len(es) > 0 {
			st = s.EdgeStyle(es[0])
		}
		e := LegendEntry{Text: l.Label, Style: st, Kind: "line", Lines: []string{l.ID}}
		if k := alike(out, e); k >= 0 {
			if !hasEntry(out[k:k+1], e) {
				joined[k] = append(joined[k], l.Label)
			}
			out[k].Lines = append(out[k].Lines, l.ID)
			continue
		}
		out = append(out, e)
		joined = append(joined, []string{l.Label})
	}
	for k := range joined {
		out[k].Text = JoinNames(joined[k])
	}
	used := map[string]string{} // class -> kind
	mark := func(class, kind string) {
		for _, c := range strings.Fields(class) {
			if _, ok := used[c]; !ok {
				used[c] = kind
			}
		}
	}
	drawnBy := map[string]*Line{} // style -> first drawn line using it
	for _, l := range s.Lines {
		if l.Context == "badge" || len(s.LineEdges(l.ID)) == 0 {
			continue
		}
		for _, c := range append([]string{l.Mode}, strings.Fields(l.Class)...) {
			if c == "" {
				continue
			}
			mark(c, "line")
			if drawnBy[c] == nil {
				drawnBy[c] = l
			}
		}
	}
	for _, e := range s.Edges {
		mark(e.Class, "line")
	}
	for _, n := range s.Nodes {
		mark(n.Class, "box")
	}
	for _, g := range s.Groups {
		mark(g.Class, "box")
	}
	for _, a := range s.Areas {
		mark(a.Class, "box")
	}
	names := make([]string, 0, len(used))
	for c := range used {
		names = append(names, c)
	}
	sort.Strings(names)
	for _, c := range names {
		st, ok := s.Styles[c]
		if !ok || st.Legend == "" || viaLine[c] {
			continue
		}
		est := s.Default.Merge(st)
		if l := drawnBy[c]; l != nil && st.Stroke == "" {
			ls := s.LineStyle(l)
			est.Stroke = ls.Stroke
			if st.StrokeWidth == 0 {
				est.StrokeWidth = ls.StrokeWidth
			}
			if st.Dash == nil {
				est.Dash = ls.Dash
			}
		}
		e := LegendEntry{Text: st.Legend, Style: est, Kind: used[c], Class: c}
		if !hasEntry(out, e) {
			out = append(out, e)
		}
	}
	return append(out, s.scaleEntries()...)
}

// alike is the index of the line entry drawn exactly like e, -1 for
// none.
func alike(es []LegendEntry, e LegendEntry) int {
	for k, o := range es {
		if o.Kind == e.Kind && o.Style.Stroke == e.Style.Stroke && o.Style.StrokeWidth == e.Style.StrokeWidth &&
			fmt.Sprint(o.Style.Dash) == fmt.Sprint(e.Style.Dash) && o.Style.Casing == e.Style.Casing {
			return k
		}
	}
	return -1
}

// JoinNames joins the names of lines drawn alike into one legend text:
// a first word they all share is said once ("Tram 1", "Tram 2" give
// "Tram 1, 2"), otherwise the names are listed ("Red, Blue"). One name
// is itself.
func JoinNames(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	first := func(n string) (string, string) {
		if i := strings.IndexByte(n, ' '); i > 0 {
			return n[:i], n[i+1:]
		}
		return "", n
	}
	w, _ := first(names[0])
	same := w != ""
	for _, n := range names[1:] {
		if x, _ := first(n); x != w {
			same = false
		}
	}
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n
		if same {
			_, parts[i] = first(n)
		}
	}
	if same {
		return w + " " + strings.Join(parts, ", ")
	}
	return strings.Join(parts, ", ")
}

// hasEntry reports whether an entry with the same text and the same
// stroke is listed already (several ferry routes all called "Ferry").
func hasEntry(es []LegendEntry, e LegendEntry) bool {
	for _, o := range es {
		if o.Text == e.Text && o.Kind == e.Kind && o.Style.Stroke == e.Style.Stroke &&
			o.Style.StrokeWidth == e.Style.StrokeWidth && fmt.Sprint(o.Style.Dash) == fmt.Sprint(e.Style.Dash) {
			return true
		}
	}
	return false
}

// Compass is a side or corner: "n", "ne", … "nw", "c" for centre, ""
// for unset.
type Compass string

// Compass points.
const (
	N  Compass = "n"
	NE Compass = "ne"
	E  Compass = "e"
	SE Compass = "se"
	S  Compass = "s"
	SW Compass = "sw"
	W  Compass = "w"
	NW Compass = "nw"
	C  Compass = "c"
)

// Compass8 lists the eight compass points clockwise from north.
var Compass8 = []Compass{N, NE, E, SE, S, SW, W, NW}

// ParseCompass reads "n", "NE", "north-east", … ; ok is false for
// anything else.
func ParseCompass(s string) (Compass, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.NewReplacer("-", "", "_", "", " ", "").Replace(s)
	switch s {
	case "n", "north", "top", "t", "above":
		return N, true
	case "ne", "northeast":
		return NE, true
	case "e", "east", "right", "r":
		return E, true
	case "se", "southeast":
		return SE, true
	case "s", "south", "bottom", "b", "below":
		return S, true
	case "sw", "southwest":
		return SW, true
	case "w", "west", "left", "l":
		return W, true
	case "nw", "northwest":
		return NW, true
	case "c", "centre", "center", "_":
		return C, true
	}
	return "", false
}

// Vector is the compass direction as (dx, dy) with each part -1, 0 or 1
// (y down).
func (c Compass) Vector() (float64, float64) {
	switch c {
	case N:
		return 0, -1
	case NE:
		return 1, -1
	case E:
		return 1, 0
	case SE:
		return 1, 1
	case S:
		return 0, 1
	case SW:
		return -1, 1
	case W:
		return -1, 0
	case NW:
		return -1, -1
	}
	return 0, 0
}

// Shape is a node shape. Writers draw the shapes they know and fall back
// to a box.
type Shape string

// Shapes.
const (
	Box          Shape = "box"
	RoundBox     Shape = "roundbox"
	Ellipse      Shape = "ellipse"
	Circle       Shape = "circle"
	DoubleCircle Shape = "doublecircle"
	Point        Shape = "point"
	Diamond      Shape = "diamond"
	Capsule      Shape = "capsule"
	Plain        Shape = "plain" // text only, no outline
	// Tick is a transit map's stop marker: a short bar from the line
	// out towards the stop's name, in the line's colour. Its box (Size)
	// covers the bar on either side, since the name's side is chosen
	// after layout.
	Tick Shape = "tick"
)

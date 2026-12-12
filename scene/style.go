package scene

import (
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
	s.Bold = s.Bold || over.Bold
	s.Italic = s.Italic || over.Italic
	if over.Arrow != "" {
		s.Arrow = over.Arrow
	}
	if over.ArrowTail != "" {
		s.ArrowTail = over.ArrowTail
	}
	if over.Legend != "" {
		s.Legend = over.Legend
	}
	return s
}

// Resolve gives the effective style of an element with the given class
// and inline style: the scene default, then the class, then the inline
// style. Several classes may be given separated by spaces.
func (s *Scene) Resolve(class string, inline Style) Style {
	st := s.Default
	for _, c := range strings.Fields(class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(inline)
}

// EdgeStyle is an edge's effective style: its line's style under its own.
func (s *Scene) EdgeStyle(e *Edge) Style {
	st := s.Default
	if l := s.Line(e.Line); l != nil {
		st = s.Resolve(l.Class, l.Style)
	}
	for _, c := range strings.Fields(e.Class) {
		st = st.Merge(s.Styles[c])
	}
	return st.Merge(e.Style)
}

// LegendEntry is one row of the legend.
type LegendEntry struct {
	Text  string
	Style Style
	Kind  string // "line" (drawn as a stroke) or "box" (a filled swatch)
}

// LegendEntries lists what the legend shows: every line with a Label,
// then every named style with Legend text that some element uses, in
// name order. A style used only through a listed line is not repeated.
func (s *Scene) LegendEntries() []LegendEntry {
	var out []LegendEntry
	viaLine := map[string]bool{}
	for _, l := range s.Lines {
		if l.Label == "" {
			continue
		}
		for _, c := range strings.Fields(l.Class) {
			viaLine[c] = true
		}
		st := s.Resolve(l.Class, l.Style)
		if es := s.LineEdges(l.ID); len(es) > 0 {
			st = s.EdgeStyle(es[0])
		}
		out = append(out, LegendEntry{Text: l.Label, Style: st, Kind: "line"})
	}
	used := map[string]string{} // class -> kind
	mark := func(class, kind string) {
		for _, c := range strings.Fields(class) {
			if _, ok := used[c]; !ok {
				used[c] = kind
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
		out = append(out, LegendEntry{Text: st.Legend, Style: s.Default.Merge(st), Kind: used[c]})
	}
	return out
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
)

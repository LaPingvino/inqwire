package style

import (
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Phase is when Apply runs: Layout before layout (layout-shaping
// properties only), Paint once every position is fixed (all of them).
type Phase int

// Phases.
const (
	PhaseLayout Phase = iota
	PhasePaint
)

// Context is what lengths are measured against.
type Context struct {
	// PtScale scales lengths given in points: a map drawn for a size
	// class scales its lengths with its type (maplang's type scale); 0
	// is 1.
	PtScale float64
}

// Drawing are the drawing's layout-shaping properties that no element
// carries: a pipeline reads them before layout (lengths in points,
// resolved; nil or "" unset).
type Drawing struct {
	Angles       string // "octilinear" or "any"
	RouteShape   string // "polyline" or "smooth"
	CornerRadius *float64
	LineGap      *float64
	Grid         *float64
	Margin       *float64
	FontSize     *float64 // the type as written
	LabelRule    string
	// DOT: Graphviz attributes (rankdir, nodesep, ranksep, splines) as
	// Graphviz takes them, set only where the source sets none.
	DOT map[string]string
	// Routing is who routes the edges and how (edge-router,
	// edge-routing, edge-bundle); RoutingSet says the sheet set it.
	Routing    scene.Routing
	RoutingSet bool
}

// element is what a selector sees of a scene element.
type element struct {
	types, classes, ids []string
}

func fields(xs ...string) []string {
	var out []string
	for _, x := range xs {
		out = append(out, strings.Fields(x)...)
	}
	return out
}

func nodeEl(n *scene.Node) element {
	return element{[]string{ENode}, fields(n.Class), []string{n.ID}}
}

func lineEl(l *scene.Line) element {
	return element{[]string{ELine}, fields(l.Mode, l.Class), []string{l.ID}}
}

func edgeEl(s *scene.Scene, e *scene.Edge) element {
	el := element{[]string{EEdge}, fields(e.Class), []string{e.ID}}
	if l := s.Line(e.Line); l != nil {
		el.types = append(el.types, ELine)
		el.classes = append(fields(l.Mode, l.Class), el.classes...)
		el.ids = append(el.ids, l.ID)
	}
	return el
}

func groupEl(g *scene.Group) element {
	return element{[]string{EGroup}, fields(g.Kind, g.Class), []string{g.ID}}
}

func areaEl(a *scene.Area) element {
	return element{[]string{EArea}, fields(a.Kind, a.Class), []string{a.ID}}
}

// cascade is the properties the sheet gives an element, by the
// cascade: matching rules by specificity, then order, later winning;
// only properties that apply to one of its types, and of the phase.
func (sh *Sheet) cascade(el element, ph Phase) map[string]Value {
	var rules []Rule
	for _, r := range sh.Rules {
		if r.Selector.matches(el.types, el.classes, el.ids) {
			rules = append(rules, r)
		}
	}
	sort.SliceStable(rules, func(i, j int) bool {
		a, b := rules[i].Selector.specificity(), rules[j].Selector.specificity()
		if a != b {
			for k := range a {
				if a[k] != b[k] {
					return a[k] < b[k]
				}
			}
		}
		return rules[i].order < rules[j].order
	})
	out := map[string]Value{}
	for _, r := range rules {
		for name, v := range r.Props {
			p, _ := prop(name)
			if ph == PhaseLayout && p.Kind == Paint {
				continue
			}
			ok := false
			for _, t := range el.types {
				ok = ok || applies(p, t)
			}
			if ok {
				out[name] = v
			}
		}
	}
	return out
}

// Apply applies the sheet to s in phase ph. The Layout phase sets the
// sheet's layer of every element (Node.Sheet, …) to its layout-shaping
// properties, a station's marker and size, a name's preferred sides,
// the drawing's defaults, and the style properties (Scene.SheetKnobs,
// SheetGive; see Prepare); the Paint phase sets the layers again with
// the paint added, and the drawing's paint (background, legend,
// casing). Only what the source leaves unset is set. A nil sheet does
// nothing.
func (sh *Sheet) Apply(s *scene.Scene, ph Phase, c Context) {
	if sh == nil {
		return
	}
	sh.Prepare(s)
	if c.PtScale == 0 {
		c.PtScale = 1
	}
	em := s.Default.FontSize
	if em <= 0 {
		em = 14
	}
	lenOf := func(v Value) float64 {
		if v.Em {
			return v.Num * em
		}
		return v.Num * c.PtScale
	}
	// The drawing's defaults.
	dr := element{[]string{EDrawing}, nil, nil}
	dp := sh.cascade(dr, ph)
	def := toStyle(dp, lenOf)
	def.FontSize = 0 // the type as written: the pipeline's (Drawing.FontSize)
	s.Default = s.Default.Merge(minus(def, s.GivenDefault))
	if ph == PhasePaint {
		if v, ok := dp["background"]; ok {
			s.Background = v.Str
		}
		if v, ok := dp["casing"]; ok && s.Casing == "" {
			switch v.Str {
			case "auto":
				s.Casing = "#4d4d4d"
			case "none":
			default:
				s.Casing = v.Str
			}
		}
		lg := sh.cascade(element{[]string{ELegend}, nil, nil}, ph)
		s.Legend.Style = toStyle(lg, lenOf)
		if v, ok := lg["scale-colours"]; ok && s.ValueScale != nil && len(s.ValueScale.Colours) == 0 {
			s.ValueScale.SheetColours = v.List
		}
	}

	given := func(classes []string, inline ...scene.Style) scene.Style {
		g := s.GivenDefault
		for _, c := range classes {
			if s.Given[c] {
				g = g.Merge(s.Styles[c])
			}
		}
		for _, st := range inline {
			g = g.Merge(st)
		}
		return g
	}
	for _, n := range s.Nodes {
		el := nodeEl(n)
		ps := sh.cascade(el, ph)
		n.Sheet = minus(toStyle(ps, lenOf), given(el.classes, n.Style))
		if ph == PhaseLayout {
			applyNode(n, ps, lenOf)
		}
	}
	for _, l := range s.Lines {
		el := lineEl(l)
		ps := sh.cascade(el, ph)
		l.Sheet = minus(toStyle(ps, lenOf), given(el.classes, l.Style))
		if v, ok := ps["route-shape"]; ok && ph == PhaseLayout {
			l.RouteShape = v.Str
		}
	}
	for _, e := range s.Edges {
		el := edgeEl(s, e)
		var inline []scene.Style
		if l := s.Line(e.Line); l != nil {
			inline = append(inline, l.Style)
		}
		e.Sheet = minus(toStyle(sh.cascade(el, ph), lenOf), given(el.classes, append(inline, e.Style)...))
		if !s.Directed {
			e.Sheet.Arrow = "" // an arrowhead's shape, for directed graphs only
		}
	}
	for _, g := range s.Groups {
		el := groupEl(g)
		ps := sh.cascade(el, ph)
		g.Sheet = minus(toStyle(ps, lenOf), given(el.classes, g.Style))
		if ph == PhaseLayout && g.Label != nil && len(g.Label.Hint.Prefer) == 0 {
			if v, ok := ps["label-side"]; ok {
				g.Label.Hint.Prefer = sides(v.List)
			}
		}
	}
	for _, a := range s.Areas {
		el := areaEl(a)
		a.Sheet = minus(toStyle(sh.cascade(el, ph), lenOf), given(el.classes, a.Style))
	}
}

// Prepare sets the sheet's style properties on s: SheetKnobs (the
// drawing's scene.Properties and [style.fit]) and SheetGive. A
// pipeline calls it before fitting reads them; Apply calls it too.
func (sh *Sheet) Prepare(s *scene.Scene) {
	if sh == nil {
		return
	}
	k := map[string]float64{}
	drawing := sh.cascade(element{[]string{EDrawing}, nil, nil}, PhaseLayout)
	for name, v := range drawing {
		if isKnob(name) {
			k[name] = v.Num
		}
	}
	switch drawing["label-rule"].Str {
	case "horizontal":
		k[scene.KnobAlong] = 0
	case "along":
		k[scene.KnobAlong] = 2
	}
	switch drawing["reduce"].Str {
	case "never":
		k[scene.KnobReduce] = scene.ReduceNever
	case "needed":
		k[scene.KnobReduce] = scene.ReduceNeeded
	case "always":
		k[scene.KnobReduce] = scene.ReduceAlways
	}
	f := sh.Fit
	if f.MinType > 0 {
		k[scene.KnobMinType] = f.MinType
	}
	if f.MaxType > 0 {
		k[scene.KnobMaxType] = f.MaxType
	}
	if f.Grow > 0 {
		k[scene.KnobGrow] = f.Grow
	}
	if f.Shrink > 0 {
		k[scene.KnobShrink] = f.Shrink
	}
	switch f.Aspect {
	case "keep":
		k[scene.KnobAspect] = 1
		k[scene.KnobReflow] = 0
	case "free":
		k[scene.KnobAspect] = 0
	}
	if f.Reflow != nil {
		k[scene.KnobReflow] = 0
		if *f.Reflow {
			k[scene.KnobReflow] = 1
		}
	}
	s.SheetKnobs = k
	s.SheetGive = f.Give
}

// DrawingProps are the drawing's layout-shaping properties no element
// carries, lengths resolved as Apply would.
func (sh *Sheet) DrawingProps(s *scene.Scene, c Context) Drawing {
	var d Drawing
	if sh == nil {
		return d
	}
	if c.PtScale == 0 {
		c.PtScale = 1
	}
	em := s.Default.FontSize
	if em <= 0 {
		em = 14
	}
	lenOf := func(v Value) *float64 {
		x := v.Num * c.PtScale
		if v.Em {
			x = v.Num * em
		}
		return &x
	}
	ps := sh.cascade(element{[]string{EDrawing}, nil, nil}, PhaseLayout)
	d.Angles = ps["angles"].Str
	d.RouteShape = ps["route-shape"].Str
	d.LabelRule = ps["label-rule"].Str
	for name, dst := range map[string]**float64{"corner-radius": &d.CornerRadius, "line-gap": &d.LineGap, "grid": &d.Grid, "margin": &d.Margin, "font-size": &d.FontSize} {
		if v, ok := ps[name]; ok {
			*dst = lenOf(v)
		}
	}
	d.DOT = map[string]string{}
	if v, ok := ps["rank-direction"]; ok {
		d.DOT["rankdir"] = v.Str
	}
	for name, attr := range map[string]string{"node-spacing": "nodesep", "rank-spacing": "ranksep"} {
		if v, ok := ps[name]; ok {
			d.DOT[attr] = trimNum(*lenOf(v) / 72)
		}
	}
	shape := ""
	if v, ok := ps["edge-routing"]; ok {
		shape = v.Str
	}
	if v, ok := ps["edge-router"]; ok {
		d.Routing.Router, d.RoutingSet = v.Str, true
	}
	if v, ok := ps["edge-bundle"]; ok && v.Bool {
		d.Routing.Bundle, d.RoutingSet = true, true
		if d.Routing.Router == "" {
			d.Routing.Router = scene.RouterOwn
		}
	}
	if shape == scene.RouteOrthogonal && d.Routing.Router != scene.RouterOwn {
		// Graphviz's own orthogonal routes end away from their heads in
		// this build: orthogonal is InqWire's
		d.Routing.Router, d.RoutingSet = scene.RouterOwn, true
	}
	switch {
	case d.Routing.Router == scene.RouterOwn:
		d.Routing.Shape = shape
		if shape == "straight" {
			d.Routing.Shape = scene.RoutePolyline
		}
	case shape != "":
		d.DOT["splines"] = map[string]string{"spline": "spline", "polyline": "polyline", "straight": "line"}[shape]
		// edges a repair reroutes take the engine's shape
		d.Routing.Shape, d.RoutingSet = scene.RouteSpline, true
		if shape != "spline" {
			d.Routing.Shape = scene.RoutePolyline
		}
	}
	return d
}

func trimNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func isKnob(name string) bool {
	for _, k := range scene.Properties {
		if k.Name == name {
			return true
		}
	}
	return false
}

func sides(xs []string) []scene.Compass {
	out := make([]scene.Compass, 0, len(xs))
	for _, x := range xs {
		c, _ := scene.ParseCompass(x)
		out = append(out, c)
	}
	return out
}

// applyNode sets a node's marker, its size and its name's preferred
// sides where the source leaves them as the reader made them.
func applyNode(n *scene.Node, ps map[string]Value, lenOf func(Value) float64) {
	marker := n.Label == nil // a station-like marker, not a box with text in it
	if v, ok := ps["marker"]; ok && marker {
		n.Shape = map[string]scene.Shape{"circle": scene.Circle, "dot": scene.Point, "tick": scene.Tick, "box": scene.Box, "none": scene.Plain}[v.Str]
	}
	if v, ok := ps["marker-size"]; ok && marker {
		d := lenOf(v)
		n.Size = geom.Pt(d, d)
	}
	if v, ok := ps["shape"]; ok && n.Extra[scene.GivenShape] == "" && !marker {
		n.Shape = scene.Shape(v.Str)
	}
	if v, ok := ps["label-side"]; ok && n.XLabel != nil && len(n.XLabel.Hint.Prefer) == 0 && !n.XLabel.Hint.HasOffset {
		n.XLabel.Hint.Prefer = sides(v.List)
	}
}

// toStyle turns properties into a scene.Style.
func toStyle(ps map[string]Value, lenOf func(Value) float64) scene.Style {
	var st scene.Style
	for name, v := range ps {
		switch name {
		case "colour":
			st.Stroke = v.Str
		case "fill":
			st.Fill = v.Str
		case "text-colour":
			st.FontColor = v.Str
		case "dash":
			if len(v.Lengths) == 0 {
				st.Dash = []float64{0} // solid, over a dashed default
			}
			for _, l := range v.Lengths {
				st.Dash = append(st.Dash, lenOf(Value{Num: l.V, Em: l.Em}))
			}
		case "casing":
			if v.Str != "auto" {
				st.Casing = v.Str
			}
		case "outline-width", "line-width":
			st.StrokeWidth = lenOf(v)
		case "halo":
			st.Halo = v.Str
		case "halo-width":
			st.HaloWidth = v.Num
		case "font-family":
			st.FontFamily = v.Str
		case "font-size":
			st.FontSize = lenOf(v)
		case "bold":
			st.Bold, st.NotBold = v.Bool, !v.Bool
		case "italic":
			st.Italic, st.NotItalic = v.Bool, !v.Bool
		case "arrow":
			st.Arrow = v.Str
		}
	}
	return st
}

// minus is st without the fields given sets: the source's own hints
// win over the sheet.
func minus(st, given scene.Style) scene.Style {
	if given.Stroke != "" {
		st.Stroke = ""
	}
	if given.Fill != "" {
		st.Fill = ""
	}
	if given.StrokeWidth != 0 {
		st.StrokeWidth = 0
	}
	if len(given.Dash) > 0 {
		st.Dash = nil
	}
	if given.FontFamily != "" {
		st.FontFamily = ""
	}
	if given.FontSize != 0 {
		st.FontSize = 0
	}
	if given.FontColor != "" {
		st.FontColor = ""
	}
	if given.Bold || given.NotBold {
		st.Bold, st.NotBold = false, false
	}
	if given.Italic || given.NotItalic {
		st.Italic, st.NotItalic = false, false
	}
	if given.Arrow != "" {
		st.Arrow = ""
	}
	if given.Casing != "" {
		st.Casing = ""
	}
	if given.Halo != "" {
		st.Halo = ""
	}
	if given.HaloWidth != 0 {
		st.HaloWidth = 0
	}
	return st
}

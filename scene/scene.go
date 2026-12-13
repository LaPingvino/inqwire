// Package scene is InqWire's format-neutral diagram model. Every reader
// (DOT now; the map language, draw.io, Mermaid and Visio later) fills a
// Scene, every layout engine writes positions into it, the label solver
// writes label boxes into it, and every writer (SVG, DOT, …) reads from
// it. Nothing here knows about a file format: what a format carries that
// the model has no field for is kept in each element's Extra, keyed
// "format:name", so a round trip loses nothing.
//
// Coordinates are points (1/72 inch), y grows downwards, as in SVG.
package scene

import (
	"math"
	"sort"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
)

// Scene is one diagram or map.
type Scene struct {
	Name     string
	Directed bool // edges point from From to To
	Strict   bool // DOT "strict": no multi-edges

	// Canvas is the drawing area. When CanvasFixed is false it is only the
	// layout's bounding box and the SVG grows to fit everything; when true
	// (a map page, a fixed picture size) anything past it is clipped and
	// the checks say so.
	Canvas      geom.Rect
	CanvasFixed bool

	// Target is the frame the drawing is made for (zero: none), and
	// Scale how much the drawing is scaled to fit it: a host prints a
	// point of the canvas at Scale points. A pipeline that knows the
	// target sets both: a map is laid out at the target's size (Scale
	// 1), a Graphviz diagram is scaled into it.
	Target Target
	Scale  float64

	Nodes  []*Node
	Edges  []*Edge
	Lines  []*Line
	Groups []*Group
	Areas  []*Area
	Layers []Layer // drawing order, bottom first; "" is the implicit first layer

	// Styles are named styles that elements refer to by Class. A style
	// with Legend text appears in the legend when something uses it.
	Styles map[string]Style
	// Default applies under every class and inline style.
	Default Style
	// Casing, when set, outlines every line hard to see on white
	// (contrast under LowContrast) in this colour; see CasingOf.
	Casing string

	Legend Legend
	// ValueScale is how areas' values are painted and listed in the
	// legend; nil: no area has a value.
	ValueScale *Scale
	// Attribution is the line of credits drawn small at the foot of the
	// drawing (data sources and their licences).
	Attribution string
	Assertions  []Assertion
	Extra       Props
	// Knobs are the style properties set for this scene by its source
	// and by the host (see Properties and Knob); one not set has the
	// style sheet's value (SheetKnobs), else its default.
	Knobs map[string]float64
	// SheetKnobs are the style properties a style sheet sets: under
	// Knobs, over the defaults.
	SheetKnobs map[string]float64
	// GiveOrder is the style property fit.give: the order in which
	// things give way to fit the target (see Fit); nil for the style
	// sheet's (SheetGive), else GiveSteps.
	GiveOrder []GiveStep
	SheetGive []GiveStep

	// StyleSheet is the name of the style sheet the source asks for
	// ([map] style, a DOT graph's style attribute); "" none. Pipelines
	// resolve it (package style); a host's sheet replaces it.
	StyleSheet string
	// Given are the names of Styles the source wrote itself, as
	// opposed to a reader's built-in defaults, and GivenDefault the
	// fields of Default the source set: a style sheet sets only what
	// the source leaves unset (defaults, then the sheet, then the
	// source's own hints).
	Given        map[string]bool
	GivenDefault Style
	// Background is the colour the drawing is printed on ("" the
	// writer's own). Paint.
	Background string
	// Fit is how far fitting to Target has gone, set by the pass that
	// fits (nil: nothing gives); FitReport its outcome, once done.
	Fit       *Fit
	FitReport *FitReport
	// Omitted are edges the drawing leaves out, each with why (see
	// Reduce): layout, routing, labels and the geometric checks never
	// see them; the topology a check reads and the DOT written back
	// keep them, and check notes how many and why.
	Omitted []Omission
	// Routing is who routes the edges after layout, and how (see
	// Routing); zero: the layout engine's routes.
	Routing Routing
	// Figure holds the panels drawn with this scene on one sheet (nil:
	// none): the scene is then the main drawing of a figure, and View
	// is the whole figure.
	Figure *Figure
	// KeepOut are boxes drawn over the canvas that names and the legend
	// keep clear of, as of the attribution: a panel drawn in a free
	// part of the drawing (Figure).
	KeepOut []geom.Rect
	// Core is the drawing's crowded centre, for the centre metrics
	// (check.CentreOf and the centre-* assertions): set by a map
	// pipeline from the enlarged centre, or from the crowded place it
	// found; nil: the checks find the densest core themselves.
	Core *Core
}

// Core is a crowded centre in geographic terms: the circle of Radius
// kilometres round At that a map enlarges (or would enlarge), and the
// enlargement it is drawn with (1: none).
type Core struct {
	At     GeoPos
	Radius float64
	Factor float64
}

// New returns an empty scene.
func New(name string) *Scene {
	return &Scene{Name: name, Styles: map[string]Style{}, Extra: Props{}}
}

// Node is a box, station, shape or point.
type Node struct {
	ID     string
	Shape  Shape
	Label  *Label // drawn inside the shape (centred); nil for none
	XLabel *Label // drawn outside the shape, placed by the label solver
	Class  string
	Style  Style
	// Sheet is the style sheet's layer over Style: what the sheet sets
	// that the source leaves unset (set by package style; zero: none).
	Sheet Style
	Layer string

	// Pos is the centre, Size the width and height of the shape.
	// Positioned says Pos is meaningful (set by a layout or by the source).
	Pos        geom.Point
	Size       geom.Point
	Positioned bool
	// Pinned nodes keep the position they came with ("fixed positions"
	// from the user, Visio or draw.io); layouts must not move them.
	Pinned bool
	// Geo is a geographic position for maps (input to a map layout, not a
	// drawing position).
	Geo *GeoPos
	// Modes are kinds of service at the node that no drawn line stands
	// for ("bus", "ferry"); the "only" assertion counts them with the
	// lines that stop there.
	Modes []string

	// Anchor says the node is not a station but the point a connection
	// starts or ends at (an area's): it is not drawn, named, listed or
	// checked as a station.
	Anchor bool

	Ports []Port
	Extra Props
}

// GeoPos is a WGS84 position.
type GeoPos struct{ Lat, Lon float64 }

// Bounds is the node's box.
func (n *Node) Bounds() geom.Rect { return geom.Centered(n.Pos, n.Size.X, n.Size.Y) }

// Port is a named attachment point on a node. Side is the compass side
// ("" centre); At, when Set, is a position relative to the node box
// (0,0 top-left .. 1,1 bottom-right), as Visio connection points have.
type Port struct {
	Name  string
	Side  Compass
	At    geom.Point
	AtSet bool
}

// Edge joins two nodes.
type Edge struct {
	ID       string
	From, To string // node IDs
	// FromPort and ToPort name a port, optionally with a compass side
	// ("p1", "p1:n", "s").
	FromPort, ToPort string
	// Line is the ID of the Line this edge is a piece of ("" none).
	Line string

	Label     *Label // along the middle of the route
	HeadLabel *Label // near the To end
	TailLabel *Label // near the From end

	Class string
	Style Style
	Sheet Style // the style sheet's layer, as Node.Sheet
	Layer string

	// Route is the drawn path as cubic Bézier control points (start + 3
	// per segment); empty until laid out, then drawn as a straight line.
	Route geom.Bezier
	// HeadEnd and TailEnd, when set, are the tips of the arrowheads where
	// the route stops short of the node to leave room for them (as
	// Graphviz does). Unset, an arrowhead ends at the route's end.
	HeadEnd, TailEnd *geom.Point
	// GeoVia are shaping points the edge is drawn through on its way
	// from From to To, in order: points of the route that are not
	// stations (a ferry's arc round a headland), input to a map layout.
	GeoVia []GeoPos
	Extra  Props
}

// Line is a named route over several nodes: a metro or bus line, a flow,
// a corridor. Its geometry is the route of its edges, so "node on line"
// and "line not via node" mean the same for a DOT edge chain and a map.
type Line struct {
	ID    string
	Label string // legend text; "" keeps it out of the legend
	Class string
	Style Style
	Sheet Style    // the style sheet's layer, as Node.Sheet
	Stops []string // node IDs in order
	// Mode is the kind of service ("rail", "metro", "tram", "ferry",
	// "bus"); free text. Layouts may route by it (a ferry crosses water
	// in a straight line).
	Mode string
	// Context says how a context line is drawn: one shown for
	// orientation beside the network the map is about (a main-line
	// railway on a light-metro map). "corridor": alongside the lines
	// between its stops, passing beside their stations; "badge": not
	// drawn, a badge on its stations' names; "none": an ordinary line;
	// "": the layout decides (a two-stop line whose stops other lines
	// already join is drawn as a corridor).
	Context string
	// Unlisted keeps a drawn line out of the legend on purpose.
	Unlisted bool
	// RouteShape is how the line's routes are drawn: "polyline"
	// (straight runs, rounded corners) or "smooth" (one flowing curve
	// through its stops); "" the drawing's (the style property
	// route-shape, set on a line by a style sheet).
	RouteShape string
	Extra      Props
}

// Group gathers nodes: a cluster, swimlane, hub capsule or region.
type Group struct {
	ID      string
	Kind    string // "cluster", "subgraph" (invisible), "lane", "hub", "region"
	Label   *Label
	Members []string // node IDs directly in this group
	Groups  []string // IDs of groups nested directly inside
	Class   string
	Style   Style
	Sheet   Style // the style sheet's layer, as Node.Sheet
	Layer   string
	// Orient is a hub capsule's direction: "horizontal", "vertical", or
	// "" for the layout to choose.
	Orient string
	// Bounds is the drawn box, once laid out.
	Bounds geom.Rect
	// Body is a box's text under its title (Kind "box"); Items are the
	// lines of it that name things the box contains, for the in:
	// assertion.
	Body  *Label
	Items []string
	Extra Props
}

// Visible reports whether the group is drawn.
func (g *Group) Visible() bool { return g.Kind != "subgraph" }

// Area is a filled region: water, land, a park.
type Area struct {
	ID    string
	Name  string
	Kind  string // "water", "land", …; free text, styles key on it
	Rings []geom.Polygon
	Label *Label
	Class string
	Style Style
	Sheet Style // the style sheet's layer, as Node.Sheet
	Layer string
	// LabelCost is how much a label covering this area costs the solver,
	// per unit of covered fraction; 0 means the solver's default.
	// Negative values attract labels (a water name on water).
	LabelCost float64
	// Part names the area this one is a named part of: a bay of an
	// estuary, a peninsula on its shore. A part may have no rings of its
	// own; then only its name is drawn, near Anchor.
	Part string
	// Anchor, when set, is where the name belongs; the solver places the
	// name near it instead of anywhere inside the area.
	Anchor *geom.Point
	// GeoRings and GeoAnchor are the same in WGS84, input to a map layout,
	// which projects them into Rings and Anchor.
	GeoRings  [][]GeoPos
	GeoAnchor *GeoPos

	// Regions: areas that tile a figure (municipalities, departments,
	// rooms), drawn with a shared border once (see docs/DESIGN.md, "The
	// areas round").

	// Region says the area is one of the figure's regions: its rings
	// join the scene's topology (shared borders are one arc, simplified
	// once), it counts in the layout's extent, and without an anchor its
	// name goes at its pole of inaccessibility.
	Region bool
	// Value, when HasValue, is what the area is painted by (Scene.ValueScale):
	// a value, or a range Value…ValueMax when ValueMax > Value.
	Value, ValueMax float64
	HasValue        bool
	// In is the ID of the group area this area is drawn in: it is then
	// not drawn or named itself; the group stands for it.
	In string
	// Members, on a group area, are its member areas' IDs: its rings are
	// their outline (the arcs only one of them uses).
	Members []string
	// SectorOf, on a sector, is the ID of the area it is a part of: its
	// rings are its cell of the parent (see Sector).
	SectorOf string
	// Arcs, set by the layout for a region area or group, are the
	// topology arcs its drawn rings run along, as page polylines: the
	// borders it draws (check's borders-source reads them).
	Arcs  []geom.Polyline
	Extra Props
}

// Scale says how areas' values are painted and listed.
type Scale struct {
	Title string
	// Steps are the values in order; Labels their legend text (default
	// the value); Colours their fills (paint: default a sheet's
	// scale-colours, else a built-in ramp).
	Steps   []float64
	Labels  []string
	Colours []string
	// None is the legend's text for areas without a value ("" lists
	// none); NoneColour their fill.
	None       string
	NoneColour string
	// SheetColours are the style sheet's scale-colours, used when
	// Colours is empty (paint: set after layout).
	SheetColours []string
}

// Step is the index of value v among the steps (the nearest), -1 when
// there are none.
func (sc *Scale) Step(v float64) int {
	best, bd := -1, math.Inf(1)
	for i, x := range sc.Steps {
		if d := math.Abs(x - v); d < bd {
			best, bd = i, d
		}
	}
	return best
}

// Visible reports whether the area is drawn itself (not inside a group).
func (a *Area) Visible() bool { return a.In == "" }

// Bounds is the bounding box of all rings.
func (a *Area) Bounds() geom.Rect {
	var r geom.Rect
	for _, ring := range a.Rings {
		r = r.Union(ring.Bounds())
	}
	return r
}

// Contains reports whether p is inside the area (even–odd over all rings).
func (a *Area) Contains(p geom.Point) bool {
	in := false
	for _, ring := range a.Rings {
		if ring.Contains(p) {
			in = !in
		}
	}
	return in
}

// Layer is one drawing layer.
type Layer struct {
	Name   string
	Hidden bool
}

// Legend says whether and where the legend is drawn. Its entries are
// generated from the styles and lines in use (see LegendEntries).
type Legend struct {
	Show  bool
	Title string
	// Heading and Subheading are the map's title and subtitle, drawn at
	// the top of the legend box (or alone in its corner when the legend
	// is off).
	Heading, Subheading string
	Corner              Compass // NE, NW, SE or SW; default SE
	// Notes are footnotes, drawn small at the foot of the legend box.
	Notes []string
	// Box is where the legend is drawn, set by label.Solve; Columns
	// and ColumnWidth are how its entries are set (column-major), set
	// with it.
	Box         geom.Rect
	Columns     int
	ColumnWidth float64
	// Wrapped are the entries' texts broken over lines, by entry, when
	// a legend in one column would be wider than its canvas (a long
	// entry on a narrow map); nil: each on one line. Set with Box.
	Wrapped [][]string
	// Style paints the legend box: Fill its background, Stroke its
	// frame, FontColor its text (zero: white, grey, black). Paint.
	Style Style
	// Rows are the entries as the legend was measured (frozen by the
	// label solver), so that paint applied after layout, which could
	// draw two lines alike, never changes what the legend lists or how
	// large it is; nil until measured.
	Rows []LegendEntry
}

// Assertion is a claim written in the source and checked whenever the
// scene is drawn: "on:red:Rossio", "not-via:red:Rossio", "exists:Cacilhas",
// "connects:hub_baixa". Kind is the part before the first colon.
type Assertion struct {
	Kind   string
	Args   []string
	Source string // the text as written
	// Origin says who made it: OriginSheet for a style sheet's
	// ([style.asserts]), "" or OriginSpec for the source's own.
	Origin string
}

// Where an assertion comes from (Assertion.Origin, check.Outcome.Origin).
const (
	OriginSpec  = "spec"  // the source's own (a map's assert, a DOT graph's)
	OriginSheet = "sheet" // the style sheet's [style.asserts]
	OriginHost  = "host"  // the host's extra assertions (inqwire.Options.Assert)
)

// ParseAssertion splits "kind:arg:arg" into an Assertion. Spaces around
// parts are trimmed.
func ParseAssertion(s string) Assertion {
	s = strings.TrimSpace(s)
	parts := strings.Split(s, ":")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return Assertion{Kind: parts[0], Args: parts[1:], Source: s}
}

// ParseAssertions reads a list separated by semicolons or newlines.
func ParseAssertions(s string) []Assertion {
	var out []Assertion
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '\n' }) {
		if strings.TrimSpace(part) != "" {
			out = append(out, ParseAssertion(part))
		}
	}
	return out
}

// GivenShape is the Extra key a reader sets on a node whose source
// names its shape, which a style sheet's shape then leaves alone.
const GivenShape = "inqwire:shape-given"

// Props keeps what a format says that the model has no field for, keyed
// "format:name" (e.g. "dot:penwidth"), so writers can give it back.
type Props map[string]string

// Keys returns the keys in sorted order.
func (p Props) Keys() []string {
	keys := make([]string, 0, len(p))
	for k := range p {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Node returns the node with the given ID, or nil.
func (s *Scene) Node(id string) *Node {
	for _, n := range s.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// Edge returns the edge with the given ID, or nil.
func (s *Scene) Edge(id string) *Edge {
	for _, e := range s.Edges {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// Line returns the line with the given ID, or nil.
func (s *Scene) Line(id string) *Line {
	for _, l := range s.Lines {
		if l.ID == id {
			return l
		}
	}
	return nil
}

// Group returns the group with the given ID, or nil.
func (s *Scene) Group(id string) *Group {
	for _, g := range s.Groups {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// Area returns the area with the given ID or name, or nil.
func (s *Scene) Area(id string) *Area {
	for _, a := range s.Areas {
		if a.ID == id || a.Name == id {
			return a
		}
	}
	return nil
}

// AllMembers returns the node IDs in g and in every group nested in it,
// without duplicates, in first-seen order.
func (s *Scene) AllMembers(g *Group) []string {
	seen := map[string]bool{}
	var out []string
	var walk func(g *Group, depth int)
	walk = func(g *Group, depth int) {
		if depth > len(s.Groups) {
			return // a cycle in bad input
		}
		for _, m := range g.Members {
			if !seen[m] {
				seen[m] = true
				out = append(out, m)
			}
		}
		for _, id := range g.Groups {
			if c := s.Group(id); c != nil {
				walk(c, depth+1)
			}
		}
	}
	walk(g, 0)
	return out
}

// LineEdges returns the edges of a line, in scene order.
func (s *Scene) LineEdges(id string) []*Edge {
	var out []*Edge
	for _, e := range s.Edges {
		if e.Line == id {
			out = append(out, e)
		}
	}
	return out
}

// EdgePath is the edge's drawn path as a polyline: its flattened Route,
// or, when it has none, a straight line between the node centres cut
// back to where it leaves each node's box.
func (s *Scene) EdgePath(e *Edge) geom.Polyline {
	if len(e.Route) > 0 {
		return e.Route.Flatten(8)
	}
	a, b := s.Node(e.From), s.Node(e.To)
	if a == nil || b == nil || !a.Positioned || !b.Positioned {
		return nil
	}
	return geom.Polyline{exitPoint(a, b.Pos), exitPoint(b, a.Pos)}
}

// exitPoint is where the line from n's centre towards q leaves n's box.
func exitPoint(n *Node, q geom.Point) geom.Point {
	d := q.Sub(n.Pos)
	if d.Len() == 0 {
		return n.Pos
	}
	t := math.Inf(1)
	if d.X != 0 {
		t = math.Min(t, n.Size.X/2/math.Abs(d.X))
	}
	if d.Y != 0 {
		t = math.Min(t, n.Size.Y/2/math.Abs(d.Y))
	}
	return n.Pos.Add(d.Scale(math.Min(t, 1)))
}

// Laidout reports whether every node has a position.
func (s *Scene) Laidout() bool {
	for _, n := range s.Nodes {
		if !n.Positioned {
			return false
		}
	}
	return true
}

// View is the part of the canvas that prints, in canvas points: the
// canvas when it is fixed, else everything drawn and the canvas with
// the margin round it (style property fit.margin, in printed points,
// so fit.margin / Scale canvas points). An SVG writer shows View; a
// fit counts it against the target.
func (s *Scene) View() geom.Rect {
	if s.Figure != nil {
		return s.Figure.Canvas
	}
	if s.CanvasFixed {
		return s.Canvas
	}
	v := s.Bounds().Union(s.Canvas)
	if m := s.Knob(KnobMargin); m > 0 {
		v = v.Inset(-float64(m / s.scale()))
	}
	return v
}

// PrintSize is the drawing's size as printed, in points: View scaled
// by Scale, the margin included.
func (s *Scene) PrintSize() (w, h float64) {
	v := s.View()
	return float64(v.W() * s.scale()), float64(v.H() * s.scale())
}

// scale is Scale, 1 when unset.
func (s *Scene) scale() float64 {
	if s.Scale > 0 {
		return s.Scale
	}
	return 1
}

// Bounds is the box holding every positioned node, edge route, group,
// area and placed label.
func (s *Scene) Bounds() geom.Rect {
	var r geom.Rect
	for _, n := range s.Nodes {
		if n.Positioned {
			r = r.Union(n.Bounds())
		}
	}
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 0 {
			r = r.Union(p.Bounds())
		}
	}
	for _, g := range s.Groups {
		if g.Visible() && !g.Bounds.Empty() {
			r = r.Union(g.Bounds)
		}
	}
	for _, a := range s.Areas {
		r = r.Union(a.Bounds())
	}
	for _, l := range s.Labels() {
		if l.Label.Placed {
			r = r.Union(l.Label.Box)
		}
	}
	if !s.Legend.Box.Empty() {
		r = r.Union(s.Legend.Box)
	}
	return r
}

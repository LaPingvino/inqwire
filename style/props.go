package style

import (
	"fmt"
	"sort"
	"strings"

	"github.com/LaPingvino/inqwire/scene"
)

// Kind says when a property is read: layout-shaping properties before
// and during layout, paint properties only once every position is
// fixed. A paint property never moves anything; the paint test
// (paint_test.go) holds that for every fixture and every paint
// property in Props.
type Kind int

// Kinds of property.
const (
	Layout Kind = iota // read before and during layout: may move things
	Paint              // read after layout: colours, dashes, halos
)

func (k Kind) String() string {
	if k == Paint {
		return "paint"
	}
	return "layout"
}

// Type is the kind of value a property takes.
type Type string

// Value types.
const (
	TColour  Type = "colour"  // a CSS colour, or "none"
	TLength  Type = "length"  // points (a number, "4pt"), or "1.2em" of the ordinary type
	TNumber  Type = "number"  // a plain number
	TBool    Type = "bool"    // true or false
	TEnum    Type = "enum"    // one of Prop.Values
	TSides   Type = "sides"   // a list of compass sides
	TLengths Type = "lengths" // a list of lengths (a dash pattern)
	TString  Type = "string"  // free text
	TColours Type = "colours" // a list of CSS colours
)

// Element types a selector names. Map kinds are classes of these: a
// station is a node of class station, a hub a group of class hub, a
// ferry a line of class ferry, water an area of class water.
const (
	EDrawing = "drawing" // the drawing as a whole: its defaults and layout
	ENode    = "node"
	EEdge    = "edge"
	ELine    = "line"
	EGroup   = "group"
	EArea    = "area"
	ELegend  = "legend"
)

// Types are the element types, in the order the docs list them.
var Types = []string{EDrawing, ENode, EEdge, ELine, EGroup, EArea, ELegend}

// Prop is a style property a sheet may set.
type Prop struct {
	Name    string
	Aliases []string
	Kind    Kind
	Type    Type
	Values  []string // TEnum: the values built; others are refused
	On      []string // element types it applies to
	Doc     string
}

var textOwners = []string{EDrawing, ENode, EEdge, ELine, EGroup, EArea}

// Props are the properties a sheet's rules may set, besides every
// style property of scene.Properties (layout-shaping, on the drawing).
var Props = []Prop{
	// Paint.
	{Name: "colour", Aliases: []string{"color", "stroke"}, Kind: Paint, Type: TColour, On: []string{ENode, EEdge, ELine, EGroup, EArea, ELegend},
		Doc: "the colour of lines and outlines (a legend's frame)"},
	{Name: "fill", Kind: Paint, Type: TColour, On: []string{ENode, EGroup, EArea, ELegend}, Doc: "the colour inside shapes (a legend's background)"},
	{Name: "text-colour", Aliases: []string{"text-color"}, Kind: Paint, Type: TColour, On: append(append([]string{}, textOwners...), ELegend), Doc: "the colour of text"},
	{Name: "dash", Kind: Paint, Type: TLengths, On: []string{ENode, EEdge, ELine, EGroup, EArea}, Doc: "a dash pattern, e.g. [5, 3]; [] solid"},
	{Name: "casing", Kind: Paint, Type: TColour, On: []string{EDrawing, EEdge, ELine},
		Doc: "an outline round a line in this colour, \"none\" for none; on the drawing, \"auto\" or a colour cases every line too light to see on white"},
	{Name: "outline-width", Kind: Paint, Type: TLength, On: []string{ENode, EGroup, EArea}, Doc: "the width of a shape's outline (a station's ring)"},
	{Name: "halo", Kind: Paint, Type: TColour, On: textOwners, Doc: "the colour of the outline under text that keeps it readable across lines, \"none\" for none"},
	{Name: "halo-width", Kind: Paint, Type: TNumber, On: textOwners,
		Doc: "the halo's width as a share of the type size; paint only: if a halo needs room, give names room with the label.* properties"},
	{Name: "scale-colours", Kind: Paint, Type: TColours, On: []string{ELegend},
		Doc: "the colours of a value scale's steps, in order (a map's [scale] colours win); default a sequential ramp"},
	{Name: "background", Kind: Paint, Type: TColour, On: []string{EDrawing}, Doc: "the colour the drawing is printed on"},

	// Layout-shaping.
	{Name: "line-width", Aliases: []string{"width"}, Kind: Layout, Type: TLength, On: []string{EEdge, ELine},
		Doc: "the width of a line or edge: layout-shaping, since lines side by side take their widths' room, stations widen to cover them and names keep clear of them"},
	{Name: "font-family", Kind: Layout, Type: TString, On: textOwners, Doc: "a CSS family list; measured as the widest family it may resolve to"},
	{Name: "font-size", Kind: Layout, Type: TLength, On: textOwners,
		Doc: "the type size; on the drawing the type as written (a drawing fitted to a size takes its class's, size.CLASS.font), elsewhere best in em"},
	{Name: "bold", Kind: Layout, Type: TBool, On: textOwners, Doc: "bold type (wider: layout-shaping)"},
	{Name: "italic", Kind: Layout, Type: TBool, On: textOwners, Doc: "italic type"},
	{Name: "marker", Kind: Layout, Type: TEnum, Values: []string{"circle", "dot", "tick", "box", "none"}, On: []string{ENode},
		Doc: "a station's marker: circle (a ring), dot (filled), tick (a short bar on the side of its name), box, none"},
	{Name: "marker-size", Kind: Layout, Type: TLength, On: []string{ENode}, Doc: "a marker's diameter (a tick's length past the lines)"},
	{Name: "shape", Kind: Layout, Type: TEnum, Values: []string{"box", "roundbox", "ellipse", "circle", "doublecircle", "point", "diamond", "capsule", "plain"}, On: []string{ENode},
		Doc: "a diagram node's shape"},
	{Name: "label-side", Kind: Layout, Type: TSides, On: []string{ENode, EGroup}, Doc: "the sides a name prefers, in order, e.g. [\"e\", \"w\"]"},
	{Name: "arrow", Kind: Layout, Type: TEnum, Values: []string{"normal", "open", "dot", "none"}, On: []string{EEdge},
		Doc: "an edge's arrowhead in a directed graph (Graphviz shortens edges by it: layout-shaping)"},
	{Name: "angles", Kind: Layout, Type: TEnum, Values: []string{"octilinear", "orthogonal", "hexalinear", "any"}, On: []string{EDrawing},
		Doc: "the directions lines take: octilinear (multiples of 45°, a schematic map), orthogonal (horizontal and vertical), hexalinear (horizontal and at 60° to it), any (a map's geography, straight from stop to stop)"},
	{Name: "route-shape", Kind: Layout, Type: TEnum, Values: []string{"polyline", "smooth"}, On: []string{EDrawing, ELine},
		Doc: "polyline: straight runs with rounded corners; smooth: lines that flow (on a schematic layout the track with every corner rounded as far as its runs allow, on a geographic one a curve a link through the stops); on a line, over the drawing's"},
	{Name: "corner-radius", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "the radius a line's corners are rounded to; 0 sharp"},
	{Name: "line-gap", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "the gap between lines drawn side by side"},
	{Name: "grid", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "a schematic map's grid step"},
	{Name: "margin", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "the room a map keeps free round its stations"},
	{Name: "label-rule", Kind: Layout, Type: TEnum, Values: []string{"horizontal", "along"}, On: []string{EDrawing},
		Doc: "how names lie: horizontal (every name), along (the names of edges, rivers and other long features turned to follow them; label.along = 2). Unset: a feature's name is turned only where no straight place on it fits (label.along = 1)"},
	{Name: "rank-direction", Kind: Layout, Type: TEnum, Values: []string{"TB", "LR", "BT", "RL"}, On: []string{EDrawing}, Doc: "a DOT diagram's rank direction (rankdir)"},
	{Name: "node-spacing", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "a DOT diagram's room between nodes of a rank (nodesep)"},
	{Name: "rank-spacing", Kind: Layout, Type: TLength, On: []string{EDrawing}, Doc: "a DOT diagram's room between ranks (ranksep)"},
	{Name: "edge-routing", Kind: Layout, Type: TEnum, Values: []string{"spline", "polyline", "straight", "orthogonal"}, On: []string{EDrawing},
		Doc: "how a DOT diagram's edges run: curves, straight segments through the channels between nodes, straight lines (Graphviz only), or horizontal and vertical runs (InqWire's router)"},
	{Name: "edge-router", Kind: Layout, Type: TEnum, Values: []string{"graphviz", "inqwire", "repair"}, On: []string{EDrawing},
		Doc: "who routes a DOT diagram's edges once its nodes are placed: Graphviz; InqWire's router (around node boxes and group titles, ports spread, crossings kept down); or Graphviz with only the edges through a node or a title rerouted by InqWire"},
	{Name: "reduce", Kind: Layout, Type: TEnum, Values: []string{"never", "needed", "always"}, On: []string{EDrawing},
		Doc: "the edges of a directed diagram that a longer path implies (A→C beside A→B→C): never left out; left out when needed (the type prints under the size class's size every other way; graph.reduce = 1, the default); or always (a dependency graph, where what leads to what is the point). Edges left out are noted (edges_omitted)"},
	{Name: "edge-bundle", Kind: Layout, Type: TBool, On: []string{EDrawing},
		Doc: "InqWire's router: edges with a common source or target share a port and a trunk, splitting as late as they can"},
}

// prop finds a property by name or alias; a scene.Properties name is
// a layout-shaping number on the drawing.
func prop(name string) (Prop, bool) {
	for _, p := range Props {
		if p.Name == name {
			return p, true
		}
		for _, a := range p.Aliases {
			if a == name {
				return p, true
			}
		}
	}
	for _, k := range scene.Properties {
		if k.Name == name {
			return Prop{Name: k.Name, Kind: Layout, Type: TNumber, On: []string{EDrawing}, Doc: k.Doc}, true
		}
	}
	return Prop{}, false
}

// PaintProps are the names of every paint property: the list the paint
// test walks, so a new paint property is tested without being listed.
func PaintProps() []string {
	var out []string
	for _, p := range Props {
		if p.Kind == Paint {
			out = append(out, p.Name)
		}
	}
	sort.Strings(out)
	return out
}

// Table lists every property as name, kind, types it applies to, and
// doc, for the docs and `inqwire styles`.
func Table() []Prop {
	out := append([]Prop(nil), Props...)
	for _, k := range scene.Properties {
		out = append(out, Prop{Name: k.Name, Kind: Layout, Type: TNumber, On: []string{EDrawing}, Doc: fmt.Sprintf("%s (default %g)", k.Doc, k.Default)})
	}
	return out
}

func applies(p Prop, typ string) bool {
	for _, t := range p.On {
		if t == typ {
			return true
		}
	}
	return false
}

func quoteList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = fmt.Sprintf("%q", x)
	}
	return strings.Join(q, ", ")
}

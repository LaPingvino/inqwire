package scene

import (
	"strings"

	"github.com/LaPingvino/inqwire/geom"
)

// Label is a piece of text attached to an element.
type Label struct {
	Text string // lines separated by "\n"
	Hint LabelHint
	// Wrap is the text as drawn when the solver broke it over more lines
	// than Text has (a long name on two lines); "" draws Text. Size,
	// Ascent and LineHeight describe the drawn text.
	Wrap string
	// Sub is a second, smaller line under the text (a map's sublabel:
	// "ferry · MTS only" under "Cacilhas"), drawn lighter and a little
	// apart so that it reads as a note on the name, never as part of it.
	Sub string
	// Badges are small coloured tags in a row under the text: lines a
	// map mentions at a station without drawing them (a context line
	// drawn as badges).
	Badges []Badge

	// Set by measurement (label.Measure): the text block's size, the
	// first line's ascent and the distance between baselines.
	Size       geom.Point
	Ascent     float64
	LineHeight float64
	// SubTop is the distance from the box's top to the sublabel's
	// baseline, SubSize its font size; zero without a sublabel.
	SubTop, SubSize float64
	// BadgeTop is the distance from the box's top to the top of the badge
	// row, BadgeSize the badges' font size; zero without badges.
	BadgeTop, BadgeSize float64
	BadgeWidths         []float64 // each badge's width

	// Importance says which labels give way when not all fit: only a
	// label below Major may be left out, a Minor one first (see
	// Importance).
	Importance Importance
	// NoLeader keeps the label by its owner: the solver never sets it
	// off on a leader line (a terminus's name an assertion holds by
	// its station, which giving way may bring back where a leader
	// would fail the assertion).
	NoLeader bool

	// Set by placement (the solver, or centring for inside labels).
	// Box is the box the label takes on the page; for a turned label
	// (Angle not 0) the bounding box of its turned text.
	Box geom.Rect
	// Angle is how far the text is turned about Box's centre, in
	// degrees clockwise on the page (as SVG's rotate), a multiple of
	// label.AlongStep; 0 horizontal. Set by the solver for a name set
	// along its feature. Layout: the label takes its room turned.
	Angle  float64
	Dir    Compass // side of the anchor the label sits on; C for centred
	Placed bool
	// Pill draws the label on a rounded box sized to its text, in its
	// stroke colour, the text white: a connection's label.
	Pill bool
	// Dropped says the solver left the label out for want of room (it
	// is not drawn; the check label_dropped lists it). Placed is false.
	Dropped bool
	// Leader, when set, is a thin line from the anchor's edge to the
	// label: the label sits further off than a name normally may, where
	// there was room (a callout).
	Leader geom.Polyline
}

// Badge is a tag under a label: text on a filled pill.
type Badge struct {
	Text   string
	Colour string // fill; the text is white
}

// Lines splits the text into lines.
func (l *Label) Lines() []string { return strings.Split(l.Text, "\n") }

// DrawLines are the lines as drawn: Wrap's when the solver broke the
// text, else Text's.
func (l *Label) DrawLines() []string {
	if l.Wrap != "" {
		return strings.Split(l.Wrap, "\n")
	}
	return l.Lines()
}

// LabelHint is what the source says about where a label should go. Hints
// guide the solver; they never pin a label (hand-placed offsets become
// hints, not fixed positions).
type LabelHint struct {
	Dir Compass // preferred side of the anchor
	// Prefer, when set, is the order of sides to try, best first; it
	// replaces the solver's own order (Dir, if also set, goes first).
	Prefer []Compass
	// Offset is a preferred position of the label centre relative to the
	// anchor centre (Graphviz's lp/xlp, a hand-placed offset).
	Offset    geom.Point
	HasOffset bool
}

// LabelKind says what a label belongs to and so how it is placed.
type LabelKind int

// Label kinds.
const (
	NodeInside   LabelKind = iota // centred in its node; an obstacle, never moved
	NodeOutside                   // beside its node; placed by the solver
	EdgeMiddle                    // along its edge; placed by the solver
	EdgeHead                      // near the To end; placed by the solver
	EdgeTail                      // near the From end; placed by the solver
	GroupTitle                    // inside the top of its group box; fixed
	AreaName                      // inside its area, or near its anchor; placed by the solver
	GroupOutside                  // beside a hub capsule; placed by the solver
	GroupBody                     // a box's body text, under its title; fixed
)

// Movable reports whether the solver places labels of this kind.
func (k LabelKind) Movable() bool {
	return k != NodeInside && k != GroupTitle && k != GroupBody
}

// Beside reports whether the label sits beside a box (a node or a hub
// capsule) and so is placed like a station name.
func (k LabelKind) Beside() bool { return k == NodeOutside || k == GroupOutside }

// LabelRef is a label with what it belongs to.
type LabelRef struct {
	Label *Label
	Kind  LabelKind
	Node  *Node
	Edge  *Edge
	Group *Group
	Area  *Area
	// Style is the resolved style of the owner (font, colour).
	Style Style
	Layer string
}

// Owner is "node X", "edge X", "group X" or "area X".
func (r LabelRef) Owner() string {
	switch {
	case r.Node != nil:
		return "node " + r.Node.ID
	case r.Edge != nil:
		return "edge " + r.Edge.ID
	case r.Group != nil:
		return "group " + r.Group.ID
	case r.Area != nil:
		return "area " + r.Area.ID
	}
	return ""
}

// Name is how the label is called in reports: its first line of text,
// or the owner's ID when it has none.
func (r LabelRef) Name() string {
	if t := strings.TrimSpace(r.Label.Lines()[0]); t != "" {
		return t
	}
	switch {
	case r.Node != nil:
		return r.Node.ID
	case r.Edge != nil:
		return r.Edge.ID
	case r.Group != nil:
		return r.Group.ID
	case r.Area != nil:
		return r.Area.ID
	}
	return "?"
}

// Labels lists every non-empty label in a fixed order: nodes, edges,
// groups, areas, each in scene order.
func (s *Scene) Labels() []LabelRef {
	var out []LabelRef
	floor := s.TypeFloor()
	add := func(r LabelRef) {
		if r.Label != nil && r.Label.Text != "" {
			if floor > 0 && r.Style.FontSize > 0 && r.Style.FontSize < floor {
				r.Style.FontSize = floor
			}
			out = append(out, r)
		}
	}
	for _, n := range s.Nodes {
		st := s.NodeStyle(n)
		add(LabelRef{Label: n.Label, Kind: NodeInside, Node: n, Style: st, Layer: n.Layer})
		add(LabelRef{Label: n.XLabel, Kind: NodeOutside, Node: n, Style: st, Layer: n.Layer})
	}
	for _, e := range s.Edges {
		st := s.EdgeStyle(e)
		add(LabelRef{Label: e.Label, Kind: EdgeMiddle, Edge: e, Style: st, Layer: e.Layer})
		add(LabelRef{Label: e.HeadLabel, Kind: EdgeHead, Edge: e, Style: st, Layer: e.Layer})
		add(LabelRef{Label: e.TailLabel, Kind: EdgeTail, Edge: e, Style: st, Layer: e.Layer})
	}
	for _, g := range s.Groups {
		if g.Visible() {
			k := GroupTitle
			if g.Kind == "hub" {
				k = GroupOutside
			}
			st := s.GroupStyle(g)
			add(LabelRef{Label: g.Label, Kind: k, Group: g, Style: st, Layer: g.Layer})
			body := st
			body.Bold, body.FontSize = false, s.Default.FontSize
			add(LabelRef{Label: g.Body, Kind: GroupBody, Group: g, Style: body, Layer: g.Layer})
		}
	}
	for _, a := range s.Areas {
		if !a.Visible() {
			continue // named as its group
		}
		add(LabelRef{Label: a.Label, Kind: AreaName, Area: a, Style: s.AreaStyle(a), Layer: a.Layer})
	}
	return out
}

// AnchorBox is the box a label beside something is placed around: its
// node's box, or its hub capsule's. Empty for other kinds.
func (r LabelRef) AnchorBox() geom.Rect {
	switch {
	case r.Kind == NodeOutside && r.Node != nil:
		return r.Node.Bounds()
	case r.Kind == GroupOutside && r.Group != nil:
		return r.Group.Bounds
	}
	return geom.Rect{}
}

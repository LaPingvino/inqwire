package scene

import (
	"strings"

	"github.com/LaPingvino/inqwire/geom"
)

// Label is a piece of text attached to an element.
type Label struct {
	Text string // lines separated by "\n"
	Hint LabelHint

	// Set by measurement (label.Measure): the text block's size, the
	// first line's ascent and the distance between baselines.
	Size       geom.Point
	Ascent     float64
	LineHeight float64

	// Set by placement (the solver, or centring for inside labels).
	Box    geom.Rect
	Dir    Compass // side of the anchor the label sits on; C for centred
	Placed bool
}

// Lines splits the text into lines.
func (l *Label) Lines() []string { return strings.Split(l.Text, "\n") }

// LabelHint is what the source says about where a label should go. Hints
// guide the solver; they never pin a label (hand-placed offsets become
// hints, not fixed positions).
type LabelHint struct {
	Dir Compass // preferred side of the anchor
	// Offset is a preferred position of the label centre relative to the
	// anchor centre (Graphviz's lp/xlp, a hand-placed offset).
	Offset    geom.Point
	HasOffset bool
}

// LabelKind says what a label belongs to and so how it is placed.
type LabelKind int

// Label kinds.
const (
	NodeInside  LabelKind = iota // centred in its node; an obstacle, never moved
	NodeOutside                  // beside its node; placed by the solver
	EdgeMiddle                   // along its edge; placed by the solver
	EdgeHead                     // near the To end; placed by the solver
	EdgeTail                     // near the From end; placed by the solver
	GroupTitle                   // inside the top of its group box; fixed
	AreaName                     // inside its area; fixed at the area's centre for now
)

// Movable reports whether the solver places labels of this kind.
func (k LabelKind) Movable() bool {
	return k == NodeOutside || k == EdgeMiddle || k == EdgeHead || k == EdgeTail
}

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
	add := func(r LabelRef) {
		if r.Label != nil && r.Label.Text != "" {
			out = append(out, r)
		}
	}
	for _, n := range s.Nodes {
		st := s.Resolve(n.Class, n.Style)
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
			add(LabelRef{Label: g.Label, Kind: GroupTitle, Group: g, Style: s.Resolve(g.Class, g.Style), Layer: g.Layer})
		}
	}
	for _, a := range s.Areas {
		add(LabelRef{Label: a.Label, Kind: AreaName, Area: a, Style: s.Resolve(a.Class, a.Style), Layer: a.Layer})
	}
	return out
}

package inqwire

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Format is the language of a spec.
type Format string

// Formats Draw reads.
const (
	Map Format = "map" // the map language (TOML), docs/MAPS.md
	DOT Format = "dot" // Graphviz DOT, through a DOTEngine
)

// DOTEngine reads and lays out DOT for Draw. Package gv provides one
// (gv.Engine) that runs Graphviz compiled to WebAssembly; it is an
// interface so that a host that wants no Graphviz links none: Draw then
// reads maps only.
type DOTEngine interface {
	// Parse reads DOT source into a scene, not laid out.
	Parse(ctx context.Context, src []byte) (*scene.Scene, error)
	// Layout positions the scene's nodes, edges and groups, measuring
	// labels with m.
	Layout(ctx context.Context, s *scene.Scene, m text.Measurer) error
}

// Options tune Draw. The zero value draws a map as its source says.
type Options struct {
	// Format of the source; "" is Map, unless the source starts like a
	// DOT graph ("digraph", "graph" or "strict", after comments).
	Format Format
	// Measurer measures text; nil for InqWire's own font metrics
	// (text.Default). A host that prints with its own fonts passes a
	// Measurer over them, so that labels measure as they print.
	Measurer text.Measurer
	// Target is the frame the drawing must fit: width and height in
	// points and a size class. A map is laid out at that size with the
	// class's type size, and names that find no room may give way (they
	// are reported); a DOT diagram is laid out by Graphviz and scaled
	// into it (Result.Size.Scale), with a warning when its text then
	// prints too small. Zero: the size the source says.
	Target scene.Target
	// DOT reads DOT sources; nil: DOT is an error.
	DOT DOTEngine
	// Solve tunes the label solver.
	Solve label.Options
	// Knobs set style properties (scene.Properties: size classes, the
	// label ladder's costs, legend columns, ...) by name; one not set
	// keeps its default. The house-style layer to come sets the same
	// properties.
	Knobs map[string]float64
	// Give is the order in which things give way to fit Target
	// (scene.Fit, docs/STYLES.md); nil for the source's or the default
	// (minor-labels, detail, spacing, type), empty for nothing.
	Give []scene.GiveStep
	// Assert are extra assertions (the assertion language of docs/
	// MAPS.md) checked on the drawing as if the source had them: a
	// host's own tests. Their outcomes follow the source's in
	// Result.Assertions; their failures are in Result.Problems.
	Assert []string
}

// ErrNoDOT is returned for a DOT source when Options.DOT is nil.
var ErrNoDOT = errors.New("inqwire: DOT needs a DOTEngine (gv.Engine) in Options.DOT")

// Draw reads a spec and runs the whole pipeline: read, lay out, place
// labels, check. It reads no files and writes none: fonts come through
// the Measurer, the source as bytes. The error is for a source that
// cannot be read at all (bad TOML, an unknown key, DOT that does not
// parse); everything else is a problem in the result.
func Draw(ctx context.Context, src []byte, opt Options) (*Result, error) {
	if err := scene.CheckKnobs(opt.Knobs); err != nil {
		return nil, fmt.Errorf("inqwire: %w", err)
	}
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	var (
		s   *scene.Scene
		res label.Result
		ps  []check.Problem
		co  check.Options
	)
	switch f {
	case Map:
		d, err := maplang.Draw(src, maplang.Options{Measurer: opt.Measurer, Solve: opt.Solve, Target: opt.Target, Knobs: opt.Knobs, Give: opt.Give})
		if err != nil {
			return nil, err
		}
		s, res, ps = d.Scene, d.Solve, d.Problems
		if s.Scale == 0 {
			s.Scale = 1
		}
	case DOT:
		if opt.DOT == nil {
			return nil, ErrNoDOT
		}
		var err error
		if s, err = opt.DOT.Parse(ctx, src); err != nil {
			return nil, err
		}
		if len(opt.Knobs) > 0 {
			s.Knobs = map[string]float64{}
			for n, v := range opt.Knobs {
				s.Knobs[n] = v
			}
		}
		if err := opt.DOT.Layout(ctx, s, opt.Measurer); err != nil {
			return nil, err
		}
		if !opt.Target.IsZero() {
			t, _ := s.ResolveTarget(opt.Target)
			t.Height = opt.Target.Height
			s.Target = t
		}
		if opt.Give != nil {
			s.GiveOrder = opt.Give
		}
		res = fitDOT(s, opt)
	default:
		return nil, fmt.Errorf("inqwire: unknown format %q (map or dot)", f)
	}
	co = check.Options{Unplaced: res.Unplaced, Moved: res.Moved, Displaced: res.Displaced, Dropped: res.Dropped}
	var outcomes []check.Outcome
	if f == DOT {
		ps, outcomes = check.Evaluate(s, co)
		ps = append(ps, check.FitProblems(s.FitReport, len(res.Unplaced))...)
		check.Sort(ps)
	} else {
		// maplang.Draw has checked; its problems include the reader's.
		outcomes = check.Assert(s, co, sources(s.Assertions)...)
	}
	r := build(f, s, res, ps, outcomes)
	r.check = co
	if len(opt.Assert) > 0 {
		extra := r.Assert(opt.Assert...)
		r.Assertions = append(r.Assertions, extra...)
		for _, o := range extra {
			r.Problems = append(r.Problems, o.Problems...)
		}
	}
	return r, nil
}

// fitDOT labels a DOT diagram and, with a target, fits it: Graphviz
// has laid it out and it is scaled into the target, so of the give
// steps only minor-labels applies (spacing and type are Graphviz's);
// the FitReport says so by what it gave.
func fitDOT(s *scene.Scene, opt Options) label.Result {
	res := label.Solve(s, opt.Measurer, opt.Solve)
	s.Scale = 1
	if s.Target.IsZero() {
		return res
	}
	var gave []scene.GiveStep
	for _, g := range s.Give() {
		if g == scene.GiveMinorLabels && len(res.Unplaced) > 0 {
			s.Fit = &scene.Fit{Labels: true}
			res = label.Solve(s, opt.Measurer, opt.Solve)
			gave = append(gave, g)
		}
	}
	b := s.Bounds()
	s.Scale = s.Target.Fit(b.W(), b.H())
	_, spec := s.ResolveTarget(s.Target)
	r := &scene.FitReport{Class: s.Target.Class, Width: b.W() * s.Scale, Height: b.H() * s.Scale, Scale: s.Scale,
		Font: label.FontOf(s.Default).Size * s.Scale, MinType: s.MinType(spec), Gave: gave}
	// Scaled into the target, the type may print under the floor: then
	// it does not fit, whatever the names.
	r.Fits = len(res.Unplaced) == 0 && r.Font >= r.MinType-1e-9
	for _, u := range res.Dropped {
		r.Dropped = append(r.Dropped, u.Name)
	}
	s.FitReport = r
	return res
}

func sources(as []scene.Assertion) []string {
	out := make([]string, len(as))
	for i, a := range as {
		out[i] = a.Source
	}
	return out
}

// sniff tells DOT from a map by the first word after comments.
func sniff(src []byte) Format {
	for _, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
			continue
		}
		w := strings.ToLower(strings.Fields(t)[0])
		if w == "digraph" || w == "graph" || w == "strict" || strings.HasPrefix(w, "digraph{") || strings.HasPrefix(w, "graph{") {
			return DOT
		}
		return Map
	}
	return Map
}

// Result is a drawing and everything a host may want to know or test
// about it, in the scene model's general terms: nodes, edges, groups,
// lines, areas, labels, the legend. A map's stations are nodes, its
// lines lines, its water and land areas, its hubs and boxes groups.
// The types are plain data, stable for tests: IDs are the source's,
// names the drawn text, positions and boxes in canvas points (y down).
type Result struct {
	Format Format
	// Scene is the laid-out, labelled scene, for a renderer: package
	// svg draws it, a host may walk it to draw it itself.
	Scene *scene.Scene
	// Problems are every check's findings with stable codes
	// (check.Codes), sorted by code, subject, message.
	Problems []check.Problem
	// Assertions are the outcomes of the source's assertions, then of
	// Options.Assert, in order.
	Assertions []check.Outcome
	Size       Size
	// Fit is how the drawing was fitted to Options.Target, success
	// included: size class, scale, type size, the give steps taken and
	// every name left out; nil without a target.
	Fit   *scene.FitReport
	Nodes []Node
	Edges      []Edge
	Groups     []Group
	Lines      []Line
	Areas      []Area
	// Labels are every label: names beside nodes and hubs, text inside
	// nodes, edge labels, area names, group titles.
	Labels []Label
	Legend []LegendEntry

	check check.Options
}

// Size is the size the drawing was made at.
type Size struct {
	// Class is the size class drawn for; "" when no target was given.
	Class scene.SizeClass
	// Width and Height are the canvas in points.
	Width, Height float64
	// Scale is how much the canvas is scaled to print: 1 for a map
	// drawn at its target size, less for a diagram fitted into one.
	Scale float64
	// Font is the ordinary label size as printed, in points.
	Font float64
}

// Node is a node of the scene: a station, a box, a state.
type Node struct {
	ID    string
	Name  string // the text beside it or in it
	Class string // its classes ("station interchange", a DOT class)
	Shape string
	Pos   geom.Point
	Box   geom.Rect
	// Lines are the IDs of the lines that stop at it, in scene order.
	Lines []string
	// Groups are the IDs of the groups it is a member of.
	Groups []string
	// Label is its name beside it (a station's, a DOT xlabel), else the
	// text inside it; nil for none.
	Label *Label
}

// Edge is an edge of the scene: a link of a line, an arrow.
type Edge struct {
	ID, From, To string
	Line         string // the line it is a piece of, "" none
	Label        *Label
}

// Group is a container: a cluster, a hub capsule, a box.
type Group struct {
	ID      string
	Kind    string // "cluster", "hub", "box", …
	Title   string
	Members []string // node IDs, nested groups' included
	Items   []string // a box's item lines
	Box     geom.Rect
}

// Line is a line: a metro line, a DOT line= chain.
type Line struct {
	ID, Name, Mode string
	Colour         string
	// Stops are the node IDs in drawn order.
	Stops []string
	// Listed says the legend shows it (alone or with lines drawn alike).
	Listed bool
}

// Area is a filled region or a named feature: water, land, a park.
type Area struct {
	ID, Name, Kind string
	Part           string // the area it is a named part of
	// Contains are the IDs of the nodes drawn inside it.
	Contains []string
	Label    *Label
}

// Label is one label as placed.
type Label struct {
	Text string
	// Owner is what it belongs to: "node X", "edge X", "group X",
	// "area X".
	Owner      string
	Kind       string // "beside", "inside", "edge", "area", "title", "body"
	Importance string // "minor", "normal", "major", "key"
	Placed     bool
	// Dropped says it was left out for want of room.
	Dropped bool
	Box     geom.Rect
	Side    string // the compass side of its anchor it sits on
	// Leader says it is set off with a leader line.
	Leader bool
	// DisplacedBy names what took its own best place, when it is not
	// there ("label Seixal", "edge red.3").
	DisplacedBy []string
	// Font is its size in canvas points.
	Font float64
}

// LegendEntry is a row of the legend.
type LegendEntry struct {
	Text   string
	Kind   string // "line" or "box"
	Colour string
	Lines  []string // the lines it stands for
}

// Assert checks more assertions against the drawing as it is, without
// a new layout and without changing it: the same language as the
// source's (docs/MAPS.md, "Assertions").
func (r *Result) Assert(assertions ...string) []check.Outcome {
	return check.Assert(r.Scene, r.check, assertions...)
}

// Node is the node with that ID, nil for none.
func (r *Result) Node(id string) *Node {
	for i := range r.Nodes {
		if r.Nodes[i].ID == id {
			return &r.Nodes[i]
		}
	}
	return nil
}

// Label is the first label with that text, nil for none.
func (r *Result) Label(text string) *Label {
	for i := range r.Labels {
		if r.Labels[i].Text == text {
			return &r.Labels[i]
		}
	}
	return nil
}

// Line is the line with that ID, nil for none.
func (r *Result) Line(id string) *Line {
	for i := range r.Lines {
		if r.Lines[i].ID == id {
			return &r.Lines[i]
		}
	}
	return nil
}

func build(f Format, s *scene.Scene, res label.Result, ps []check.Problem, outcomes []check.Outcome) *Result {
	r := &Result{Format: f, Scene: s, Problems: ps, Assertions: outcomes, Fit: s.FitReport}
	t := s.Target
	r.Size = Size{Class: t.Class, Width: s.Canvas.W(), Height: s.Canvas.H(), Scale: s.Scale,
		Font: label.FontOf(s.Default).Size * s.Scale}
	if r.Size.Scale == 0 {
		r.Size.Scale = 1
	}
	displaced := map[string][]string{}
	for _, d := range res.Displaced {
		displaced[d.Owner+"\x00"+d.Name] = d.By
	}
	labelOf := map[*scene.Label]*Label{}
	for _, l := range s.Labels() {
		kind := map[scene.LabelKind]string{
			scene.NodeInside: "inside", scene.NodeOutside: "beside", scene.EdgeMiddle: "edge", scene.EdgeHead: "edge",
			scene.EdgeTail: "edge", scene.GroupTitle: "title", scene.AreaName: "area", scene.GroupOutside: "beside", scene.GroupBody: "body",
		}[l.Kind]
		x := Label{Text: l.Label.Text, Owner: l.Owner(), Kind: kind, Importance: l.Label.Importance.String(),
			Placed: l.Label.Placed, Dropped: l.Label.Dropped, Box: l.Label.Box, Side: string(l.Label.Dir),
			Leader: len(l.Label.Leader) > 1, DisplacedBy: displaced[l.Owner()+"\x00"+l.Name()], Font: label.FontOf(l.Style).Size}
		r.Labels = append(r.Labels, x)
	}
	for i, l := range s.Labels() {
		labelOf[l.Label] = &r.Labels[i]
	}
	linesAt := map[string][]string{}
	for _, l := range s.Lines {
		seen := map[string]bool{}
		for _, st := range l.Stops {
			if !seen[st] {
				seen[st] = true
				linesAt[st] = append(linesAt[st], l.ID)
			}
		}
	}
	groupsOf := map[string][]string{}
	for _, g := range s.Groups {
		members := s.AllMembers(g)
		for _, m := range members {
			groupsOf[m] = append(groupsOf[m], g.ID)
		}
		x := Group{ID: g.ID, Kind: g.Kind, Members: members, Items: g.Items, Box: g.Bounds}
		if g.Label != nil {
			x.Title = g.Label.Text
		}
		r.Groups = append(r.Groups, x)
	}
	for _, n := range s.Nodes {
		x := Node{ID: n.ID, Class: n.Class, Shape: string(n.Shape), Pos: n.Pos, Box: n.Bounds(), Lines: linesAt[n.ID], Groups: groupsOf[n.ID]}
		switch {
		case n.XLabel != nil && n.XLabel.Text != "":
			x.Name, x.Label = n.XLabel.Text, labelOf[n.XLabel]
		case n.Label != nil && n.Label.Text != "":
			x.Name, x.Label = n.Label.Text, labelOf[n.Label]
		}
		r.Nodes = append(r.Nodes, x)
	}
	for _, e := range s.Edges {
		x := Edge{ID: e.ID, From: e.From, To: e.To, Line: e.Line}
		if e.Label != nil {
			x.Label = labelOf[e.Label]
		}
		r.Edges = append(r.Edges, x)
	}
	listed := map[string]bool{}
	for _, e := range s.LegendEntries() {
		x := LegendEntry{Text: e.Text, Kind: e.Kind, Colour: e.Style.Stroke, Lines: e.Lines}
		if e.Kind == "box" {
			x.Colour = e.Style.Fill
		}
		for _, id := range e.Lines {
			listed[id] = true
		}
		r.Legend = append(r.Legend, x)
	}
	for _, l := range s.Lines {
		r.Lines = append(r.Lines, Line{ID: l.ID, Name: l.Label, Mode: l.Mode, Colour: s.LineStyle(l).Stroke,
			Stops: append([]string(nil), l.Stops...), Listed: listed[l.ID] && s.Legend.Show})
	}
	for _, a := range s.Areas {
		x := Area{ID: a.ID, Name: a.Name, Kind: a.Kind, Part: a.Part}
		if a.Label != nil {
			x.Label = labelOf[a.Label]
		}
		if len(a.Rings) > 0 {
			for _, n := range s.Nodes {
				if n.Positioned && a.Contains(n.Pos) {
					x.Contains = append(x.Contains, n.ID)
				}
			}
		}
		r.Areas = append(r.Areas, x)
	}
	return r
}

// Package check finds what is wrong with a laid-out scene: geometric
// problems (labels that overlap or are clipped, a label far from its
// anchor, an edge through a label) and assertions written in the source
// that do not hold. Problems have the shape of InQuire's check.Problem:
// a stable code, a severity, a subject and a message, so InQuire can pass
// them on with page and picture and its [check] profiles can raise or
// silence them. Every code is listed in Codes.
package check

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Severity of a problem.
const (
	Error   = "error"
	Warning = "warning"
	Info    = "info"
)

// Problem is one finding. Subject names what it is about, by name (a
// label's text, a node or edge ID), never by coordinates.
type Problem struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Subject  string `json:"subject,omitempty"`
	Message  string `json:"message"`
}

func (p Problem) String() string {
	a := p.Subject
	if a != "" {
		a += ": "
	}
	return fmt.Sprintf("%s %s %s%s", p.Severity, p.Code, a, p.Message)
}

// Codes.
const (
	CodeLabelOverlap     = "label_overlap"
	CodeLabelGap         = "label_gap"
	CodeLabelOverNode    = "label_over_node"
	CodeLabelOverflow    = "label_overflow"
	CodeLabelClipped     = "label_clipped"
	CodeLabelFar         = "label_far"
	CodeLabelUnplaced    = "label_unplaced"
	CodeEdgeThroughLabel = "edge_through_label"
	CodeEdgeThroughNode  = "edge_through_node"
	CodeNodeOverlap      = "node_overlap"
	CodeNodeClipped      = "node_clipped"
	CodeNotLaidOut       = "not_laid_out"
	CodeAssertFailed     = "assert_failed"
	CodeAssertUnknown    = "assert_unknown"
	CodeAssertInvalid    = "assert_invalid"
	CodeStationUndefined = "station_undefined"
	CodeLineLoopsBack    = "line_loops_back"
	CodeJunctionOffTrunk = "junction_off_trunk"
	CodeUntangled        = "position_untangled"
	CodeWaterOverStation = "water_over_station"
	CodeLineDetour       = "line_detour"
	CodeWaterOverLabel   = "water_over_label"
	CodeLabelMoved       = "label_offset_moved"
	CodeEdgeTouchesLabel = "edge_touches_label"
	CodeExpandGrown      = "expand_grown"
	CodeExpandAuto       = "expand_auto"
	CodeFit              = "fit"
	CodeFitFloor         = "fit_floor"
	CodeLabelAmbiguous   = "label_ambiguous"
	CodeLowContrast      = "line_low_contrast"
	CodeLegendOverlap    = "legend_overlap"
	CodeLegendOverLine   = "legend_over_line"
	CodePanelCovers      = "panel_covers"
	CodeAreaLabelOff     = "area_label_off"
	CodeLabelDropped     = "label_dropped"
	CodeTextTooSmall     = "text_too_small"
	CodeReflow           = "reflow"
	CodeEdgesOmitted     = "edges_omitted"
	CodeStyleUnresolved  = "style_unresolved"
	// Input checks on a map's geography (maplang).
	CodeGeoSwapped         = "geo_swapped"
	CodeStationFarOut      = "station_far_out"
	CodeRingDegenerate     = "ring_degenerate"
	CodeRingSelfTouch      = "ring_self_touch"
	CodeRingSelfCross      = "ring_self_cross"
	CodeRingCoversStations = "ring_covers_stations"
)

// CodeInfo is a problem code: its usual severity and what it means.
type CodeInfo struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Means    string `json:"means"`
}

// Codes lists every code, sorted.
var Codes = sortCodes([]CodeInfo{
	{CodeLabelOverlap, Error, "two labels overlap"},
	{CodeLabelGap, Warning, "two labels are so close that they read as one (less than label.GapEm font sizes apart)"},
	{CodeLabelOverNode, Warning, "a label covers a node it does not belong in"},
	{CodeLabelOverflow, Warning, "a label is bigger than the node it is drawn inside"},
	{CodeLabelClipped, Error, "a label runs past the edge of a fixed canvas"},
	{CodeLabelFar, Warning, "a label is far from what it labels"},
	{CodeLabelUnplaced, Error, "the label solver found no free position for a label"},
	{CodeEdgeThroughLabel, Warning, "an edge or line's centre runs through a label's letters (the space above capitals and under letters without descenders does not count)"},
	{CodeLegendOverlap, Error, "the legend covers a station, a hub or a label"},
	{CodeLegendOverLine, Warning, "a line or edge runs under the legend"},
	{CodePanelCovers, Warning, "a panel drawn over the main drawing covers a station or a name of it"},
	{CodeEdgeTouchesLabel, Info, "a line's centre misses a label's letters, but its stroke touches them"},
	{CodeLabelAmbiguous, Warning, "a station's name lies as near another station as its own, so it reads as the other's"},
	{CodeLowContrast, Info, "a line's colour is hard to see on white (contrast under scene.LowContrast) and it has no casing"},
	{CodeExpandGrown, Info, "the map's enlarged centre was enlarged further, because that leaves fewer problems"},
	{CodeFit, Info, "a drawing with a target size says how it was fitted: size class, scale, type size, what gave way and every name left out (also when nothing had to give)"},
	{CodeFitFloor, Warning, "even with everything in the give order given, down to the min-type floor, some names find no place"},
	{CodeExpandAuto, Info, "a schematic map without expand has its crowded centre enlarged, because that leaves fewer problems"},
	{CodeLabelMoved, Info, "a name with an offset was placed elsewhere, because at the offset it would collide"},
	{CodeAreaLabelOff, Info, "an area or feature's name lies mostly off it (a land feature's: on the water), and no area: or water: assertion asks for it; says what took its place"},
	{CodeLabelDropped, Info, "a label of less than major importance was left out for want of room (a minor stop's name on a crowded map); says what took its place"},
	{CodeStyleUnresolved, Error, "the style sheet the source names could not be used (not shipped, a file the host lacks, or one that does not read): the drawing is drawn without it"},
	{CodeReflow, Info, "a DOT diagram was laid out again for its target (another rank direction, wide ranks staggered) because that prints its type larger"},
	{CodeEdgesOmitted, Info, "edges are left out of the drawing, with why and how many (an edge implied by a longer path, graph.reduce): what they said is still read from the drawing, and the property that draws them is named"},
	{CodeTextTooSmall, Warning, "as printed, the drawing's text is smaller than its type floor (fit.min-type, else the size class's min-font)"},
	{CodeGeoSwapped, Warning, "a station lies far from the others, but with its two numbers swapped it would lie among them"},
	{CodeStationFarOut, Warning, "a station lies far from all the others (maplang.FarOutFactor times their median spread): a digit off, or another place of the same name"},
	{CodeRingDegenerate, Error, "an area's ring has fewer than three distinct points or encloses no area"},
	{CodeRingSelfTouch, Warning, "an area's ring has a point on one of its own edges: it comes back along itself and fills a slab or leaves a sliver"},
	{CodeRingSelfCross, Warning, "an area's ring crosses itself (a figure eight), so part of it is filled inside out"},
	{CodeRingCoversStations, Warning, "a water ring holds most of the stations: it is likely closed along the wrong shore"},
	{CodeEdgeThroughNode, Warning, "an edge runs through a node that is not one of its ends"},
	{CodeNodeOverlap, Warning, "two nodes overlap"},
	{CodeNodeClipped, Error, "a node lies past the edge of a fixed canvas"},
	{CodeNotLaidOut, Error, "the scene has nodes without positions; geometric checks were skipped"},
	{CodeAssertFailed, Error, "an assertion written in the source does not hold"},
	{CodeAssertUnknown, Error, "an assertion of a kind InqWire does not know"},
	{CodeAssertInvalid, Error, "an assertion names something that does not exist or has the wrong arguments"},
	{CodeLineLoopsBack, Warning, "a drawn line turns back on itself at a stop (135° or more)"},
	{CodeJunctionOffTrunk, Warning, "the lines reach a junction only by turning back from the trunk that leads to it"},
	{CodeUntangled, Warning, "a line doubled back in the given positions; the schematic layout moved a stop on along the line (check the coordinates or the stop order)"},
	{CodeLineDetour, Warning, "a link between two stops is drawn far longer (1.5 times or more) than the straight way between them"},
	{CodeWaterOverStation, Warning, "a station is drawn in the water although its position is on land"},
	{CodeWaterOverLabel, Info, "a station on land has its name mostly on the water"},
	{CodeStationUndefined, Warning, "a map line names a station that has no table of its own (a typo?); it was placed between its neighbours"},
})

func sortCodes(cs []CodeInfo) []CodeInfo {
	sort.Slice(cs, func(i, j int) bool { return cs[i].Code < cs[j].Code })
	return cs
}

// Options tune Run.
type Options struct {
	// Unplaced is the solver's list of labels it could not place.
	Unplaced []label.Unplaced
	// Moved is the solver's list of names placed away from their offset.
	Moved []label.Unplaced
	// Displaced is the solver's list of labels placed away from their
	// own best place, with what is in the way there; the problems about
	// a label's place (label_far, water_over_label, area_label_off, a
	// failed area: or water: assertion) say it.
	Displaced []label.Displaced
	// FarFactor: a movable label more than FarFactor font sizes from its
	// anchor is "far"; default 2.5.
	FarFactor float64
	// Dropped is the solver's list of labels left out for want of room.
	Dropped []label.Unplaced
	// Extra are problems found before the checks (by a reader), sorted in
	// with the rest.
	Extra []Problem
}

// Failed reports whether any problem is an error.
func Failed(ps []Problem) bool {
	for _, p := range ps {
		if p.Severity == Error {
			return true
		}
	}
	return false
}

// Run checks a laid-out scene whose labels are placed and returns the
// problems in a stable order: by code, then subject, then message.
func Run(s *scene.Scene, opt Options) []Problem {
	ps, _ := Evaluate(s, opt)
	return ps
}

// Outcome is how one assertion fared: its source text, whether it
// holds, and the problems it raised when not (assert_failed,
// assert_invalid or assert_unknown).
type Outcome struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
	// Origin says where the assertion came from: scene.OriginSpec,
	// OriginSheet or OriginHost (an assertion checked with Assert, not
	// the scene's, is the host's).
	Origin   string    `json:"origin"`
	OK       bool      `json:"ok"`
	Problems []Problem `json:"problems,omitempty"`
}

// Evaluate is Run that also returns every assertion's outcome, in the
// scene's order.
func Evaluate(s *scene.Scene, opt Options) ([]Problem, []Outcome) {
	c := newChecker(s, opt)
	if s.Laidout() {
		c.geometry()
		c.lineShapes()
		c.water()
		c.areaLabels()
		c.detours()
		c.contrast()
	} else {
		c.add(Error, CodeNotLaidOut, "", "nodes have no positions; run a layout first")
	}
	for _, u := range opt.Moved {
		c.add(Info, CodeLabelMoved, u.Name, "placed away from its offset: there it would collide with %s", u.Reason)
	}
	for _, u := range opt.Unplaced {
		c.add(Error, CodeLabelUnplaced, u.Name, "no free position (still collides with %s)", u.Reason)
	}
	for _, u := range opt.Dropped {
		why := ""
		if u.Reason != "" {
			why = "; its place is taken by " + u.Reason
		}
		c.add(Info, CodeLabelDropped, u.Name, "left out for want of room (%s)%s; a larger size, or importance = \"major\", keeps it", u.Owner, why)
	}
	c.textSize()
	c.omitted()
	outcomes := c.assertList(s.Assertions)
	c.out = append(c.out, opt.Extra...)
	sortProblems(c.out)
	return c.out, outcomes
}

// Assert runs assertions written in the assertion language ("on:red:
// Rossio", "terminus:blue:Depot") against a laid-out, labelled scene
// without touching it or its own assertions: a host's extra tests of a
// drawing it did not write. opt carries the solver's results as for
// Run (Displaced, for the "why" in a failed area: or terminus:).
func Assert(s *scene.Scene, opt Options, assertions ...string) []Outcome {
	as := make([]scene.Assertion, len(assertions))
	for i, a := range assertions {
		as[i] = scene.ParseAssertion(a)
		as[i].Origin = scene.OriginHost
	}
	return newChecker(s, opt).assertList(as)
}

// AssertList checks parsed assertions against a laid-out scene, each
// outcome keeping its assertion's origin (an assertion of no origin is
// the source's).
func AssertList(s *scene.Scene, opt Options, as []scene.Assertion) []Outcome {
	return newChecker(s, opt).assertList(as)
}

func newChecker(s *scene.Scene, opt Options) *checker {
	c := &checker{s: s, opt: opt, displaced: map[string][]string{}}
	for _, d := range opt.Displaced {
		c.displaced[d.Owner+"\x00"+d.Name] = d.By
	}
	if c.opt.FarFactor <= 0 {
		c.opt.FarFactor = 2.5
	}
	return c
}

// sortProblems orders problems by code, subject, message.
func sortProblems(ps []Problem) {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Subject != b.Subject {
			return a.Subject < b.Subject
		}
		return a.Message < b.Message
	})
}

type checker struct {
	s         *scene.Scene
	opt       Options
	out       []Problem
	displaced map[string][]string // owner and name -> what is in its way
}

// why says what pushed a label from its own best place, for the end of
// a problem's message: "; its preferred place is taken by label Seixal,
// edge ferry-seixal.1" (the first whyMax, and how many more), or ""
// when the label is where it would be alone.
func (c *checker) why(r scene.LabelRef) string {
	by, ok := c.displaced[r.Owner()+"\x00"+r.Name()]
	switch {
	case !ok:
		return ""
	case len(by) == 0:
		return "; it gave way to keep its neighbours' names on one side"
	case len(by) > whyMax:
		return fmt.Sprintf("; its preferred place is taken by %s and %d more", strings.Join(by[:whyMax], ", "), len(by)-whyMax)
	}
	return "; its preferred place is taken by " + strings.Join(by, ", ")
}

// whyLabel is why for the label l, found among the scene's labels.
func (c *checker) whyLabel(l *scene.Label) string {
	for _, r := range c.s.Labels() {
		if r.Label == l {
			return c.why(r)
		}
	}
	return ""
}

// whyMax is how many things in a label's way a problem names.
const whyMax = 4

func (c *checker) add(sev, code, subject, format string, a ...any) {
	c.out = append(c.out, Problem{Severity: sev, Code: code, Subject: subject, Message: fmt.Sprintf(format, a...)})
}

// core is the part of a node's box an edge must not cross: the box for
// boxes, the inscribed box for round shapes, less a point of tolerance.
func core(n *scene.Node) geom.Rect {
	b := n.Bounds()
	switch n.Shape {
	case scene.Ellipse, scene.Circle, scene.DoubleCircle, scene.Point, scene.Diamond, scene.Capsule:
		b = geom.Centered(n.Pos, b.W()*0.7, b.H()*0.7)
	}
	return b.Inset(1)
}

func (c *checker) geometry() {
	s := c.s
	var placed []scene.LabelRef
	for _, l := range s.Labels() {
		if l.Label.Placed {
			placed = append(placed, l)
		}
	}
	// Labels against labels.
	for i, a := range placed {
		for _, b := range placed[i+1:] {
			ov := label.Overlap(a.Label, b.Label)
			if ov <= 0 {
				fs := math.Min(label.FontOf(a.Style).Size, label.FontOf(b.Style).Size)
				if g := a.Label.Box.Gap(b.Label.Box); g < label.MinGap(fs)-0.05 {
					c.add(Warning, CodeLabelGap, a.Name(), "is %s pt from the label %q (%s); keep at least %s pt",
						f1(g), b.Name(), b.Owner(), f1(label.MinGap(fs)))
				}
				continue
			}
			if ov/math.Max(math.Min(a.Label.Box.Area(), b.Label.Box.Area()), 1) > 0.02 {
				c.add(Error, CodeLabelOverlap, a.Name(), "overlaps the label %q (%s)", b.Name(), b.Owner())
			}
		}
	}
	// Labels against nodes, edges and the canvas.
	paths := make([]geom.Polyline, len(s.Edges))
	widths := make([]float64, len(s.Edges))
	for i, e := range s.Edges {
		paths[i] = s.EdgePath(e)
		widths[i] = label.StrokeOf(s, e)
	}
	for _, l := range placed {
		box := l.Label.Box
		if l.Kind == scene.NodeInside {
			nb := l.Node.Bounds()
			if l.Node.Shape != scene.Plain && (box.W() > nb.W()+0.5 || box.H() > nb.H()+0.5) {
				c.add(Warning, CodeLabelOverflow, l.Name(), "is %s×%s pt, node %s is %s×%s pt",
					f1(box.W()), f1(box.H()), l.Node.ID, f1(nb.W()), f1(nb.H()))
			}
		} else {
			for _, n := range s.Nodes {
				if n.Anchor {
					continue // a connection's hidden end: not drawn
				}
				if ov := label.OverlapRect(l.Label, n.Bounds()); ov > 0 && ov/math.Max(textArea(l.Label), 1) > 0.02 {
					c.add(Warning, CodeLabelOverNode, l.Name(), "covers node %s", n.ID)
				}
			}
		}
		fs := label.FontOf(l.Style).Size
		for i, p := range paths {
			switch {
			case label.LineThrough(l.Label, p, 0, fs) > label.LineInMin:
				c.add(Warning, CodeEdgeThroughLabel, l.Name(), "edge %s runs through it", s.Edges[i].ID)
			case label.LineThrough(l.Label, p, widths[i], fs) > label.LineInMin:
				c.add(Info, CodeEdgeTouchesLabel, l.Name(), "edge %s touches its letters", s.Edges[i].ID)
			}
		}
		if s.CanvasFixed && s.Canvas.OutsideArea(box) > label.OffCanvasSlack {
			c.add(Error, CodeLabelClipped, l.Name(), "runs %s pt past the canvas edge", f1(outside(s.Canvas, box)))
		}
		if l.Kind.Movable() && l.Label.Leader == nil {
			far := c.opt.FarFactor * label.FontOf(l.Style).Size
			if l.Kind == scene.AreaName {
				far *= 2 // an area's anchor is a rough place; its name must find room on the area
			}
			if d := c.anchorDist(l); d > far {
				c.add(Warning, CodeLabelFar, l.Name(), "is %s pt from %s%s", f1(d), l.Owner(), c.why(l))
			}
		}
	}
	c.legendOverlap(placed, paths)
	c.ambiguous(placed)
	// Nodes.
	for i, a := range s.Nodes {
		for _, b := range s.Nodes[i+1:] {
			if a.Bounds().Overlap(b.Bounds()) > 1 {
				c.add(Warning, CodeNodeOverlap, a.ID, "overlaps node %s", b.ID)
			}
		}
		if s.CanvasFixed && !s.Canvas.ContainsRect(a.Bounds()) {
			c.add(Error, CodeNodeClipped, a.ID, "runs %s pt past the canvas edge", f1(outside(s.Canvas, a.Bounds())))
		}
	}
	hubOf := map[string]string{}
	for _, g := range s.Groups {
		if g.Kind == "hub" {
			for _, m := range s.AllMembers(g) {
				hubOf[m] = g.ID
			}
		}
	}
	for i, e := range s.Edges {
		for _, n := range s.Nodes {
			if n.ID == e.From || n.ID == e.To {
				continue
			}
			if h := hubOf[n.ID]; h != "" && (hubOf[e.From] == h || hubOf[e.To] == h) {
				continue // a line crossing its own hub's capsule
			}
			if paths[i].LengthIn(core(n)) > 1 {
				c.add(Warning, CodeEdgeThroughNode, e.ID, "runs through node %s", n.ID)
			}
		}
	}
}

// textSize warns when the drawing, scaled into its target, prints text
// smaller than its type floor (scene.MinType: fit.min-type, else the
// size class's min-font): once, for the smallest text, with how many
// labels are too small.
func (c *checker) textSize() {
	for _, p := range TextSize(c.s) {
		c.add(p.Severity, p.Code, p.Subject, "%s", p.Message)
	}
}

// TextSize is the check text_too_small alone: the drawing's text as
// printed (Scene.Scale, the host's own scale included when it has set
// one) against its type floor. A drawing without a target has no
// floor and gives none.
func TextSize(s *scene.Scene) []Problem {
	if s.Target.IsZero() {
		return nil
	}
	t, spec := s.ResolveTarget(s.Target)
	floor := s.MinType(spec)
	scale := s.Scale
	if scale <= 0 {
		scale = 1
	}
	small, smallest, name := 0, math.Inf(1), ""
	for _, l := range s.Labels() {
		if !label.Drawn(l) {
			continue
		}
		fs := label.FontOf(l.Style).Size
		if l.Label.SubSize > 0 {
			fs = math.Min(fs, l.Label.SubSize)
		}
		if p := float64(fs * scale); p < floor-1e-6 {
			small++
			if p < smallest-1e-9 {
				smallest, name = p, l.Name()
			}
		}
	}
	if small == 0 {
		return nil
	}
	return []Problem{{Severity: Warning, Code: CodeTextTooSmall, Subject: string(t.Class),
		Message: fmt.Sprintf("%d %s smaller than %s pt, the floor for %s size (%q at %s pt, the drawing scaled %s times to fit %s pt); fewer or shorter labels, or a larger size",
			small, scene.Plural(small, "label prints", "labels print"), f1(floor), t.Class, name, f1(smallest), fmt.Sprintf("%.2f", scale), f1(t.Width))}}
}

func (c *checker) contrast() {
	s := c.s
	for _, l := range s.Lines {
		es := s.LineEdges(l.ID)
		if len(es) == 0 {
			continue
		}
		st := s.EdgeStyle(es[0])
		if s.CasingOf(st) != "" {
			continue
		}
		if r, ok := scene.Contrast(st.Stroke, "white"); ok && r < scene.LowContrast-1e-9 {
			c.add(Info, CodeLowContrast, l.ID, "%s is hard to see on white (contrast %.1f:1); casing = \"auto\" in [map], or casing on the line, outlines it", st.Stroke, r)
		}
	}
}

// ambiguous finds names beside stations or hubs that lie no nearer
// their own station's centre than another station's: a reader takes
// them for the other's (a terminus's bold name drifting towards the
// next stop). The solver avoids the same thing (label.Weights.Ambiguity).
func (c *checker) ambiguous(placed []scene.LabelRef) {
	s := c.s
	for _, l := range placed {
		own := map[*scene.Node]bool{}
		switch l.Kind {
		case scene.NodeOutside:
			own[l.Node] = true
		case scene.GroupOutside:
			for _, m := range s.AllMembers(l.Group) {
				if n := s.Node(m); n != nil {
					own[n] = true
				}
			}
		default:
			continue
		}
		if l.Label.Leader != nil {
			continue // the leader says whose it is
		}
		b := l.Label.Box
		d := math.Inf(1)
		for n := range own {
			if n.Positioned {
				d = math.Min(d, b.DistToPoint(n.Pos))
			}
		}
		if math.IsInf(d, 1) {
			continue
		}
		for _, n := range s.Nodes {
			if !own[n] && n.Positioned && b.DistToPoint(n.Pos) <= d-0.05 {
				c.add(Warning, CodeLabelAmbiguous, l.Name(), "lies nearer to %s than to its own station", n.ID)
				break
			}
		}
	}
}

// legendOverlap checks the legend box like a label: it may cover no
// station, hub or label, and no line should run under it.
func (c *checker) legendOverlap(placed []scene.LabelRef, paths []geom.Polyline) {
	s := c.s
	b := s.Legend.Box
	if b.Empty() || !s.CanvasFixed {
		return
	}
	for _, n := range s.Nodes {
		if n.Positioned && n.Bounds().Overlap(b) > 0 {
			c.add(Error, CodeLegendOverlap, n.ID, "the legend covers it")
		}
	}
	for _, g := range s.Groups {
		if g.Kind == "hub" && g.Bounds.Overlap(b) > 0 {
			c.add(Error, CodeLegendOverlap, g.ID, "the legend covers it")
		}
	}
	// A name the solver left without a place for the legend is one
	// fault, reported once (label_unplaced, "the legend").
	underLegend := map[string]bool{}
	for _, u := range c.opt.Unplaced {
		if u.Reason == "the legend" {
			underLegend[u.Name] = true
		}
	}
	for _, l := range placed {
		if l.Label.Box.Overlap(b) > 0 && !underLegend[l.Name()] {
			c.add(Error, CodeLegendOverlap, l.Name(), "the legend covers it")
		}
	}
	for i, p := range paths {
		if p.LengthIn(b) > LineInMinLegend {
			c.add(Warning, CodeLegendOverLine, s.Edges[i].ID, "runs under the legend")
		}
	}
}

// LineInMinLegend is how much of a line, in points, may pass under the
// legend's box before it counts (its rounded corner).
const LineInMinLegend = 1.0

// anchorDist is the gap between a movable label and its anchor.
func (c *checker) anchorDist(l scene.LabelRef) float64 {
	box := l.Label.Box
	switch l.Kind {
	case scene.NodeOutside:
		return l.Node.Bounds().Gap(box)
	case scene.GroupOutside:
		return l.Group.Bounds.Gap(box)
	case scene.AreaName:
		if l.Area.Anchor != nil {
			return box.DistToPoint(*l.Area.Anchor)
		}
		return 0
	}
	if l.Edge == nil {
		return 0
	}
	p := c.s.EdgePath(l.Edge)
	if len(p) == 0 {
		return 0
	}
	if p.LengthIn(box) > 0 {
		return 0
	}
	best := math.Inf(1)
	for _, q := range p {
		best = math.Min(best, box.DistToPoint(q))
	}
	return best
}

// outside is the furthest s reaches past r.
func outside(r, s geom.Rect) float64 {
	return math.Max(math.Max(r.Min.X-s.Min.X, s.Max.X-r.Max.X), math.Max(math.Max(r.Min.Y-s.Min.Y, s.Max.Y-r.Max.Y), 0))
}

func f1(f float64) string { return fmt.Sprintf("%.1f", f) }

// FitProblems are the notes a fitting pass's outcome gives: fit always
// (success too), and fit_floor when unplaced names still find no place.
func FitProblems(r *scene.FitReport, unplaced int) []Problem {
	if r == nil {
		return nil
	}
	out := []Problem{{Severity: Info, Code: CodeFit, Subject: string(r.Class), Message: r.String()}}
	if !r.Fits && unplaced == 0 {
		out = append(out, Problem{Severity: Warning, Code: CodeFitFloor, Subject: string(r.Class),
			Message: fmt.Sprintf("scaled %s times to fit, its type prints at %s pt, under the %s pt floor; a larger target or fewer, shorter labels", strconv.FormatFloat(r.Scale, 'f', 2, 64), strconv.FormatFloat(r.Font, 'f', 2, 64), strconv.FormatFloat(r.MinType, 'f', -1, 64))})
	} else if !r.Fits {
		names := ""
		if len(r.Unplaced) > 0 {
			unplaced = len(r.Unplaced)
			names = " (" + strings.Join(r.Unplaced, ", ") + ")"
		}
		dropped := ""
		if len(r.Dropped) > 0 {
			dropped = fmt.Sprintf("; besides these, %d left out by giving way", len(r.Dropped))
		}
		out = append(out, Problem{Severity: Warning, Code: CodeFitFloor, Subject: string(r.Class),
			Message: fmt.Sprintf("%d %s no place even with everything in give given%s%s (type at %s pt, floor %s pt); a larger target, more steps in give, or importance = \"minor\" on names that may go", unplaced, scene.Plural(unplaced, "name finds", "names find"), names, dropped, strconv.FormatFloat(r.Font, 'f', -1, 64), strconv.FormatFloat(r.MinType, 'f', -1, 64))})
	}
	return out
}

// Sort puts problems in the order Run gives them: by code, subject,
// message.
func Sort(ps []Problem) { sortProblems(ps) }

// textArea is the area of a label's text: its box, or for a turned
// label its text's own size.
func textArea(l *scene.Label) float64 {
	if l.Angle != 0 {
		return float64(l.Size.X * l.Size.Y)
	}
	return l.Box.Area()
}

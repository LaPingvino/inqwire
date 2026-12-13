package check

import (
	"fmt"
	"math"
	"strconv"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Centre metrics: how a drawing's crowded centre reads, as numbers a
// style or a test can hold it to. The centre is the enlarged centre's
// circle (Scene.Core) widened by centre.reach, or, without one, the
// densest core: the node with the most others within the same share of
// the nodes' extent that the automatic enlargement looks within.

// Centre is what CentreOf measures. Lengths in em are of the type of
// the names concerned (the smaller of two); a Gap or Spacing of -1
// means there was no pair to measure.
type Centre struct {
	// From says how the centre was found: "expand" (Scene.Core),
	// "densest" (the densest core) or "" (too few nodes: nothing
	// measured).
	From string
	// Nodes is how many nodes lie in the centre, Names how many of them
	// (or of their hubs) have a name drawn beside them.
	Nodes, Names int
	// Gap is the least gap between a centre name and any other drawn
	// name, 0 when two overlap; Overlaps counts such overlapping pairs.
	Gap, GapPt float64
	Overlaps   int
	// Far counts the centre names further from their node than
	// label_far allows (Options.FarFactor font sizes); FarMax is the
	// furthest centre name's distance in em, far or not.
	Far    int
	FarMax float64
	// Through counts the centre names a line runs through
	// (edge_through_label).
	Through int
	// Spacing is the least distance between two named centre nodes
	// that are not in one hub.
	Spacing, SpacingPt float64
}

// String is the metrics on one line, as the contact sheet prints them.
func (c Centre) String() string {
	if c.From == "" {
		return "no centre"
	}
	return fmt.Sprintf("%s: %d nodes, %d names; gap %s; overlaps %d; far %d (max %sem); through %d; spacing %s",
		c.From, c.Nodes, c.Names, emPt(c.Gap, c.GapPt), c.Overlaps, c.Far, f2(c.FarMax), c.Through, emPt(c.Spacing, c.SpacingPt))
}

func emPt(em, pt float64) string {
	if em < 0 {
		return "-"
	}
	return f2(em) + "em (" + f1(pt) + " pt)"
}

func f2(f float64) string { return strconv.FormatFloat(f, 'f', 2, 64) }

// CentreOf measures the drawing's crowded centre. opt.FarFactor is
// label_far's distance (2.5 when unset).
func CentreOf(s *scene.Scene, opt Options) Centre {
	if opt.FarFactor <= 0 {
		opt.FarFactor = 2.5
	}
	in, from := centreNodes(s)
	out := Centre{From: from, Gap: -1, Spacing: -1, GapPt: -1, SpacingPt: -1}
	if from == "" {
		return out
	}
	out.Nodes = len(in)
	hubOf := map[string]string{}
	for _, g := range s.Groups {
		if g.Kind == "hub" {
			for _, m := range s.AllMembers(g) {
				hubOf[m] = g.ID
			}
		}
	}
	var all, mine []scene.LabelRef
	named := map[string]bool{} // centre nodes with a name drawn beside them or their hub
	for _, l := range s.Labels() {
		if !l.Label.Placed {
			continue
		}
		all = append(all, l)
		switch {
		case l.Kind == scene.NodeOutside && in[l.Node.ID]:
			mine = append(mine, l)
			named[l.Node.ID] = true
		case l.Kind == scene.GroupOutside:
			hit := false
			for _, m := range s.AllMembers(l.Group) {
				if in[m] {
					hit, named[m] = true, true
				}
			}
			if hit {
				mine = append(mine, l)
			}
		}
	}
	out.Names = len(mine)
	paths := make([]geom.Polyline, len(s.Edges))
	for i, e := range s.Edges {
		paths[i] = s.EdgePath(e)
	}
	c := newChecker(s, opt)
	isMine := map[*scene.Label]bool{}
	for _, l := range mine {
		isMine[l.Label] = true
	}
	for i, a := range mine {
		fa := label.FontOf(a.Style).Size
		// gaps: to every other drawn name, each pair of centre names once
		for _, b := range all {
			if b.Label == a.Label {
				continue
			}
			if isMine[b.Label] && indexOf(mine, b.Label) < i {
				continue
			}
			fs := math.Min(fa, label.FontOf(b.Style).Size)
			g := 0.0
			if ov := label.Overlap(a.Label, b.Label); ov > 0 && ov/math.Max(math.Min(a.Label.Box.Area(), b.Label.Box.Area()), 1) > 0.02 {
				out.Overlaps++
			} else {
				g = a.Label.Box.Gap(b.Label.Box)
			}
			if out.Gap < 0 || g/fs < out.Gap {
				out.Gap, out.GapPt = g/fs, g
			}
		}
		if a.Kind.Movable() && a.Label.Leader == nil {
			d := c.anchorDist(a)
			if d > float64(opt.FarFactor*fa) {
				out.Far++
			}
			out.FarMax = math.Max(out.FarMax, d/fa)
		}
		for _, p := range paths {
			if label.LineThrough(a.Label, p, 0, fa) > label.LineInMin {
				out.Through++
				break
			}
		}
	}
	// spacing between named centre nodes
	var ns []*scene.Node
	for _, n := range s.Nodes {
		if named[n.ID] && n.Positioned {
			ns = append(ns, n)
		}
	}
	fs := label.FontOf(s.Default).Size
	for i, a := range ns {
		for _, b := range ns[i+1:] {
			if h := hubOf[a.ID]; h != "" && h == hubOf[b.ID] {
				continue
			}
			d := a.Pos.Dist(b.Pos)
			if out.Spacing < 0 || d/fs < out.Spacing {
				out.Spacing, out.SpacingPt = d/fs, d
			}
		}
	}
	return out
}

func indexOf(ls []scene.LabelRef, l *scene.Label) int {
	for i, x := range ls {
		if x.Label == l {
			return i
		}
	}
	return -1
}

// centreNodes are the IDs of the nodes in the drawing's centre and how
// it was found.
func centreNodes(s *scene.Scene) (map[string]bool, string) {
	reach := s.Knob(scene.KnobCentreReach)
	var geo, drawn []*scene.Node
	for _, n := range s.Nodes {
		if !n.Positioned {
			continue
		}
		drawn = append(drawn, n)
		if n.Geo != nil {
			geo = append(geo, n)
		}
	}
	if s.Core != nil && s.Core.Radius > 0 && len(geo) > 0 {
		cos := math.Cos(s.Core.At.Lat * math.Pi / 180)
		at := kmOf(s.Core.At, cos)
		r := float64(s.Core.Radius * reach)
		in := map[string]bool{}
		for _, n := range geo {
			if kmOf(*n.Geo, cos).Dist(at) <= r {
				in[n.ID] = true
			}
		}
		return in, "expand"
	}
	// The densest core, in kilometres when the nodes have geographic
	// positions (so every sheet measures the same stations), else on
	// the page.
	var pts []geom.Point
	var ids []string
	if len(geo) >= 3 && len(geo)*2 >= len(drawn) {
		lat := 0.0
		for _, n := range geo {
			lat += n.Geo.Lat
		}
		cos := math.Cos(lat / float64(len(geo)) * math.Pi / 180)
		for _, n := range geo {
			pts, ids = append(pts, kmOf(*n.Geo, cos)), append(ids, n.ID)
		}
	} else {
		for _, n := range drawn {
			pts, ids = append(pts, n.Pos), append(ids, n.ID)
		}
	}
	if len(pts) < 3 {
		return nil, ""
	}
	box := geom.Rect{Min: pts[0], Max: pts[0]}
	for _, p := range pts {
		box.Min = geom.Pt(math.Min(box.Min.X, p.X), math.Min(box.Min.Y, p.Y))
		box.Max = geom.Pt(math.Max(box.Max.X, p.X), math.Max(box.Max.Y, p.Y))
	}
	r := float64(math.Max(box.W(), box.H())*s.Knob(scene.KnobExpandAutoRadius)) * reach
	if r <= 0 {
		return nil, ""
	}
	best, bestN := 0, -1
	for i, p := range pts {
		k := 0
		for _, q := range pts {
			if p.Dist(q) <= r {
				k++
			}
		}
		if k > bestN {
			best, bestN = i, k
		}
	}
	in := map[string]bool{}
	for i, q := range pts {
		if pts[best].Dist(q) <= r {
			in[ids[i]] = true
		}
	}
	return in, "densest"
}

// kmOf is a position in kilometres east and south (equirectangular,
// cos the cosine of the latitude it is true at).
func kmOf(g scene.GeoPos, cos float64) geom.Point {
	return geom.Pt(float64(g.Lon*cos)*math.Pi/180*6371, -g.Lat*math.Pi/180*6371)
}

// Centre assertions: what a style or a test holds a crowded centre to.
var centreAssertionKinds = []string{
	"centre-gap:LENGTH — no name in the crowded centre (check.CentreOf: the enlarged centre's circle widened by centre.reach, else the densest core) lies nearer another name than LENGTH (points, or em of the smaller type); an overlap is a gap of 0",
	"centre-spacing:LENGTH — no two named stations in the centre (not of one hub) lie nearer each other than LENGTH (points, or em of the type)",
	"centre-far:N — at most N names in the centre lie further from their station than label_far allows",
	"centre-through:N — at most N names in the centre have a line running through them",
	"centre-overlaps:N — at most N names in the centre overlap another name (each pair once)",
}

func init() {
	AssertionKinds = append(AssertionKinds, centreAssertionKinds...)
}

// centreAssertion checks a centre assertion; ok is false for a kind that
// is none.
func (c *checker) centreAssertion(a scene.Assertion, laid bool, bad, fail func(string, ...any)) bool {
	switch a.Kind {
	case "centre-gap", "centre-spacing":
		if len(a.Args) != 1 {
			bad("wants %s:LENGTH", a.Kind)
			return true
		}
		v, em, ok := sizeArg(a.Args[0])
		if !ok {
			bad("wants a length: %s:0.3em or %s:3", a.Kind, a.Kind)
			return true
		}
		if !laid {
			return true
		}
		m := CentreOf(c.s, c.opt)
		got, gotPt, what := m.Gap, m.GapPt, "the least gap between names"
		if a.Kind == "centre-spacing" {
			got, gotPt, what = m.Spacing, m.SpacingPt, "the least spacing of named stations"
		}
		if got < 0 {
			return true // nothing to measure
		}
		if (em && got < v-0.005) || (!em && gotPt < v-0.05) {
			fail("%s in the centre is %s, under %s", what, emPt(got, gotPt), a.Args[0])
		}
	case "centre-far", "centre-through", "centre-overlaps":
		if len(a.Args) != 1 {
			bad("wants %s:N", a.Kind)
			return true
		}
		n, err := strconv.Atoi(a.Args[0])
		if err != nil || n < 0 {
			bad("wants a count: %s:0", a.Kind)
			return true
		}
		if !laid {
			return true
		}
		m := CentreOf(c.s, c.opt)
		got, what := m.Far, "lie far from their station"
		switch a.Kind {
		case "centre-through":
			got, what = m.Through, "have a line running through them"
		case "centre-overlaps":
			got, what = m.Overlaps, "overlap another name"
		}
		if got > n {
			fail("%d names in the centre %s, more than %d", got, what, n)
		}
	default:
		return false
	}
	return true
}

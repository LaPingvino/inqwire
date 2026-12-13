package check

import (
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// AssertionKinds lists the assertion kinds Run knows, with their forms.
var AssertionKinds = []string{
	"exists:NODE — the node is in the scene",
	"on:LINE:NODE — the node is a stop of the line (or an end of the edge) and, once laid out, the route reaches it",
	"not-via:LINE:NODE — the line neither stops at the node nor runs through it",
	"not-via:NODE — no edge runs through the node without ending there",
	"connects:GROUP — the group's nodes are joined by edges among themselves and, once laid out, lie inside its box (a hub joins its stations itself: they must lie inside its capsule, and no other station may)",
	"terminus:LINE:NODE — the node is the first or last stop of the line and, once laid out, the route ends there and the node's name is placed near it",
	"only:NODE:A,B,… — every line stopping at the node, and every mode the node declares, is one of A, B, … (a line matches by its ID, its mode or a class)",
	"water:NAME — a water area or feature of that name is drawn on the canvas and its name is placed, on the water",
	"area:NAME — an area or feature of that name (any kind) is drawn on the canvas and its name is placed (a land feature's off the water)",
	"in:THING:PLACE — the thing (a station, a hub, a note or an item of a box) lies inside the place (a box, by ID or title, or an area, by ID or name): an item listed in the box, or, once laid out, a station's position inside the box or the area's rings",
	"legend — the legend is shown, inside the canvas, and lists every line that is drawn; legend:LINE — it lists that line",
}

// findNodes is findNode, plus the members of a hub found by ID or name:
// a hub's name stands for all its stations.
func (c *checker) findNodes(name string) []*scene.Node {
	if n := c.findNode(name); n != nil {
		return []*scene.Node{n}
	}
	for _, g := range c.s.Groups {
		if g.ID == name || (g.Label != nil && strings.TrimSpace(g.Label.Lines()[0]) == name) {
			var out []*scene.Node
			for _, m := range c.s.AllMembers(g) {
				if n := c.s.Node(m); n != nil {
					out = append(out, n)
				}
			}
			return out
		}
	}
	return nil
}

// findNode looks a node up by ID, then by the first line of its label.
func (c *checker) findNode(name string) *scene.Node {
	if n := c.s.Node(name); n != nil {
		return n
	}
	for _, n := range c.s.Nodes {
		for _, l := range []*scene.Label{n.Label, n.XLabel} {
			if l != nil && strings.TrimSpace(l.Lines()[0]) == name {
				return n
			}
		}
	}
	return nil
}

// route is what a line name stands for: a Line's stops and edges, or a
// single edge.
type route struct {
	stops map[string]bool
	edges []*scene.Edge
}

func (c *checker) findRoute(name string) (route, bool) {
	r := route{stops: map[string]bool{}}
	if l := c.s.Line(name); l != nil {
		for _, st := range l.Stops {
			r.stops[st] = true
		}
		r.edges = c.s.LineEdges(name)
	} else if e := c.s.Edge(name); e != nil {
		r.edges = []*scene.Edge{e}
	} else {
		return r, false
	}
	for _, e := range r.edges {
		r.stops[e.From], r.stops[e.To] = true, true
	}
	return r, true
}

func (c *checker) paths(edges []*scene.Edge) []geom.Polyline {
	var out []geom.Polyline
	for _, e := range edges {
		if p := c.s.EdgePath(e); len(p) > 1 {
			out = append(out, p)
		}
	}
	return out
}

// assertList checks assertions and returns each one's outcome; the
// problems also go to c.out.
func (c *checker) assertList(as []scene.Assertion) []Outcome {
	out := make([]Outcome, len(as))
	for i, a := range as {
		n := len(c.out)
		c.assertion(a)
		origin := a.Origin
		if origin == "" {
			origin = scene.OriginSpec
		}
		out[i] = Outcome{Source: a.Source, Kind: a.Kind, Origin: origin, OK: len(c.out) == n}
		if len(c.out) > n {
			out[i].Problems = append([]Problem(nil), c.out[n:]...)
		}
	}
	return out
}

// assertion checks one assertion.
func (c *checker) assertion(a scene.Assertion) {
	laid := c.s.Laidout()
	for range 1 {
		subject := a.Source
		bad := func(format string, args ...any) { c.add(Error, CodeAssertInvalid, subject, format, args...) }
		fail := func(format string, args ...any) { c.add(Error, CodeAssertFailed, subject, format, args...) }
		switch a.Kind {
		case "exists":
			if len(a.Args) != 1 {
				bad("wants exists:NODE")
				continue
			}
			if len(c.findNodes(a.Args[0])) == 0 {
				fail("no node %q", a.Args[0])
			}
		case "on", "not-via":
			if a.Kind == "not-via" && len(a.Args) == 1 {
				n := c.findNode(a.Args[0])
				if n == nil {
					bad("no node %q", a.Args[0])
					continue
				}
				if !laid {
					continue
				}
				for _, e := range c.s.Edges {
					if e.From == n.ID || e.To == n.ID {
						continue
					}
					if p := c.s.EdgePath(e); p.LengthIn(core(n)) > 1 {
						fail("edge %s runs through %s", e.ID, a.Args[0])
					}
				}
				continue
			}
			if len(a.Args) != 2 {
				bad("wants %s:LINE:NODE", a.Kind)
				continue
			}
			r, ok := c.findRoute(a.Args[0])
			if !ok {
				bad("no line or edge %q", a.Args[0])
				continue
			}
			ns := c.findNodes(a.Args[1])
			if len(ns) == 0 {
				bad("no node %q", a.Args[1])
				continue
			}
			if a.Kind == "on" {
				var n *scene.Node
				for _, x := range ns {
					if r.stops[x.ID] {
						n = x
						break
					}
				}
				if n == nil {
					fail("%s is not a stop of %s", a.Args[1], a.Args[0])
					continue
				}
				if laid && !c.reaches(r.edges, n) {
					fail("the drawn route of %s does not reach %s", a.Args[0], a.Args[1])
				}
				continue
			}
			stops := false
			for _, n := range ns {
				stops = stops || r.stops[n.ID]
			}
			if stops {
				fail("%s stops at %s", a.Args[0], a.Args[1])
				continue
			}
			if laid {
			through:
				for _, p := range c.paths(r.edges) {
					for _, n := range ns {
						if p.LengthIn(core(n)) > 1 {
							fail("the drawn route of %s runs through %s", a.Args[0], a.Args[1])
							break through
						}
					}
				}
			}
		case "connects":
			if len(a.Args) != 1 {
				bad("wants connects:GROUP")
				continue
			}
			g := c.s.Group(a.Args[0])
			if g == nil {
				bad("no group %q", a.Args[0])
				continue
			}
			members := c.s.AllMembers(g)
			if len(members) == 0 {
				fail("group %s has no nodes", g.ID)
				continue
			}
			if g.Kind == "hub" {
				c.hubJoins(g, members, laid, fail)
				continue
			}
			if apart := c.unjoined(members); len(apart) > 0 {
				fail("not joined to %s: %s", members[0], strings.Join(apart, ", "))
			}
			if laid && g.Visible() && !g.Bounds.Empty() {
				for _, m := range members {
					if n := c.s.Node(m); n != nil && !g.Bounds.ContainsRect(n.Bounds()) {
						fail("node %s lies outside the group's box", m)
					}
				}
			}
		case "terminus":
			c.terminus(a, laid, bad, fail)
		case "only":
			c.only(a, bad, fail)
		case "water", "area":
			c.named(a, laid, bad, fail)
		case "legend":
			c.legend(a, laid, bad, fail)
		case "in":
			c.in(a, laid, bad, fail)
		default:
			if !c.styleAssertion(a, laid, bad, fail) && !c.centreAssertion(a, laid, bad, fail) && !c.regionAssertion(a, laid, bad, fail) {
				c.add(Error, CodeAssertUnknown, subject, "unknown assertion kind %q", a.Kind)
			}
		}
	}
}

// unjoined returns the members not reachable from the first one over
// edges whose both ends are members (direction ignored), the edges the
// drawing leaves out included: they join what they join.
func (c *checker) unjoined(members []string) []string {
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
	}
	adj := map[string][]string{}
	edges := c.s.Edges
	for _, o := range c.s.Omitted { // left out of the drawing, still joined
		edges = append(edges[:len(edges):len(edges)], o.Edge)
	}
	for _, e := range edges {
		if in[e.From] && in[e.To] {
			adj[e.From] = append(adj[e.From], e.To)
			adj[e.To] = append(adj[e.To], e.From)
		}
	}
	seen := map[string]bool{members[0]: true}
	queue := []string{members[0]}
	for len(queue) > 0 {
		m := queue[0]
		queue = queue[1:]
		for _, o := range adj[m] {
			if !seen[o] {
				seen[o] = true
				queue = append(queue, o)
			}
		}
	}
	var out []string
	for _, m := range members {
		if !seen[m] {
			out = append(out, m)
		}
	}
	return out
}

// reaches reports whether the drawn route of the edges comes within 2 pt
// of n's box, arrowhead tips included (Graphviz stops a route short of
// the node to leave room for the arrowhead).
func (c *checker) reaches(edges []*scene.Edge, n *scene.Node) bool {
	box := n.Bounds().Inset(-2)
	for _, e := range edges {
		p := c.s.EdgePath(e)
		if p.LengthIn(box) > 0 {
			return true
		}
		pts := append([]geom.Point(nil), p...)
		for _, tip := range []*geom.Point{e.HeadEnd, e.TailEnd} {
			if tip != nil {
				pts = append(pts, *tip)
			}
		}
		for _, q := range pts {
			if box.Contains(q) {
				return true
			}
		}
	}
	return false
}

// in checks in:THING:PLACE.
func (c *checker) in(a scene.Assertion, laid bool, bad, fail report) {
	if len(a.Args) != 2 {
		bad("wants in:THING:PLACE")
		return
	}
	thing, place := a.Args[0], a.Args[1]
	s := c.s
	var box *scene.Group
	var area *scene.Area
	for _, g := range s.Groups {
		if g.Kind == "box" && (g.ID == place || (g.Label != nil && strings.TrimSpace(g.Label.Text) == place)) {
			box = g
			break
		}
	}
	if box == nil {
		for _, ar := range s.Areas {
			if ar.ID == place || ar.Name == place {
				area = ar
				break
			}
		}
	}
	if box == nil && area == nil {
		bad("no box or area %q", place)
		return
	}
	// An item of a box: listed in it (and so drawn inside it).
	itemOf := func(g *scene.Group) bool {
		for _, it := range g.Items {
			if strings.TrimSpace(it) == thing {
				return true
			}
		}
		return false
	}
	if box != nil && itemOf(box) {
		if laid && box.Body != nil && box.Body.Placed && !box.Bounds.ContainsRect(box.Body.Box.Inset(0.5)) {
			fail("%s is listed in %s, but its text runs out of the box", thing, place)
		}
		return
	}
	nodes := c.findNodes(thing)
	var pts []geom.Point
	for _, n := range nodes {
		if n.Positioned {
			pts = append(pts, n.Pos)
		}
	}
	if len(nodes) == 0 {
		if ar := s.Area(thing); ar != nil && ar.Anchor != nil {
			pts = append(pts, *ar.Anchor)
			nodes = append(nodes, nil)
		}
	}
	if len(nodes) == 0 {
		for _, g := range s.Groups {
			if g.Kind == "box" && itemOf(g) {
				fail("%s is listed in %s, not in %s", thing, g.ID, place)
				return
			}
		}
		bad("no station, note or item %q", thing)
		return
	}
	if !laid {
		return
	}
	for _, p := range pts {
		switch {
		case box != nil && !box.Bounds.Contains(p):
			fail("%s lies outside the box %s", thing, place)
			return
		case area != nil && len(area.Rings) > 0 && !area.Contains(p):
			fail("%s lies outside %s", thing, place)
			return
		}
	}
}

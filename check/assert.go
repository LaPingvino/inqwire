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
	"connects:GROUP — the group's nodes are joined by edges among themselves and, once laid out, lie inside its box",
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

func (c *checker) assertions() {
	laid := c.s.Laidout()
	for _, a := range c.s.Assertions {
		subject := a.Source
		bad := func(format string, args ...any) { c.add(Error, CodeAssertInvalid, subject, format, args...) }
		fail := func(format string, args ...any) { c.add(Error, CodeAssertFailed, subject, format, args...) }
		switch a.Kind {
		case "exists":
			if len(a.Args) != 1 {
				bad("wants exists:NODE")
				continue
			}
			if c.findNode(a.Args[0]) == nil {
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
			n := c.findNode(a.Args[1])
			if n == nil {
				bad("no node %q", a.Args[1])
				continue
			}
			if a.Kind == "on" {
				if !r.stops[n.ID] {
					fail("%s is not a stop of %s", a.Args[1], a.Args[0])
					continue
				}
				if laid && !c.reaches(r.edges, n) {
					fail("the drawn route of %s does not reach %s", a.Args[0], a.Args[1])
				}
				continue
			}
			if r.stops[n.ID] {
				fail("%s stops at %s", a.Args[0], a.Args[1])
				continue
			}
			if laid {
				for _, p := range c.paths(r.edges) {
					if p.LengthIn(core(n)) > 1 {
						fail("the drawn route of %s runs through %s", a.Args[0], a.Args[1])
						break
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
		default:
			c.add(Error, CodeAssertUnknown, subject, "unknown assertion kind %q", a.Kind)
		}
	}
}

// unjoined returns the members not reachable from the first one over
// edges whose both ends are members (direction ignored).
func (c *checker) unjoined(members []string) []string {
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
	}
	adj := map[string][]string{}
	for _, e := range c.s.Edges {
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

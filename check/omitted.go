package check

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inqwire/scene"
)

// omittedShown is how many omitted edges a note names by example.
const omittedShown = 3

// omitted notes the edges the drawing leaves out (Scene.Omitted), one
// note per reason, with how many, a few by name, and the property that
// draws them: nothing is left out silently.
func (c *checker) omitted() {
	c.hubs()
	implied := c.s.OmittedBy(scene.OmitImplied)
	if len(implied) == 0 {
		return
	}
	var ex []string
	for _, o := range implied {
		if len(ex) == omittedShown {
			ex = append(ex, "…")
			break
		}
		x := fmt.Sprintf("%s → %s", c.boxName(o.Edge.From), c.boxName(o.Edge.To))
		if o.Via != "" {
			x += " via " + c.boxName(o.Via)
		}
		ex = append(ex, x)
	}
	total := len(c.s.Edges) + len(c.s.Omitted)
	c.add(Info, CodeEdgesOmitted, "implied",
		"%d of %d %s, each implied by a longer path that is (%s): what leads to what still reads, which of those are also direct does not; graph.reduce = 0, or reduce=false on the graph, draws them",
		len(implied), total, scene.Plural(len(implied), "edges is not drawn", "edges are not drawn"), strings.Join(ex, ", "))
}

// hubs notes each hub whose edges in are left out (graph.hub).
func (c *checker) hubs() {
	count := map[string]int{}
	var order []string
	for _, o := range c.s.OmittedBy(scene.OmitHub) {
		if count[o.Edge.To] == 0 {
			order = append(order, o.Edge.To)
		}
		count[o.Edge.To]++
	}
	for _, h := range order {
		c.add(Info, CodeEdgesOmitted, c.boxName(h),
			"%d %s into %s %s not drawn: it is a hub, and its name says how many; graph.hub = 0 draws them", count[h],
			scene.Plural(count[h], "edge", "edges"), c.boxName(h), scene.Plural(count[h], "is", "are"))
	}
}

// boxName is a node's name as a reader sees it: its label, else its ID.
func (c *checker) boxName(id string) string {
	if n := c.s.Node(id); n != nil && n.Label != nil && strings.TrimSpace(n.Label.Text) != "" {
		return strings.Join(strings.Fields(n.Label.Text), " ")
	}
	return id
}

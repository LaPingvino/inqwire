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
		"%d of %d edges are not drawn, each implied by a longer path that is (%s): what leads to what still reads, which of those are also direct does not; graph.reduce = 0, or reduce=false on the graph, draws them",
		len(implied), total, strings.Join(ex, ", "))
}

// boxName is a node's name as a reader sees it: its label, else its ID.
func (c *checker) boxName(id string) string {
	if n := c.s.Node(id); n != nil && n.Label != nil && strings.TrimSpace(n.Label.Text) != "" {
		return strings.Join(strings.Fields(n.Label.Text), " ")
	}
	return id
}

package scene

import "fmt"

// Graph transforms: what a drawing of a graph may leave out or draw
// otherwise so that it reads, in the graph's own terms. Each is chosen
// by a style property (graph.*) and each says what it left out
// (Scene.Omitted, reported by check as a note): a drawing loses data
// only when there is no other way, and says so.

// Omission is an edge the drawing leaves out, and why.
type Omission struct {
	Edge *Edge
	// Reason is the transform that left it out: OmitImplied.
	Reason string
	// Via is, for an implied edge, a node on a longer path from its
	// tail to its head that the drawing keeps.
	Via string
}

// Values of style property graph.reduce.
const (
	ReduceNever  = 0 // every edge drawn
	ReduceNeeded = 1 // when the type prints under the class's size every other way
	ReduceAlways = 2
)

// Reasons for an Omission.
const (
	// OmitImplied: the edge is implied by a longer path (transitive
	// reduction, graph.reduce).
	OmitImplied = "implied"
)


// Reduce leaves out of the drawing every edge of a directed scene that
// a longer path implies: an edge A→C where A also reaches C through
// some other node B. What can be reached from where is unchanged (the
// transitive reduction), so a dependency graph still says what depends
// on what, directly or not; it no longer says which dependencies are
// direct as well. Reduce leaves out only edges that carry nothing else:
// never an edge with a name (label, head or tail label), a port, a
// line, or a look of its own (a class, colour, width, dash, arrows or
// layer other than most edges have), never a self-loop or an edge on a
// cycle (both ends in one strongly connected part), and nothing in an
// undirected scene. Edges are judged in scene order and the outcome is
// the same whatever the order of the nodes. The edges left out move
// from Edges to Omitted, in their order; Reduce returns how many.
func (s *Scene) Reduce() int {
	if !s.Directed || len(s.Edges) < 3 {
		return 0
	}
	idx := map[string]int{}
	for i, n := range s.Nodes {
		idx[n.ID] = i
	}
	for _, e := range s.Edges { // edges to nodes declared nowhere else
		for _, id := range []string{e.From, e.To} {
			if _, ok := idx[id]; !ok {
				idx[id] = len(idx)
			}
		}
	}
	n := len(idx)
	out := make([][]int, n) // successors, in edge order
	for _, e := range s.Edges {
		if e.From != e.To {
			out[idx[e.From]] = append(out[idx[e.From]], idx[e.To])
		}
	}
	// reach[u] holds every node reachable from u by one edge or more
	words := (n + 63) / 64
	reach := make([][]uint64, n)
	has := func(u, v int) bool { return reach[u][v/64]&(1<<(uint(v)%64)) != 0 }
	for u := 0; u < n; u++ {
		r := make([]uint64, words)
		stack := append([]int(nil), out[u]...)
		for len(stack) > 0 {
			v := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if r[v/64]&(1<<(uint(v)%64)) != 0 {
				continue
			}
			r[v/64] |= 1 << (uint(v) % 64)
			stack = append(stack, out[v]...)
		}
		reach[u] = r
	}
	same := func(u, v int) bool { return u == v || (has(u, v) && has(v, u)) }
	look := plainLook(s)
	var keep []*Edge
	var omitted []Omission
	for _, e := range s.Edges {
		u, v := idx[e.From], idx[e.To]
		via := ""
		if reducible(s, e, look) && !same(u, v) {
			// a path u → … → x → w → … → v with x in u's part and w in
			// neither u's part nor v's: the edge is implied
			for x := 0; x < n && via == ""; x++ {
				if !same(u, x) {
					continue
				}
				for _, w := range out[x] {
					if !same(w, u) && !same(w, v) && has(w, v) {
						via = s.idOf(idx, w)
						break
					}
				}
			}
		}
		if via == "" {
			keep = append(keep, e)
			continue
		}
		omitted = append(omitted, Omission{Edge: e, Reason: OmitImplied, Via: via})
	}
	s.Edges = keep
	s.Omitted = append(s.Omitted, omitted...)
	return len(omitted)
}

// idOf is the ID of the node at index i of idx.
func (s *Scene) idOf(idx map[string]int, i int) string {
	if i < len(s.Nodes) {
		return s.Nodes[i].ID
	}
	best := ""
	for id, j := range idx { // an edge's end declared nowhere else: rare; any order finds the one
		if j == i {
			best = id
		}
	}
	return best
}

// edgeLook is what an edge looks like apart from its geometry.
type edgeLook struct {
	class, stroke, arrow, arrowTail, layer, dash string
	width                                        float64
}

func lookOf(e *Edge) edgeLook {
	return edgeLook{class: e.Class, stroke: e.Style.Stroke, arrow: e.Style.Arrow, arrowTail: e.Style.ArrowTail,
		layer: e.Layer, dash: fmt.Sprint(e.Style.Dash), width: e.Style.StrokeWidth}
}

// plainLook is the look most of the scene's edges have (the first seen
// of the most common), what an edge with no look of its own has.
func plainLook(s *Scene) edgeLook {
	count := map[edgeLook]int{}
	var best edgeLook
	for _, e := range s.Edges {
		l := lookOf(e)
		count[l]++
		if count[l] > count[best] {
			best = l
		}
	}
	return best
}

// reducible reports whether an edge carries nothing but its ends, so
// that a longer path says all it says.
func reducible(s *Scene, e *Edge, plain edgeLook) bool {
	if e.From == e.To || e.Line != "" || e.FromPort != "" || e.ToPort != "" {
		return false
	}
	for _, l := range []*Label{e.Label, e.HeadLabel, e.TailLabel} {
		if l != nil && l.Text != "" {
			return false
		}
	}
	if lookOf(e) != plain {
		return false
	}
	for k := range e.Extra {
		if !omittable[k] {
			return false
		}
	}
	return true
}

// omittable are the Extra keys an edge may carry and still be left out
// as implied: none that shape the layout (minlen, weight, constraint)
// or say something (a URL, a tooltip).
var omittable = map[string]bool{}

// OmittedBy are the scene's omissions for one reason.
func (s *Scene) OmittedBy(reason string) []Omission {
	var out []Omission
	for _, o := range s.Omitted {
		if o.Reason == reason {
			out = append(out, o)
		}
	}
	return out
}


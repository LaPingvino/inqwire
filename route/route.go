// Package route is InqWire's edge router. A layout engine (Graphviz)
// orders the ranks and places the nodes and group boxes; this package
// draws the edges between them again: around every node box and group
// title, crossing a group's frame only where an edge must, ports spread
// along node sides so arrowheads do not pile up, crossings kept down
// greedily, in one of three shapes (scene.Routing).
//
// How: the free space is cut into a grid by the lines of every
// obstacle's edges (grown by a clearance), every port and the middles
// between them. Each edge is a cheapest path on that grid (A*, with
// costs for length, bends, crossing an edge routed before, running
// along one and crossing a group frame), the shortest edges first,
// then each is routed again with all the others in place. Edges that
// share a grid line are moved apart (nudged) within the room they
// have. The orthogonal paths are the orthogonal shape; pulled taut
// past the obstacles they are the polyline shape; with their corners
// rounded, the spline shape.
//
// Floating point: every coordinate is snapped to 1/1024 pt and every
// cost is a whole number of 1/1024 pt (integers add exactly in any
// order), ties go by index, so every platform routes alike.
package route

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Distances, in canvas points.
const (
	// Clear is the room kept between a route and a node box or title.
	Clear = 4.0
	// ArrowLen is the length of an arrowhead (Graphviz's default).
	ArrowLen = 10.0
	// Sep is the distance between edges moved apart along one channel,
	// at most; a narrow channel packs them closer.
	Sep = 6.0
	// cornerMax is the largest radius of a rounded corner.
	cornerMax = 18.0
)

// Costs, per point of length or per event, in points.
const (
	costBend    = 8
	costCross   = 60
	costFrame   = 40
	costOverlap = 1 // per point run along an unrelated edge, per edge
	// A route is drawn towards the engine's: the engine ordered the
	// ranks' nodes and its long edges' slots to cross least, so a route
	// that keeps to the same channels inherits that order. Per point of
	// length across the ranks, a route guideScale points off the
	// engine's costs as much again, up to guideCap points off.
	guideScale = 24
	guideCap   = 120
)

// unit is how finely costs and coordinates are counted: 1/1024 pt.
const unit = 1024

func snap(x float64) float64 { return math.Round(float64(x*unit)) / unit }

func snapPt(p geom.Point) geom.Point { return geom.Pt(snap(p.X), snap(p.Y)) }

// Report says what Route did.
type Report struct {
	Routed int // edges routed by InqWire
	Kept   int // edges left as the engine routed them (self-loops, named ports, no path found)
}

// Route routes s's edges as s.Routing asks; a scene whose Routing keeps
// the engine's routes is left alone.
func Route(s *scene.Scene) Report {
	if !s.Routing.Own() || !s.Laidout() {
		return Report{}
	}
	r := newRouter(s)
	return r.run()
}

// Side is a side of a node box.
type side int

const (
	sideN side = iota
	sideE
	sideS
	sideW
)

// normal is the outward unit normal of a side.
func (d side) normal() geom.Point {
	switch d {
	case sideN:
		return geom.Pt(0, -1)
	case sideE:
		return geom.Pt(1, 0)
	case sideS:
		return geom.Pt(0, 1)
	}
	return geom.Pt(-1, 0)
}

// dir is the grid direction of the outward normal.
func (d side) dir() int {
	switch d {
	case sideN:
		return dirN
	case sideE:
		return dirE
	case sideS:
		return dirS
	}
	return dirW
}

// end is one end of a routed edge.
type end struct {
	node  int
	side  side
	port  geom.Point // on the node's outline
	stub  geom.Point // where the route leaves the port, off the box
	arrow bool       // an arrowhead is drawn here
}

// job is one edge to route.
type job struct {
	edge       int
	tail, head end
	path       []int         // grid vertices, tail stub first
	engine     geom.Polyline // the layout engine's route
	guide      []float64     // where engine runs at each grid line across the ranks (NaN: not there)
	pts        geom.Polyline
}

type router struct {
	s       *scene.Scene
	shape   string
	bundle  bool
	nodes   []geom.Rect // node boxes
	hard    []geom.Rect // node boxes and titles, grown by Clear
	titles  []geom.Rect
	frames  []geom.Rect
	jobs    []*job
	nodeIdx map[string]int
	g       *grid
	vert    bool // ranks lie one above the other
}

func newRouter(s *scene.Scene) *router {
	r := &router{s: s, shape: s.Routing.Shape, bundle: s.Routing.Bundle, nodeIdx: map[string]int{}}
	if r.shape == "" {
		r.shape = scene.RouteSpline
	}
	for i, n := range s.Nodes {
		r.nodeIdx[n.ID] = i
		b := snapRect(n.Bounds())
		r.nodes = append(r.nodes, b)
		r.hard = append(r.hard, b.Inset(-Clear))
	}
	for _, g := range s.Groups {
		if !g.Visible() || g.Bounds.Empty() || g.Kind == "hub" {
			continue
		}
		r.frames = append(r.frames, snapRect(g.Bounds))
		if t := label.TitleBand(g); !t.Empty() {
			t = snapRect(t)
			r.titles = append(r.titles, t)
			r.hard = append(r.hard, t.Inset(-Clear/2))
		}
	}
	return r
}

func snapRect(b geom.Rect) geom.Rect { return geom.Rect{Min: snapPt(b.Min), Max: snapPt(b.Max)} }

// run routes the edges.
func (r *router) run() Report {
	var rep Report
	s := r.s
	repair := s.Routing.Effective() == scene.RouterRepair
	vertical := r.vertical()
	var kept []int // edges a repair leaves as the engine routed them
	for i, e := range s.Edges {
		a, okA := r.nodeIdx[e.From]
		b, okB := r.nodeIdx[e.To]
		if !okA || !okB || a == b || e.FromPort != "" || e.ToPort != "" {
			rep.Kept++
			continue
		}
		if repair && !r.offends(e) {
			kept = append(kept, i)
			continue
		}
		st := s.EdgeStyle(e)
		head := st.Arrow
		if head == "" {
			head = "none"
			if s.Directed {
				head = "normal"
			}
		}
		j := &job{edge: i, engine: s.EdgePath(e)}
		j.tail = end{node: a, arrow: st.ArrowTail != "" && st.ArrowTail != "none"}
		j.head = end{node: b, arrow: head != "none"}
		j.tail.side, j.head.side = r.sides(a, b, vertical)
		r.jobs = append(r.jobs, j)
	}
	if len(r.jobs) == 0 {
		return rep // nothing to route: no grid
	}
	r.spread()
	r.g = newGrid(r)
	for _, i := range kept {
		r.g.keep(int32(-1-i), s.EdgePath(s.Edges[i]))
	}
	r.vert = vertical
	for _, j := range r.jobs {
		j.guide = r.g.guide(j.engine, vertical)
	}
	order := make([]int, len(r.jobs))
	for i := range order {
		order[i] = i
	}
	span := func(j *job) float64 {
		d := j.head.stub.Sub(j.tail.stub)
		return math.Abs(d.X) + math.Abs(d.Y)
	}
	sort.SliceStable(order, func(x, y int) bool { return span(r.jobs[order[x]]) < span(r.jobs[order[y]]) })
	for pass := 0; pass < 2; pass++ {
		for _, k := range order {
			j := r.jobs[k]
			if j.path != nil {
				r.g.use(k, j.path, -1)
			}
			if p := r.g.search(r, k); p != nil {
				j.path = p
			}
			if j.path != nil {
				r.g.use(k, j.path, 1)
			}
		}
	}
	for _, j := range r.jobs {
		if j.path == nil {
			rep.Kept++
			continue
		}
		j.pts = r.points(j)
	}
	r.nudge()
	for _, j := range r.jobs {
		if j.pts == nil {
			continue
		}
		r.finish(j)
		rep.Routed++
	}
	return rep
}

// vertical reports whether the layout's ranks run across the page,
// one above the other (top to bottom or bottom to top): a layered
// layout puts each rank's nodes on one line, so the nodes' centres
// then take fewer distinct heights than distinct places across. Ends
// then go on the top and bottom of nodes, unless both lie in one rank.
func (r *router) vertical() bool {
	xs, ys := map[float64]bool{}, map[float64]bool{}
	for _, b := range r.nodes {
		c := b.Center()
		xs[math.Round(c.X)] = true
		ys[math.Round(c.Y)] = true
	}
	return len(ys) <= len(xs)
}

// sides picks the sides an edge leaves its tail a and enters its head
// b by: across the ranks when they lie in different ranks, else the
// sides facing each other.
func (r *router) sides(a, b int, vertical bool) (side, side) {
	A, B := r.nodes[a], r.nodes[b]
	d := B.Center().Sub(A.Center())
	if vertical {
		if math.Abs(d.Y) > (A.H()+B.H())/2 {
			if d.Y > 0 {
				return sideS, sideN
			}
			return sideN, sideS
		}
		if d.X >= 0 {
			return sideE, sideW
		}
		return sideW, sideE
	}
	if math.Abs(d.X) > (A.W()+B.W())/2 {
		if d.X > 0 {
			return sideE, sideW
		}
		return sideW, sideE
	}
	if d.Y >= 0 {
		return sideS, sideN
	}
	return sideN, sideS
}

// offends reports whether an engine route runs through a node that is
// not one of its ends, or through a group's title (the edges repair
// reroutes).
func (r *router) offends(e *scene.Edge) bool {
	p := r.s.EdgePath(e)
	for i, n := range r.s.Nodes {
		if n.ID == e.From || n.ID == e.To {
			continue
		}
		c := r.nodes[i]
		switch n.Shape {
		case scene.Ellipse, scene.Circle, scene.DoubleCircle, scene.Point, scene.Diamond, scene.Capsule:
			c = geom.Centered(n.Pos, c.W()*0.7, c.H()*0.7)
		}
		if p.LengthIn(c.Inset(1)) > 1 {
			return true
		}
	}
	for _, t := range r.titles {
		if p.LengthIn(t) > 1 {
			return true
		}
	}
	return false
}

// spread gives each end its port: the ends on one side of a node are
// spread along it in the order of the nodes at their other ends, so
// that they do not cross on leaving, each port then put on the node's
// outline. Bundled, the ends on one side share its middle.
func (r *router) spread() {
	type ref struct {
		j    *job
		head bool
		key  float64
	}
	var bySide map[[2]int][]ref
	var keys [][2]int
	collect := func() {
		bySide, keys = map[[2]int][]ref{}, nil
		for _, j := range r.jobs {
			for _, h := range []bool{false, true} {
				e, o := &j.tail, &j.head
				if h {
					e, o = &j.head, &j.tail
				}
				oc := r.nodes[o.node].Center()
				key := oc.X
				if e.side == sideE || e.side == sideW {
					key = oc.Y
				}
				k := [2]int{e.node, int(e.side)}
				if _, ok := bySide[k]; !ok {
					keys = append(keys, k)
				}
				bySide[k] = append(bySide[k], ref{j, h, key})
			}
		}
		for _, k := range keys {
			refs := bySide[k]
			sort.SliceStable(refs, func(a, b int) bool { return refs[a].key < refs[b].key })
		}
	}
	collect()
	if !r.bundle {
		// A side with more ends than fit minPort apart spills the
		// outermost onto the sides beside it, as many either way.
		spilt := false
		for _, k := range keys {
			refs := bySide[k]
			sd := side(k[1])
			fit := 1 + int(usable(r.s.Nodes[k[0]], r.nodes[k[0]], sd)/minPort)
			extra := len(refs) - fit
			if extra <= 0 {
				continue
			}
			lowSide, highSide := sideW, sideE
			if sd == sideE || sd == sideW {
				lowSide, highSide = sideN, sideS
			}
			for i, rf := range refs {
				e := &rf.j.tail
				if rf.head {
					e = &rf.j.head
				}
				switch {
				case i < extra/2:
					e.side, spilt = lowSide, true
				case i >= len(refs)-(extra-extra/2):
					e.side, spilt = highSide, true
				}
			}
		}
		if spilt {
			collect()
		}
	}
	for _, k := range keys {
		refs := bySide[k]
		n := r.s.Nodes[k[0]]
		b := r.nodes[k[0]]
		sd := side(k[1])
		use := usable(n, b, sd)
		m := len(refs)
		for i, rf := range refs {
			t := 0.0
			if m > 1 && !r.bundle {
				t = float64(use*(float64(i)+0.5)/float64(m)) - use/2
			}
			e := &rf.j.tail
			if rf.head {
				e = &rf.j.head
			}
			e.port = outline(n, b, sd, t)
		}
	}
	for _, j := range r.jobs {
		for _, e := range []*end{&j.tail, &j.head} {
			e.port = snapPt(e.port)
			b := r.nodes[e.node]
			l := Clear
			if e.arrow {
				l = ArrowLen
			}
			switch e.side {
			case sideN:
				e.stub = geom.Pt(e.port.X, b.Min.Y-l)
			case sideS:
				e.stub = geom.Pt(e.port.X, b.Max.Y+l)
			case sideE:
				e.stub = geom.Pt(b.Max.X+l, e.port.Y)
			default:
				e.stub = geom.Pt(b.Min.X-l, e.port.Y)
			}
			e.stub = snapPt(e.stub)
		}
	}
}

// minPort is the least distance between two ports on one side.
const minPort = 5.0

// usable is the length of side sd of node n (box b) that ports spread
// along: a box's side less its corners, the middle of a round shape.
func usable(n *scene.Node, b geom.Rect, sd side) float64 {
	length := b.W()
	if sd == sideE || sd == sideW {
		length = b.H()
	}
	use := length - 2*math.Min(6, length/6)
	switch n.Shape {
	case scene.Ellipse, scene.Circle, scene.DoubleCircle:
		use = length * 0.6
	case scene.Diamond:
		use = length * 0.3
	case scene.Point:
		use = 0
	}
	return use
}

// outline is the point of node n's outline (box b) on side sd, offset
// t from the side's middle along it.
func outline(n *scene.Node, b geom.Rect, sd side, t float64) geom.Point {
	c := b.Center()
	a, h := b.W()/2, b.H()/2 // half the side's own length, half across
	along := geom.Pt(1, 0)
	if sd == sideE || sd == sideW {
		a, h = h, a
		along = geom.Pt(0, 1)
	}
	depth := h // from the centre to the outline, across the side
	switch n.Shape {
	case scene.Ellipse, scene.Circle, scene.DoubleCircle:
		if a > 0 {
			q := math.Min(math.Abs(t)/a, 1)
			depth = h * math.Sqrt(math.Max(0, 1-float64(q*q)))
		}
	case scene.Diamond:
		if a > 0 {
			depth = h * (1 - math.Min(math.Abs(t)/a, 1))
		}
	case scene.Point:
		depth = 0
	}
	return c.Add(along.Scale(t)).Add(sd.normal().Scale(depth))
}

// points is a routed path as a polyline: the tail port, its stub, the
// grid corners, the head's stub and port; straight runs merged.
func (r *router) points(j *job) geom.Polyline {
	g := r.g
	out := geom.Polyline{j.tail.port}
	for _, v := range j.path {
		p := g.pt(v)
		n := len(out)
		// merge straight runs, never past a stub (index 1) or a port
		if n >= 3 && collinear(out[n-2], out[n-1], p) {
			out[n-1] = p
			continue
		}
		out = append(out, p)
	}
	if out[len(out)-1] != j.head.stub {
		out = append(out, j.head.stub)
	}
	out = append(out, j.head.port)
	return out
}

func collinear(a, b, c geom.Point) bool {
	return (a.X == b.X && b.X == c.X) || (a.Y == b.Y && b.Y == c.Y)
}

// finish shapes a routed path and writes it into its edge.
func (r *router) finish(j *job) {
	e := r.s.Edges[j.edge]
	pts := j.pts
	// Polyline routes are pulled taut; so are the few a repair reroutes
	// in the spline shape, curves among the engine's curves.
	if r.shape == scene.RoutePolyline || r.shape == scene.RouteSpline && r.s.Routing.Effective() == scene.RouterRepair {
		pts = r.pull(j, pts)
	}
	// The arrowheads take the stubs: the route ends where they start.
	tail, head := pts[0], pts[len(pts)-1]
	body := pts
	e.TailEnd, e.HeadEnd = nil, nil
	if j.head.arrow && len(body) > 2 {
		body = body[:len(body)-1]
		e.HeadEnd = &head
	}
	if j.tail.arrow && len(body) > 2 {
		body = body[1:]
		e.TailEnd = &tail
	}
	if r.shape == scene.RouteSpline {
		e.Route = r.round(j, body)
	} else {
		e.Route = geom.Straight(body)
	}
	for _, l := range []*scene.Label{e.Label, e.HeadLabel, e.TailLabel} {
		if l != nil {
			l.Hint.HasOffset = false // the engine's place was beside its route
		}
	}
}

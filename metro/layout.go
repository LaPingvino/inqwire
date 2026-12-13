package metro

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Result says how the layout went.
type Result struct {
	Grid float64 // the grid spacing used, in points
	// Bends counts the corners in the lines' drawn routes before and
	// after the schematic optimisation (each stop-to-stop link that is not
	// at a multiple of 45° needs one).
	BendsBefore, Bends int
	Moves              int // station and chain moves the optimisation made
	Rounds             int // optimisation rounds run (at most 40)
	// Displacement and MaxDisplacement are the mean and the largest
	// distance a station moved from its projected position, in grid units.
	Displacement, MaxDisplacement float64
	// Untangled lists the stops moved before the schematic layout
	// because a line doubled back there in the given positions.
	Untangled []Untangled
}

// Earth radius in kilometres (equirectangular projection).
const earthKm = 6371.0

// Layout positions every node with a geographic position (or a pinned
// one), routes the edges, projects the areas and draws hub capsules
// around their members. The canvas must be set; the stations are fitted
// into it less the margin.
func Layout(s *scene.Scene, opt Options) (Result, error) {
	if opt.Margin <= 0 {
		opt.Margin = 24
	}
	if s.Canvas.Empty() {
		s.Canvas = geom.R(0, 0, 800, 600)
	}
	l := &layout{s: s, opt: opt, pinnedPos: map[string]geom.Point{}}
	for _, nd := range s.Nodes {
		if nd.Pinned && nd.Positioned {
			l.pinnedPos[nd.ID] = nd.Pos
		}
	}
	if err := l.project(); err != nil {
		return Result{}, err
	}
	l.centre, l.hasCentre = l.findCentre()
	l.expand()
	l.fit()
	l.graph()
	l.corridors()
	res := Result{}
	l.grid = l.chooseGrid()
	res.Grid = l.grid
	if opt.Schematic {
		if !opt.NoUntangle {
			l.untangle(&res)
		}
		l.schematic(&res)
	} else {
		for i, v := range l.verts {
			v.pos = l.p0[i]
		}
	}
	l.place()
	l.route(&res)
	l.areas()
	l.hubs()
	return res, nil
}

// vert is one place the layout moves: a station, or a hub with all its
// members.
type vert struct {
	nodes  []*scene.Node
	hub    *scene.Group
	pinned bool
	pos    geom.Point
}

// link is a stop-to-stop connection between two verts, with the lines
// over it.
type link struct {
	a, b  int
	lines []*scene.Line
	ferry bool // every line over it is a ferry: drawn straight, not optimised
	// context, for a context line's link, is the corridor it is drawn
	// beside: the other links joining its ends, in order from a.
	context []int
	edges   []*scene.Edge
	route   []geom.Point // octilinear polyline from a to b
}

type layout struct {
	s   *scene.Scene
	opt Options

	km    map[string]geom.Point // projected position of each node, km
	lat0  float64
	scale float64    // points per km
	off   geom.Point // drawing = km*scale + off

	verts  []*vert
	vertOf map[string]int // node ID -> vert
	p0     []geom.Point   // each vert's projected (and expanded) drawing position
	links  []*link
	linkOf map[[2]int]int
	grid   float64

	centre    geom.Point // of the expansion, in projected km, found once
	hasCentre bool
	pinnedPos map[string]geom.Point // drawing positions from the source
}

// toKm projects a WGS84 position (equirectangular, x scaled by
// cos(lat0)); y grows southwards.
func (l *layout) toKm(g scene.GeoPos) geom.Point {
	if l.opt.Plane {
		return geom.Pt(g.Lon, -g.Lat)
	}
	k := earthKm * math.Pi / 180
	return geom.Pt(g.Lon*k*math.Cos(l.lat0*math.Pi/180), -g.Lat*k)
}

func (l *layout) project() error {
	s := l.s
	// lat0 is the middle of the stations' latitudes, not their mean: a
	// station added inside the map leaves it, and so every position,
	// as it was (a mean moved them all a little, and a little is enough
	// to move a label somewhere else).
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, nd := range s.Nodes {
		if nd.Geo != nil {
			lo, hi = math.Min(lo, nd.Geo.Lat), math.Max(hi, nd.Geo.Lat)
		}
	}
	if lo > hi { // no stations: the regions' latitudes
		for _, a := range s.Areas {
			if a.Region {
				for _, gr := range a.GeoRings {
					for _, g := range gr {
						lo, hi = math.Min(lo, g.Lat), math.Max(hi, g.Lat)
					}
				}
			}
		}
	}
	if lo <= hi && !l.opt.Plane {
		l.lat0 = (lo + hi) / 2
	}
	l.km = map[string]geom.Point{}
	for _, nd := range s.Nodes {
		if nd.Geo != nil {
			l.km[nd.ID] = l.toKm(*nd.Geo)
		}
	}
	// Stations without a position go between their neighbours on a line,
	// evenly by stop count; repeat while that places more.
	for changed := true; changed; {
		changed = false
		for _, ln := range s.Lines {
			for i, id := range ln.Stops {
				if _, ok := l.km[id]; ok {
					continue
				}
				if nd := s.Node(id); nd != nil && nd.Pinned && nd.Positioned {
					continue
				}
				a, b := -1, -1
				for j := i - 1; j >= 0; j-- {
					if _, ok := l.km[ln.Stops[j]]; ok {
						a = j
						break
					}
				}
				for j := i + 1; j < len(ln.Stops); j++ {
					if _, ok := l.km[ln.Stops[j]]; ok {
						b = j
						break
					}
				}
				if a < 0 || b < 0 {
					continue
				}
				t := float64(i-a) / float64(b-a)
				pa, pb := l.km[ln.Stops[a]], l.km[ln.Stops[b]]
				l.km[id] = pa.Add(pb.Sub(pa).Scale(t))
				changed = true
			}
		}
	}
	var missing []string
	for _, nd := range s.Nodes {
		if _, ok := l.km[nd.ID]; !ok && (!nd.Pinned || !nd.Positioned) {
			missing = append(missing, nd.ID)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("no position for %s (give at, or put it on a line between stations that have one)", strings.Join(missing, ", "))
	}
	return nil
}

// expandCentre is the centre of the enlarged area, in km, as found
// before the expansion moved anything.
func (l *layout) expandCentre() (geom.Point, bool) { return l.centre, l.hasCentre }

// findCentre finds the expansion's centre: a position, a station or a
// hub (its members' mean).
func (l *layout) findCentre() (geom.Point, bool) {
	e := l.opt.Expand
	if e == nil || e.Factor <= 0 || e.Radius <= 0 {
		return geom.Point{}, false
	}
	if e.At != nil {
		return l.toKm(*e.At), true
	}
	for _, nd := range l.s.Nodes {
		if nd.ID == e.Centre || (nd.XLabel != nil && nd.XLabel.Lines()[0] == e.Centre) {
			if p, ok := l.km[nd.ID]; ok {
				return p, true
			}
		}
	}
	for _, g := range l.s.Groups {
		if g.ID == e.Centre || (g.Label != nil && g.Label.Lines()[0] == e.Centre) {
			var sum geom.Point
			k := 0
			for _, m := range g.Members {
				if p, ok := l.km[m]; ok {
					sum = sum.Add(p)
					k++
				}
			}
			if k > 0 {
				return sum.Scale(1 / float64(k)), true
			}
		}
	}
	return geom.Point{}, false
}

// warpKm applies the centre expansion to a point in km.
func (l *layout) warpKm(p geom.Point) geom.Point {
	c, ok := l.expandCentre()
	if !ok {
		return p
	}
	e := l.opt.Expand
	d := p.Sub(c)
	r := d.Len()
	if r == 0 {
		return p
	}
	var r2 float64
	if r <= e.Radius {
		r2 = r * e.Factor
	} else {
		outer := e.Outer
		if outer <= 0 {
			outer = 1
		}
		r2 = float64(e.Radius*e.Factor) + float64((r-e.Radius)*outer)
	}
	return c.Add(d.Scale(r2 / r))
}

func (l *layout) expand() {
	if _, ok := l.expandCentre(); !ok {
		return
	}
	for id, p := range l.km {
		l.km[id] = l.warpKm(p)
	}
}

// fit scales and centres the stations into the canvas less the margin.
func (l *layout) fit() {
	var b geom.Rect
	first := true
	for _, p := range l.km {
		r := geom.Rect{Min: p, Max: p}
		if first {
			b, first = r, false
		} else {
			b = geom.Rect{Min: geom.Pt(math.Min(b.Min.X, p.X), math.Min(b.Min.Y, p.Y)),
				Max: geom.Pt(math.Max(b.Max.X, p.X), math.Max(b.Max.Y, p.Y))}
		}
	}
	if rb, ok := l.regionExtent(); ok {
		if first {
			b = rb
		} else {
			b = geom.Rect{Min: geom.Pt(math.Min(b.Min.X, rb.Min.X), math.Min(b.Min.Y, rb.Min.Y)),
				Max: geom.Pt(math.Max(b.Max.X, rb.Max.X), math.Max(b.Max.Y, rb.Max.Y))}
		}
	}
	// (a margin wider than half the canvas would turn the box inside
	// out, and the map with it: the centre is the least it keeps)
	inner := keepIn(l.s.Canvas, l.opt.Margin)
	w, h := b.W(), b.H()
	sx, sy := math.Inf(1), math.Inf(1)
	if w > 0 {
		sx = inner.W() / w
	}
	if h > 0 {
		sy = inner.H() / h
	}
	l.scale = math.Min(sx, sy)
	if math.IsInf(l.scale, 1) {
		l.scale = 1
	}
	c := b.Center()
	l.off = inner.Center().Sub(c.Scale(l.scale))
}

// toPage maps a geographic position to the page (projection, expansion,
// fit).
func (l *layout) toPage(g scene.GeoPos) geom.Point {
	return l.warpKm(l.toKm(g)).Scale(l.scale).Add(l.off)
}

// graph builds the verts (hubs collapsed to one) and the links.
func (l *layout) graph() {
	s := l.s
	l.vertOf = map[string]int{}
	for _, g := range s.Groups {
		if g.Kind != "hub" {
			continue
		}
		v := &vert{hub: g}
		for _, m := range g.Members {
			if nd := s.Node(m); nd != nil {
				if _, taken := l.vertOf[m]; taken {
					continue
				}
				v.nodes = append(v.nodes, nd)
				l.vertOf[m] = len(l.verts)
			}
		}
		if len(v.nodes) > 0 {
			l.verts = append(l.verts, v)
		}
	}
	for _, nd := range s.Nodes {
		if _, ok := l.vertOf[nd.ID]; ok {
			continue
		}
		l.vertOf[nd.ID] = len(l.verts)
		l.verts = append(l.verts, &vert{nodes: []*scene.Node{nd}})
	}
	l.p0 = make([]geom.Point, len(l.verts))
	for i, v := range l.verts {
		var sum geom.Point
		k := 0
		for _, nd := range v.nodes {
			if nd.Pinned && nd.Positioned {
				// A drawing position from the source wins.
				sum, k, v.pinned = nd.Pos, 1, true
				break
			}
			if nd.Pinned {
				v.pinned = true
			}
			sum = sum.Add(l.km[nd.ID].Scale(l.scale).Add(l.off))
			k++
		}
		l.p0[i] = sum.Scale(1 / float64(k))
	}
	l.linkOf = map[[2]int]int{}
	for _, e := range s.Edges {
		a, oka := l.vertOf[e.From]
		b, okb := l.vertOf[e.To]
		if !oka || !okb || a == b {
			continue
		}
		key := [2]int{min(a, b), max(a, b)}
		ln := s.Line(e.Line)
		k, ok := l.linkOf[key]
		if !ok {
			k = len(l.links)
			l.linkOf[key] = k
			l.links = append(l.links, &link{a: key[0], b: key[1], ferry: true})
		}
		lk := l.links[k]
		lk.edges = append(lk.edges, e)
		if ln != nil {
			has := false
			for _, x := range lk.lines {
				has = has || x == ln
			}
			if !has {
				lk.lines = append(lk.lines, ln)
			}
			if ln.Mode != "ferry" {
				lk.ferry = false
			}
		} else {
			lk.ferry = false
		}
	}
}

// chooseGrid picks the grid spacing: given, or half the shorter
// quartile of link lengths, but never less than room for a line of text
// between two stations (2.2 times the default font size) nor 14 pt.
func (l *layout) chooseGrid() float64 {
	if l.opt.Grid > 0 {
		return l.opt.Grid
	}
	var lens []float64
	for _, lk := range l.links {
		if !lk.free() {
			lens = append(lens, l.p0[lk.a].Dist(l.p0[lk.b]))
		}
	}
	if len(lens) == 0 {
		return 16
	}
	sortFloats(lens)
	g := lens[len(lens)/4] * 0.5
	fs := l.s.Default.FontSize
	if fs <= 0 {
		fs = 9
	}
	return math.Max(g, math.Max(14, 2.2*fs))
}

// place writes the verts' positions into their nodes: a station at its
// vert, hub members side by side along the capsule.
func (l *layout) place() {
	for _, v := range l.verts {
		if v.hub == nil {
			nd := v.nodes[0]
			if !nd.Pinned || !nd.Positioned {
				nd.Pos = v.pos
			}
			nd.Positioned = true
			continue
		}
		axis := l.hubAxis(v)
		k := len(v.nodes)
		step := hubStep(v.nodes)
		// Members in their geographic order along the capsule.
		nodes := append([]*scene.Node(nil), v.nodes...)
		along := func(nd *scene.Node) float64 {
			p, ok := l.km[nd.ID]
			if !ok {
				return 0
			}
			return float64(p.X*axis.X) + float64(p.Y*axis.Y)
		}
		sort.SliceStable(nodes, func(i, j int) bool { return along(nodes[i]) < along(nodes[j]) })
		for i, nd := range nodes {
			off := (float64(i) - float64(k-1)/2) * step
			nd.Pos = v.pos.Add(axis.Scale(off))
			nd.Positioned = true
		}
		v.pos = v.pos.Add(keepOnCanvas(l.s.Canvas, nodes)) // (the routes meet it there)
		l.keepPinnedMember(v)
	}
}

// keepOnCanvas moves a hub's members together, as little as it takes,
// so that each lies wholly on canvas c (a hub at the canvas edge spread
// along it), and returns the move; a hub wider than the canvas stays.
func keepOnCanvas(c geom.Rect, nodes []*scene.Node) geom.Point {
	var b geom.Rect
	for i, nd := range nodes {
		if i == 0 {
			b = nd.Bounds()
		} else {
			b = b.Union(nd.Bounds())
		}
	}
	shift := func(lo, hi, min, max float64) float64 {
		switch {
		case hi-lo > max-min:
			return 0
		case lo < min:
			return min - lo
		case hi > max:
			return max - hi
		}
		return 0
	}
	d := geom.Pt(shift(b.Min.X, b.Max.X, c.Min.X, c.Max.X), shift(b.Min.Y, b.Max.Y, c.Min.Y, c.Max.Y))
	if d != (geom.Point{}) {
		for _, nd := range nodes {
			nd.Pos = nd.Pos.Add(d)
		}
	}
	return d
}

// keepPinnedMember moves a hub's members together so that a member
// pinned to a drawing position stays exactly there.
func (l *layout) keepPinnedMember(v *vert) {
	for _, nd := range v.nodes {
		if p, ok := l.pinnedPos[nd.ID]; ok {
			d := p.Sub(nd.Pos)
			for _, m := range v.nodes {
				m.Pos = m.Pos.Add(d)
			}
			return
		}
	}
}

// vertReach is how far a vert's stations reach from its centre: a
// station's marker as it is drawn, grown for the lines it carries
// (sizeStations: two lines make a 12 pt marker 14 pt), else half the
// hub's largest member (spread along its capsule afterwards, and kept
// on the canvas there: place).
func (l *layout) vertReach(i int) float64 {
	if l.verts[i].hub == nil && len(l.verts[i].nodes) > 0 {
		// its marker as sizeStations will draw it, grown for its lines
		return l.markerSize(i, l.bundleReach(i)) / 2
	}
	m := 0.0
	for _, nd := range l.verts[i].nodes {
		m = math.Max(m, math.Max(nd.Size.X, nd.Size.Y))
	}
	return m / 2
}

// hubStep is the distance between members along a capsule.
func hubStep(nodes []*scene.Node) float64 {
	m := 0.0
	for _, nd := range nodes {
		m = math.Max(m, math.Max(nd.Size.X, nd.Size.Y))
	}
	return m + 3
}

// hubAxis is the direction members are spread along: the hub's Orient,
// or across the direction most of its links take.
func (l *layout) hubAxis(v *vert) geom.Point {
	switch v.hub.Orient {
	case "horizontal":
		return geom.Pt(1, 0)
	case "vertical":
		return geom.Pt(0, 1)
	}
	self := l.vertOf[v.nodes[0].ID]
	var horiz, vert float64
	for _, lk := range l.links {
		if lk.a != self && lk.b != self {
			continue
		}
		o := lk.b
		if o == self {
			o = lk.a
		}
		d := l.verts[o].pos.Sub(v.pos)
		horiz += math.Abs(d.X)
		vert += math.Abs(d.Y)
	}
	if horiz > vert {
		return geom.Pt(0, 1) // links run east–west: members stacked north–south
	}
	return geom.Pt(1, 0)
}

// hubs sets each hub's capsule around its members.
func (l *layout) hubs() {
	for _, g := range l.s.Groups {
		if g.Kind != "hub" {
			continue
		}
		var b geom.Rect
		for _, m := range g.Members {
			if nd := l.s.Node(m); nd != nil && nd.Positioned {
				b = b.Union(nd.Bounds())
			}
		}
		g.Bounds = b.Inset(-2.5)
	}
}

func sortFloats(xs []float64) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}

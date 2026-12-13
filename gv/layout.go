package gv

import (
	"context"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/goccy/go-graphviz"
	"github.com/goccy/go-graphviz/cgraph"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/route"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// mu serialises every call into Graphviz: go-graphviz runs one
// WebAssembly module for the whole process, which is not safe for
// concurrent use. Parse and Layout (and so Engine and Draw) hold it, so
// a host may call them from any goroutine; DOT work then runs one call
// at a time, maps beside it in parallel.
var mu sync.Mutex

// Engines are the Graphviz layout engines Layout accepts.
var Engines = []string{"dot", "neato", "fdp", "sfdp", "circo", "twopi", "osage", "patchwork"}

// Options tune Layout and Draw.
type Options struct {
	Engine   string        // one of Engines; "" for dot, or the graph's own layout attribute
	Measurer text.Measurer // nil for text.Default
	Solve    label.Options // passed to the label solver by Draw
	// Target is the frame the diagram is drawn for; Draw sets the
	// scene's Target and the Scale that fits the laid-out diagram into
	// it, and the checks warn when its text then prints too small
	// (text_too_small). Graphviz lays the diagram out at its own size.
	Target scene.Target
}

// Node padding around an inside label, in points.
const (
	padX = 8
	padY = 4
)

// Layout lays s out with Graphviz and writes positions back into it:
// node centres and sizes, edge routes and arrow ends, group boxes, the
// canvas, and Graphviz's edge-label positions as hints for the solver.
// Node sizes come from the Measurer, sent to Graphviz as fixed sizes, so
// the caller's font metrics decide how big a node is, not Graphviz's.
func Layout(ctx context.Context, s *scene.Scene, opt Options) error {
	label.Measure(s, opt.Measurer)
	sizeNodes(s)
	engine := opt.Engine
	if engine == "" {
		engine = s.Extra[dot.Prefix+"layout"]
	}
	if engine == "" {
		engine = "dot"
	}
	known := false
	for _, e := range Engines {
		known = known || e == engine
	}
	if !known {
		return fmt.Errorf("unknown layout engine %q (have %s)", engine, strings.Join(Engines, ", "))
	}
	src := dot.Bytes(s, dot.Options{Layout: true})
	if err := ctx.Err(); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil { // cancelled while waiting
		return err
	}
	gz, err := graphviz.New(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	gz.SetLayout(graphviz.Layout(engine))
	g, err := graphviz.ParseBytes(src)
	if err != nil {
		return fmt.Errorf("graphviz: %w", err)
	}
	defer func() { _ = g.Close() }()
	if err := gz.Render(ctx, g, graphviz.XDOT, io.Discard); err != nil {
		return fmt.Errorf("graphviz: %w", err)
	}
	return readBack(s, g)
}

// sizeNodes gives every node a size that holds its inside label, at least
// Graphviz's default 0.75×0.5 inch, and at least the size the source asked
// for; a source size with fixedsize=true is kept as it is.
func sizeNodes(s *scene.Scene) {
	for _, n := range s.Nodes {
		if fs := n.Extra[dot.Prefix+"fixedsize"]; (fs == "true" || fs == "shape") && n.Size.X > 0 {
			continue
		}
		var w, h float64
		if n.Label != nil && n.Label.Text != "" {
			w, h = n.Label.Size.X+2*padX, n.Label.Size.Y+2*padY
		}
		minW, minH := 54.0, 36.0
		switch n.Shape {
		case scene.Ellipse:
			w, h = w*math.Sqrt2, h*math.Sqrt2
		case scene.Circle, scene.DoubleCircle:
			d := geom.Pt(w, h).Len()
			if n.Shape == scene.DoubleCircle {
				d += 8
			}
			w, h = d, d
			minW, minH = 36, 36
		case scene.Diamond:
			w, h = w*1.7, h*1.7
		case scene.Point:
			w, h = 0, 0
			minW, minH = 3.6, 3.6
		case scene.Plain:
			minW, minH = 0, 0
		}
		n.Size = geom.Pt(max(w, minW, n.Size.X), max(h, minH, n.Size.Y))
	}
}

func readBack(s *scene.Scene, g *cgraph.Graph) error {
	bb, ok := rect(g.GetStr("bb"))
	if !ok {
		return fmt.Errorf("graphviz returned no bounding box")
	}
	top := bb.Max.Y // Graphviz y is up: scene y = top - y
	flip := func(x, y float64) geom.Point { return geom.Pt(x, top-y) }
	s.Canvas = geom.R(bb.Min.X, 0, bb.W(), bb.H())
	s.CanvasFixed = false

	n, err := g.FirstNode()
	for n != nil && err == nil {
		id, _ := n.Name()
		if node := s.Node(id); node != nil {
			if x, y, ok := points(n.GetStr("pos")); ok {
				node.Pos, node.Positioned = flip(x, y), true
			}
			w, _ := strconv.ParseFloat(n.GetStr("width"), 64)
			h, _ := strconv.ParseFloat(n.GetStr("height"), 64)
			if w > 0 && h > 0 {
				node.Size = geom.Pt(w*72, h*72)
			}
		}
		e, eerr := g.FirstOut(n)
		for e != nil && eerr == nil {
			if i, err := strconv.Atoi(e.GetStr("iw_id")); err == nil && i >= 0 && i < len(s.Edges) {
				edge := s.Edges[i]
				edge.Route, edge.HeadEnd, edge.TailEnd = spline(e.GetStr("pos"), flip)
				if edge.Label != nil {
					if x, y, ok := points(e.GetStr("lp")); ok {
						edge.Label.Hint.Offset, edge.Label.Hint.HasOffset = flip(x, y), true
					}
				}
			}
			e, eerr = g.NextOut(e)
		}
		n, err = g.NextNode(n)
	}
	if err != nil {
		return err
	}
	return readGroups(s, g, flip, 0)
}

func readGroups(s *scene.Scene, g *cgraph.Graph, flip func(x, y float64) geom.Point, depth int) error {
	if depth > 64 {
		return nil
	}
	sg, err := g.FirstSubGraph()
	for sg != nil && err == nil {
		if grp := s.Group(sg.GetStr("iw_id")); grp != nil {
			if r, ok := rect(sg.GetStr("bb")); ok && grp.Kind == "cluster" {
				a, b := flip(r.Min.X, r.Max.Y), flip(r.Max.X, r.Min.Y)
				grp.Bounds = geom.Rect{Min: a, Max: b}
				// the title goes where Graphviz kept room for it: at the
				// foot when its lp lies in the lower half (labelloc=b, or
				// a rank direction bottom to top)
				if x, y, ok := points(sg.GetStr("lp")); ok && grp.Label != nil && grp.Label.Text != "" {
					if p := flip(x, y); p.Y > grp.Bounds.Center().Y {
						grp.Label.Hint.Dir = scene.S
					} else if grp.Label.Hint.Dir == scene.S {
						grp.Label.Hint.Dir = scene.N
					}
				}
			}
		}
		if err := readGroups(s, sg, flip, depth+1); err != nil {
			return err
		}
		sg, err = sg.NextSubGraph()
	}
	return err
}

// rect reads "llx,lly,urx,ury".
func rect(v string) (geom.Rect, bool) {
	parts := strings.Split(v, ",")
	if len(parts) != 4 {
		return geom.Rect{}, false
	}
	var f [4]float64
	for i, p := range parts {
		x, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return geom.Rect{}, false
		}
		f[i] = x
	}
	return geom.Rect{Min: geom.Pt(f[0], f[1]), Max: geom.Pt(f[2], f[3])}, true
}

// spline reads an edge pos: optional "e,x,y" and "s,x,y" arrow tips,
// then B-spline control points. Several splines separated by ";" (an
// edge concentrate=true merged with others runs through pieces of
// shared routes) are joined into one route, a straight piece across any
// gap between them; an arrow tip is kept only at the route's own ends.
func spline(v string, flip func(x, y float64) geom.Point) (geom.Bezier, *geom.Point, *geom.Point) {
	var route geom.Bezier
	var head, tail *geom.Point
	parts := strings.Split(v, ";")
	for i, part := range parts {
		var piece geom.Bezier
		var h, t *geom.Point
		for _, f := range strings.Fields(part) {
			switch {
			case strings.HasPrefix(f, "e,"):
				if x, y, ok := points(f[2:]); ok {
					p := flip(x, y)
					h = &p
				}
			case strings.HasPrefix(f, "s,"):
				if x, y, ok := points(f[2:]); ok {
					p := flip(x, y)
					t = &p
				}
			default:
				if x, y, ok := points(f); ok {
					piece = append(piece, flip(x, y))
				}
			}
		}
		if len(piece) < 4 {
			continue
		}
		// an arrow tip belongs to the end it was given at: the route's
		// own ends only, never a piece in its middle
		if i == len(parts)-1 {
			head = h
		}
		if len(route) == 0 {
			tail = t
		}
		if len(route) == 0 {
			route = piece
			continue
		}
		if a, b := route[len(route)-1], piece[0]; a != b {
			route = append(route, a, b, b)
		}
		route = append(route, piece[1:]...)
	}
	return route, head, tail
}

// Drawing is a scene parsed, laid out, labelled and checked.
type Drawing struct {
	Scene    *scene.Scene
	Solve    label.Result
	Problems []check.Problem
}

// Draw is the whole pipeline for DOT source: parse, lay out with
// Graphviz, place labels, run the checks and assertions. Render the
// result with svg.Render.
func Draw(ctx context.Context, src []byte, opt Options) (*Drawing, error) {
	s, err := Parse(ctx, src)
	if err != nil {
		return nil, err
	}
	if v := s.Extra[dot.Prefix+"reduce"]; v == "true" || v == "1" || v == "yes" || (v == "" && s.Knob(scene.KnobReduce) == scene.ReduceAlways) {
		// asked for always; when needed is inqwire.Draw's, which fits
		s.Reduce()
	}
	s.Hubs(s.Knob(scene.KnobHub))
	if err := Layout(ctx, s, opt); err != nil {
		return nil, err
	}
	route.Route(s)
	if !opt.Target.IsZero() {
		s.Target, _ = s.ResolveTarget(opt.Target)
		s.Target.Height = opt.Target.Height
	}
	res := label.Solve(s, opt.Measurer, opt.Solve)
	if !s.Target.IsZero() {
		// the drawing and its printed margin within the target
		m := 2 * s.Knob(scene.KnobMargin)
		t, _ := s.ResolveTarget(s.Target)
		t.Height = s.Target.Height
		b := s.Bounds().Union(s.Canvas)
		s.Scale = math.Max(scene.Target{Width: t.Width - m, Height: math.Max(t.Height-m, 0), Class: t.Class}.Fit(b.W(), b.H()), 1e-3)
	}
	return &Drawing{Scene: s, Solve: res, Problems: check.Run(s, check.Options{Unplaced: res.Unplaced, Moved: res.Moved, Dropped: res.Dropped, Displaced: res.Displaced})}, nil
}

// Engine reads and lays out DOT for inqwire.Draw (it satisfies
// inqwire.DOTEngine): a host that wants DOT passes gv.Engine{} in
// inqwire.Options.DOT and so links Graphviz; one that does not, links
// none. Name is the layout engine ("" for dot, or the graph's own
// layout attribute).
type Engine struct{ Name string }

// Parse reads DOT source into a scene (see Parse).
func (e Engine) Parse(ctx context.Context, src []byte) (*scene.Scene, error) { return Parse(ctx, src) }

// Layout lays the scene out with Graphviz, measuring with m (see Layout).
func (e Engine) Layout(ctx context.Context, s *scene.Scene, m text.Measurer) error {
	return Layout(ctx, s, Options{Engine: e.Name, Measurer: m})
}

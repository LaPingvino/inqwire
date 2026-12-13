package gv_test

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParse(t *testing.T) {
	s, err := gv.Parse(context.Background(), read(t, "flow.dot"))
	if err != nil {
		t.Fatal(err)
	}
	if !s.Directed || s.Name != "flow" {
		t.Errorf("directed %v name %q", s.Directed, s.Name)
	}
	if n := s.Node("read"); n == nil || n.Label == nil || n.Label.Text != "Read the\nsource" || n.Shape != scene.Box {
		t.Errorf("read node: %+v", n)
	}
	if n := s.Node("parse"); n == nil || n.Shape != scene.RoundBox {
		t.Errorf("parse node should be a rounded box: %+v", n)
	}
	if n := s.Node("done"); n == nil || n.XLabel == nil || n.XLabel.Text != "done" || n.XLabel.Hint.Dir != scene.E || n.Label != nil {
		t.Errorf("done node: %+v", n)
	}
	if g := s.Group("cluster_front"); g == nil || g.Kind != "cluster" || g.Label == nil || g.Label.Text != "Front end" || len(g.Members) != 2 {
		t.Errorf("cluster: %+v", g)
	}
	if l := s.Line("main"); l == nil || len(l.Stops) != 4 {
		t.Errorf("line main: %+v", l)
	}
	if len(s.Assertions) != 4 || !s.Legend.Show || s.Legend.Title != "Legend" {
		t.Errorf("assertions %v legend %+v", s.Assertions, s.Legend)
	}
	e := s.Edge("check->report")
	if e == nil || len(e.Style.Dash) == 0 || e.Label == nil || e.Label.Text != "no" {
		t.Errorf("check->report: %+v", e)
	}
	if e := s.Edge("check->write"); e == nil || e.Style.Stroke != "#2a4" {
		t.Errorf("check->write colour: %+v", e)
	}
}

func TestDrawGolden(t *testing.T) {
	d, err := gv.Draw(context.Background(), read(t, "flow.dot"), gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s := d.Scene
	if !s.Laidout() {
		t.Fatal("not laid out")
	}
	if g := s.Group("cluster_front"); g.Bounds.Empty() || !g.Bounds.ContainsRect(s.Node("read").Bounds()) {
		t.Errorf("cluster box %v does not hold its node", g.Bounds)
	}
	for _, e := range s.Edges {
		if len(e.Route) < 4 {
			t.Errorf("edge %s has no route", e.ID)
		}
	}
	for _, p := range d.Problems {
		if p.Code == check.CodeAssertFailed || p.Code == check.CodeAssertInvalid || p.Severity == check.Error {
			t.Errorf("unexpected problem: %v", p)
		}
	}
	out := svg.Bytes(s, svg.Options{Background: "white"})
	path := filepath.Join("testdata", "flow.svg")
	if *update {
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
	} else if want, err := os.ReadFile(path); err != nil || !fixture.SameSVG(want, out) {
		t.Errorf("flow.svg differs from the golden file (go test ./gv -update, then review)")
	}
	// Laid-out DOT goes back in and keeps its structure.
	s2, err := gv.Parse(context.Background(), dot.Bytes(s, dot.Options{Positions: true}))
	if err != nil {
		t.Fatal(err)
	}
	if len(s2.Nodes) != len(s.Nodes) || len(s2.Edges) != len(s.Edges) || len(s2.Groups) != len(s.Groups) || len(s2.Assertions) != 4 {
		t.Errorf("round trip lost elements: %d/%d nodes, %d/%d edges", len(s2.Nodes), len(s.Nodes), len(s2.Edges), len(s.Edges))
	}
	// ... and its positions, without a new layout.
	if !s2.Laidout() {
		t.Fatal("laid-out DOT read back without positions")
	}
	for _, n := range s.Nodes {
		if m := s2.Node(n.ID); m.Pos.Dist(n.Pos) > 0.01 || m.Size.Dist(n.Size) > 0.01 {
			t.Errorf("node %s: %v %v read back as %v %v", n.ID, n.Pos, n.Size, m.Pos, m.Size)
		}
	}
	for i, e := range s.Edges {
		if f := s2.Edge(e.ID); f == nil || len(f.Route) != len(e.Route) || f.Route[0].Dist(e.Route[0]) > 0.01 {
			t.Errorf("edge %d (%s) route not read back", i, e.ID)
		}
	}
	if g, g2 := s.Group("cluster_front"), s2.Group("cluster_front"); g2.Bounds.Min.Dist(g.Bounds.Min) > 0.01 {
		t.Errorf("cluster box %v read back as %v", g.Bounds, g2.Bounds)
	}
}

func TestFailingAssertion(t *testing.T) {
	src := `graph g { assert="not-via:a--c:b; exists:zz"; a -- b -- c; a -- c [line=x] }`
	d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, p := range d.Problems {
		if p.Code == check.CodeAssertFailed {
			found++
		}
	}
	if found == 0 {
		t.Errorf("exists:zz should fail: %v", d.Problems)
	}
}

// The last stop of a line is reached although Graphviz stops the route
// short of it for the arrowhead.
func TestOnLastStop(t *testing.T) {
	for _, src := range []string{
		`digraph { rankdir=LR; assert="on:m:c; on:m:a"; a -> b -> c [line=m] }`,
		`digraph { assert="on:m:c"; a -> b -> c [line=m]; c [label="a very wide node indeed"] }`,
	} {
		d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Problems {
			if p.Severity == check.Error {
				t.Errorf("%s: %v", src, p)
			}
		}
	}
}

// Ordinary graphs (head and tail labels, xlabels on boxes, records with
// ports, self-loops, parallel labelled edges) draw without errors.
func TestOrdinaryGraphsHaveNoErrors(t *testing.T) {
	for _, src := range []string{
		`digraph { a -> b [headlabel="head", taillabel="tail\nline two"]; a -> c [headlabel="h2"]; b -> c }`,
		`digraph { node [shape=box]; a [xlabel="extra label"]; b [xlabel="bee", label="a wide box label"]; c [xlabel="cee"]; a -> b; a -> c; b -> d; c -> d; d [xlabel="dee"] }`,
		`digraph { r [shape=record, label="<f0> left|<f1> mid|<f2> right"]; r:f0 -> x; r:f2 -> y; x -> x [label="self"]; x -> y [label="one"]; x -> y [label="two"] }`,
	} {
		d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Problems {
			if p.Severity == check.Error {
				t.Errorf("%s: %v", src, p)
			}
		}
	}
}

func TestEngines(t *testing.T) {
	for _, e := range []string{"neato", "fdp", "circo", "twopi"} {
		d, err := gv.Draw(context.Background(), []byte(`graph g { a -- b -- c -- a; c -- d }`), gv.Options{Engine: e})
		if err != nil {
			t.Fatalf("%s: %v", e, err)
		}
		if !d.Scene.Laidout() {
			t.Errorf("%s: not laid out", e)
		}
	}
	if _, err := gv.Draw(context.Background(), []byte(`graph g { a }`), gv.Options{Engine: "nope"}); err == nil {
		t.Error("unknown engine accepted")
	}
}

// concentrate=true merges edges: Graphviz gives an edge several pieces
// of route. Each is read, joined into one, and an arrow tip is kept only
// at the route's own end, never across the drawing.
func TestConcentrateRoutes(t *testing.T) {
	src := `digraph g { concentrate=true; a -> {c d e}; b -> {c d e}; c -> f; d -> f; e -> f; a -> f; b -> f; }`
	d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range d.Scene.Edges {
		if len(e.Route) < 4 {
			t.Errorf("%s: no route", e.ID)
			continue
		}
		end := e.Route[len(e.Route)-1]
		if e.HeadEnd != nil && e.HeadEnd.Sub(end).Len() > 20 {
			t.Errorf("%s: arrow tip %v far from the route's end %v", e.ID, *e.HeadEnd, end)
		}
		if head := d.Scene.Node(e.To); head.Pos.Sub(end).Len() > 60 {
			t.Errorf("%s: route ends at %v, its head is at %v", e.ID, end, head.Pos)
		}
	}
}

func TestRoutingAttributes(t *testing.T) {
	for _, c := range []struct {
		src  string
		want scene.Routing
	}{
		{"digraph { a -> b }", scene.Routing{}},
		{"digraph { splines=ortho; a -> b }", scene.Routing{Router: scene.RouterOwn, Shape: scene.RouteOrthogonal}},
		{"digraph { router=inqwire; splines=polyline; a -> b }", scene.Routing{Router: scene.RouterOwn, Shape: scene.RoutePolyline}},
		{"digraph { bundle=true; a -> b }", scene.Routing{Router: scene.RouterOwn, Bundle: true}},
		{"digraph { router=graphviz; a -> b }", scene.Routing{Router: scene.RouterEngine}},
	} {
		s, err := gv.Parse(context.Background(), []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		if s.Routing != c.want {
			t.Errorf("%s: %+v, want %+v", c.src, s.Routing, c.want)
		}
		if c.want.Shape == scene.RouteOrthogonal && s.Extra[dot.Prefix+"splines"] != "" {
			t.Errorf("%s: Graphviz still asked for ortho", c.src)
		}
	}
}

// Drawn orthogonally by InqWire, the diagram set's edges run through
// no node and no group title, and stay horizontal and vertical.
func TestOrthogonalSet(t *testing.T) {
	for _, name := range []string{"un-system.dot", "inqwire-packages.dot", "tcp-states.dot"} {
		src := strings.Replace(string(read(t, filepath.Join("diagrams", name))), "{", "{ splines=ortho;", 1)
		d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range d.Problems {
			if p.Code == check.CodeEdgeThroughNode {
				t.Errorf("%s: %s %s", name, p.Code, p.Message)
			}
		}
		for _, e := range d.Scene.Edges {
			if e.From == e.To {
				continue
			}
			p := d.Scene.EdgePath(e)
			for i := 1; i < len(p); i++ {
				if p[i].X != p[i-1].X && p[i].Y != p[i-1].Y {
					t.Errorf("%s: %s slants at %v", name, e.ID, p[i])
					break
				}
			}
		}
	}
}

// A cluster's title goes where Graphviz kept room for it: at the foot
// of its box in a diagram ranked bottom to top.
func TestTitleWhereGraphvizKeptRoom(t *testing.T) {
	src := `digraph g { rankdir=BT; subgraph cluster_a { label="a long cluster title"; x; y; } x -> y; z -> x; }`
	d, err := gv.Draw(context.Background(), []byte(src), gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	g := d.Scene.Groups[0]
	if g.Label.Hint.Dir != scene.S {
		t.Fatalf("title side %q, want s", g.Label.Hint.Dir)
	}
	if b := g.Label.Box; b.Center().Y < g.Bounds.Center().Y {
		t.Errorf("title at %v, in the upper half of %v", b, g.Bounds)
	}
}

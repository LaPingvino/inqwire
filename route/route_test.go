package route_test

import (
	"reflect"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/route"
	"github.com/LaPingvino/inqwire/scene"
)

func node(s *scene.Scene, id string, x, y float64) *scene.Node {
	n := &scene.Node{ID: id, Shape: scene.Box, Pos: geom.Pt(x, y), Size: geom.Pt(40, 20), Positioned: true}
	s.Nodes = append(s.Nodes, n)
	return n
}

func edge(s *scene.Scene, from, to string) *scene.Edge {
	a, b := s.Node(from), s.Node(to)
	e := &scene.Edge{ID: from + "->" + to, From: from, To: to,
		Route: geom.Straight(geom.Polyline{a.Pos, b.Pos})}
	s.Edges = append(s.Edges, e)
	return e
}

// a row of three ranks: a above b above c, the edge a->c straight
// through b as an engine might leave it
func column(router, shape string) *scene.Scene {
	s := scene.New("t")
	s.Directed = true
	node(s, "a", 100, 20)
	node(s, "b", 100, 80)
	node(s, "c", 100, 140)
	node(s, "d", 30, 80)
	node(s, "e", 170, 80)
	edge(s, "a", "b")
	edge(s, "b", "c")
	edge(s, "a", "c")
	edge(s, "a", "d")
	edge(s, "a", "e")
	s.Canvas = geom.R(0, 0, 200, 160)
	s.Routing = scene.Routing{Router: router, Shape: shape}
	return s
}

func throughNode(s *scene.Scene) []string {
	var out []string
	for _, p := range check.Run(s, check.Options{}) {
		if p.Code == check.CodeEdgeThroughNode {
			out = append(out, p.Subject)
		}
	}
	return out
}

func TestRoutesAroundNodes(t *testing.T) {
	for _, shape := range []string{scene.RouteOrthogonal, scene.RoutePolyline, scene.RouteSpline} {
		s := column(scene.RouterOwn, shape)
		if got := throughNode(s); len(got) == 0 {
			t.Fatalf("%s: the engine's a->c should run through b", shape)
		}
		rep := route.Route(s)
		if rep.Routed != 5 || rep.Kept != 0 {
			t.Errorf("%s: routed %d, kept %d; want 5, 0", shape, rep.Routed, rep.Kept)
		}
		if got := throughNode(s); len(got) > 0 {
			t.Errorf("%s: still through a node: %v", shape, got)
		}
		e := s.Edge("a->c")
		if e.HeadEnd == nil || e.HeadEnd.Y != s.Node("c").Bounds().Min.Y {
			t.Errorf("%s: arrow tip %v, want on c's top", shape, e.HeadEnd)
		}
		if shape == scene.RouteOrthogonal {
			p := s.EdgePath(e)
			for i := 1; i < len(p); i++ {
				if p[i].X != p[i-1].X && p[i].Y != p[i-1].Y {
					t.Errorf("orthogonal: a slanted run %v-%v", p[i-1], p[i])
				}
			}
		}
	}
}

func TestPortsSpread(t *testing.T) {
	s := column(scene.RouterOwn, scene.RouteOrthogonal)
	route.Route(s)
	seen := map[geom.Point]string{}
	for _, e := range s.Edges {
		p := s.EdgePath(e)[0]
		if e.TailEnd != nil {
			p = *e.TailEnd
		}
		if o, ok := seen[p]; ok && e.From == "a" {
			t.Errorf("%s and %s leave a at one port %v", e.ID, o, p)
		}
		seen[p] = e.ID
	}
}

func TestRepairKeepsCleanEdges(t *testing.T) {
	s := column("", "") // the default: repair
	before := map[string]geom.Bezier{}
	for _, e := range s.Edges {
		before[e.ID] = append(geom.Bezier(nil), e.Route...)
	}
	rep := route.Route(s)
	if rep.Routed != 1 {
		t.Errorf("repair rerouted %d edges, want 1 (a->c)", rep.Routed)
	}
	for _, e := range s.Edges {
		if e.ID != "a->c" && !reflect.DeepEqual(before[e.ID], e.Route) {
			t.Errorf("repair moved %s", e.ID)
		}
	}
	if got := throughNode(s); len(got) > 0 {
		t.Errorf("still through a node: %v", got)
	}
	s = column(scene.RouterEngine, "")
	if rep := route.Route(s); rep.Routed != 0 {
		t.Errorf("graphviz router: routed %d", rep.Routed)
	}
}

func TestRouterAvoidsTitles(t *testing.T) {
	s := scene.New("t")
	s.Directed = true
	node(s, "a", 100, 20)
	node(s, "b", 100, 150)
	node(s, "x", 30, 150)
	g := &scene.Group{ID: "g", Kind: "cluster", Label: &scene.Label{Text: "Group title"}, Members: []string{"b", "x"},
		Bounds: geom.R(0, 90, 200, 90)}
	s.Groups = append(s.Groups, g)
	label.Measure(s, nil)
	edge(s, "a", "b")
	s.Canvas = geom.R(0, 0, 200, 190)
	title := label.TitleBand(g)
	if s.EdgePath(s.Edges[0]).LengthIn(title) == 0 {
		t.Fatal("the engine's route should cross the title")
	}
	route.Route(s) // repair: an edge through a title is rerouted
	if l := s.EdgePath(s.Edges[0]).LengthIn(title); l > 0 {
		t.Errorf("route runs %.1f pt through the title %v", l, title)
	}
}

func TestRouteDeterministic(t *testing.T) {
	a, b := column(scene.RouterOwn, scene.RouteSpline), column(scene.RouterOwn, scene.RouteSpline)
	route.Route(a)
	route.Route(b)
	for i := range a.Edges {
		if !reflect.DeepEqual(a.Edges[i].Route, b.Edges[i].Route) {
			t.Errorf("%s routed differently", a.Edges[i].ID)
		}
	}
}

func TestBundleSharesPorts(t *testing.T) {
	s := column(scene.RouterOwn, scene.RouteOrthogonal)
	s.Routing.Bundle = true
	route.Route(s)
	ports := map[geom.Point]bool{}
	for _, e := range s.Edges {
		if e.From == "a" && (e.To == "b" || e.To == "c") {
			ports[s.EdgePath(e)[0]] = true
		}
	}
	if len(ports) != 1 {
		t.Errorf("bundled a->b and a->c leave by %d ports, want 1", len(ports))
	}
}

func TestCrossings(t *testing.T) {
	s := scene.New("x")
	node(s, "a", 0, 0)
	node(s, "b", 100, 100)
	node(s, "c", 100, 0)
	node(s, "d", 0, 80)
	edge(s, "a", "b")
	edge(s, "c", "d")
	edge(s, "a", "c")
	if n := check.Crossings(s); n != 1 {
		t.Errorf("crossings %d, want 1", n)
	}
}

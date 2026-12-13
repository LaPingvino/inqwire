package scene

import (
	"fmt"
	"math/rand"
	"reflect"
	"testing"
)

func graphOf(directed bool, nodes []string, edges ...[2]string) *Scene {
	s := New("g")
	s.Directed = directed
	for _, n := range nodes {
		s.Nodes = append(s.Nodes, &Node{ID: n})
	}
	for _, e := range edges {
		s.Edges = append(s.Edges, &Edge{ID: e[0] + "->" + e[1], From: e[0], To: e[1]})
	}
	return s
}

func omittedIDs(s *Scene) []string {
	var out []string
	for _, o := range s.Omitted {
		out = append(out, o.Edge.ID+" via "+o.Via)
	}
	return out
}

func TestReduce(t *testing.T) {
	abc := func() *Scene {
		return graphOf(true, []string{"a", "b", "c", "d"}, [2]string{"a", "b"}, [2]string{"b", "c"}, [2]string{"a", "c"}, [2]string{"c", "d"}, [2]string{"a", "d"})
	}
	s := abc()
	if n := s.Reduce(); n != 2 || len(s.Edges) != 3 {
		t.Fatalf("reduced %d, kept %d", n, len(s.Edges))
	}
	if got, want := omittedIDs(s), []string{"a->c via b", "a->d via b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("omitted %v, want %v", got, want)
	}

	// an edge that says more than its ends stays
	for name, mark := range map[string]func(e *Edge){
		"label":  func(e *Edge) { e.Label = &Label{Text: "uses"} },
		"colour": func(e *Edge) { e.Style.Stroke = "red" },
		"dash":   func(e *Edge) { e.Style.Dash = []float64{2, 2} },
		"class":  func(e *Edge) { e.Class = "weak" },
		"line":   func(e *Edge) { e.Line = "red" },
		"port":   func(e *Edge) { e.ToPort = "n" },
		"minlen": func(e *Edge) { e.Extra = Props{"dot:minlen": "2"} },
	} {
		s := abc()
		mark(s.Edges[2]) // a->c
		s.Reduce()
		if got := omittedIDs(s); !reflect.DeepEqual(got, []string{"a->d via b"}) {
			t.Errorf("%s: omitted %v", name, got)
		}
	}

	// the look most edges have is plain, whatever it is
	s = abc()
	for _, e := range s.Edges {
		e.Style.Stroke = "grey"
	}
	if s.Reduce() != 2 {
		t.Errorf("grey edges: %v", omittedIDs(s))
	}

	// undirected, self-loops, cycles: nothing
	s = graphOf(false, []string{"a", "b", "c"}, [2]string{"a", "b"}, [2]string{"b", "c"}, [2]string{"a", "c"})
	if s.Reduce() != 0 {
		t.Error("undirected scene reduced")
	}
	s = graphOf(true, []string{"a", "b", "c"}, [2]string{"a", "b"}, [2]string{"b", "a"}, [2]string{"a", "a"}, [2]string{"b", "c"}, [2]string{"a", "c"})
	if s.Reduce() != 0 {
		t.Errorf("cycle reduced: %v", omittedIDs(s))
	}
	// an edge past a cycle is implied by a path through it
	s = graphOf(true, []string{"x", "a", "b", "c"}, [2]string{"x", "a"}, [2]string{"a", "b"}, [2]string{"b", "a"}, [2]string{"b", "c"}, [2]string{"x", "c"})
	s.Reduce()
	if got := omittedIDs(s); !reflect.DeepEqual(got, []string{"x->c via a"}) {
		t.Errorf("past a cycle: %v", got)
	}
}

// Reduce keeps what reaches what, on random graphs, and does not
// depend on the order of the nodes.
func TestReduceKeepsReach(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for round := 0; round < 200; round++ {
		n := 3 + r.Intn(12)
		var nodes []string
		for i := 0; i < n; i++ {
			nodes = append(nodes, fmt.Sprint("n", i))
		}
		var edges [][2]string
		for k := r.Intn(3 * n); k >= 0; k-- {
			a, b := r.Intn(n), r.Intn(n)
			if round%2 == 0 && a > b { // half acyclic
				a, b = b, a
			}
			edges = append(edges, [2]string{nodes[a], nodes[b]})
		}
		s := graphOf(true, nodes, edges...)
		before := reachOf(s)
		s.Reduce()
		if after := reachOf(s); !reflect.DeepEqual(before, after) {
			t.Fatalf("round %d: reach changed", round)
		}
		rev := append([]string(nil), nodes...)
		for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
			rev[i], rev[j] = rev[j], rev[i]
		}
		s2 := graphOf(true, rev, edges...)
		s2.Reduce()
		var a, b []string
		for _, o := range s.Omitted {
			a = append(a, o.Edge.ID)
		}
		for _, o := range s2.Omitted {
			b = append(b, o.Edge.ID)
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("round %d: node order changed the outcome: %v against %v", round, a, b)
		}
	}
}

func reachOf(s *Scene) map[string]map[string]bool {
	out := map[string][]string{}
	for _, e := range s.Edges {
		out[e.From] = append(out[e.From], e.To)
	}
	r := map[string]map[string]bool{}
	for _, n := range s.Nodes {
		seen := map[string]bool{}
		st := append([]string(nil), out[n.ID]...)
		for len(st) > 0 {
			x := st[len(st)-1]
			st = st[:len(st)-1]
			if !seen[x] {
				seen[x] = true
				st = append(st, out[x]...)
			}
		}
		r[n.ID] = seen
	}
	return r
}

// A node most others point to is a hub: the edges into it are left
// out, its name says how many, and no node is left floating.
func TestHubs(t *testing.T) {
	nodes := []string{"base", "lone"}
	var edges [][2]string
	for i := 0; i < 8; i++ {
		n := fmt.Sprint("p", i)
		nodes = append(nodes, n)
		edges = append(edges, [2]string{n, "base"})
		if i > 0 {
			edges = append(edges, [2]string{"p0", n})
		}
	}
	edges = append(edges, [2]string{"lone", "base"})
	s := graphOf(true, nodes, edges...)
	s.Nodes[0].Label = &Label{Text: "base"}
	if n := s.Hubs(0.5); n != 8 {
		t.Fatalf("left out %d edges into the hub, want 8 (lone's only edge stays)", n)
	}
	if got := s.Nodes[0].Label.Sub; got != "8 more edges in" {
		t.Errorf("hub's second line %q", got)
	}
	kept := 0
	for _, e := range s.Edges {
		if e.To == "base" {
			kept++
			if e.From != "lone" {
				t.Errorf("kept %s", e.ID)
			}
		}
	}
	if kept != 1 || len(s.OmittedBy(OmitHub)) != 8 {
		t.Errorf("kept %d into the hub, %d omitted", kept, len(s.OmittedBy(OmitHub)))
	}
	// too few in, or 0: no hub
	if s := graphOf(true, nodes, edges...); s.Hubs(0) != 0 || s.Hubs(0.95) != 0 {
		t.Error("hub where none should be")
	}
}

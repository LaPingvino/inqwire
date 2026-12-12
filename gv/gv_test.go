package gv_test

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"testing"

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
	} else if want, err := os.ReadFile(path); err != nil || !bytes.Equal(want, out) {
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

package inqwire_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

var page = scene.Target{Width: 800, Class: scene.Page}

func note(r *inqwire.Result, code string) string {
	for _, p := range r.Problems {
		if p.Code == code {
			return p.Message
		}
	}
	return ""
}

func readDiagram(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("gv/testdata/diagrams/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// graph.reduce: when needed, a dense dependency graph that prints under
// its class's size every other way leaves out the edges longer paths
// imply, prints larger, and says how many; a diagram that reads
// without it keeps every edge; reduce=false and graph.reduce = 0 draw
// every edge; always leaves them out whatever the size.
func TestReduceWhenNeeded(t *testing.T) {
	http := readDiagram(t, "go-nethttp.dot")
	r := drawDOT(t, http, page, nil)
	if got := len(r.Scene.Omitted); got != 123 {
		t.Fatalf("net/http at 800 pt left out %d edges, want 123 (the transitive reduction)", got)
	}
	msg := note(r, check.CodeEdgesOmitted)
	if !strings.HasPrefix(msg, "123 of 194 edges are not drawn") || !strings.Contains(msg, "graph.reduce = 0") {
		t.Errorf("edges_omitted note: %q", msg)
	}
	if !strings.Contains(note(r, check.CodeReflow), "longer path implies") {
		t.Errorf("reflow note does not say why: %q", note(r, check.CodeReflow))
	}
	all := drawDOT(t, http, page, map[string]float64{scene.KnobReduce: scene.ReduceNever})
	if len(all.Scene.Omitted) != 0 || hasCode(all, check.CodeEdgesOmitted) {
		t.Fatal("graph.reduce = 0 left edges out")
	}
	if r.Fit.Font < 1.2*all.Fit.Font {
		t.Errorf("reduced type %v pt, every edge %v pt", r.Fit.Font, all.Fit.Font)
	}
	if c, a := check.Crossings(r.Scene), check.Crossings(all.Scene); c*4 > a {
		t.Errorf("reduced crossings %d, every edge %d", c, a)
	}
	// edge defaults every edge carries are no look of their own
	if r := drawDOT(t, strings.Replace(http, "rankdir=LR;", "rankdir=LR; edge [arrowsize=0.7, weight=2];", 1), page, nil); len(r.Scene.Omitted) != 123 {
		t.Errorf("with edge defaults: left out %d edges, want 123", len(r.Scene.Omitted))
	}
	off := drawDOT(t, strings.Replace(http, "rankdir=LR;", "rankdir=LR; reduce=false;", 1), page, nil)
	if len(off.Scene.Omitted) != 0 {
		t.Error("reduce=false on the graph left edges out")
	}

	// inqwire-packages reads at 800 pt as written: nothing left out
	pk := readDiagram(t, "inqwire-packages.dot")
	if r := drawDOT(t, pk, page, nil); len(r.Scene.Omitted) != 0 {
		t.Errorf("inqwire-packages at 800 pt left out %d edges though it fits", len(r.Scene.Omitted))
	}
	// always: whatever the size, and without a target too
	if r := drawDOT(t, pk, page, map[string]float64{scene.KnobReduce: scene.ReduceAlways}); len(r.Scene.Omitted) != 20 {
		t.Errorf("always: left out %d, want 20", len(r.Scene.Omitted))
	} else if strings.Contains(r.Fit.Reflow, "implied") {
		t.Errorf("asked-for reduction reported as a reflow: %q", r.Fit.Reflow)
	}
	if r := drawDOT(t, pk, scene.Target{}, map[string]float64{scene.KnobReduce: scene.ReduceAlways}); len(r.Scene.Omitted) != 20 {
		t.Errorf("always, no target: left out %d", len(r.Scene.Omitted))
	}
	// the reduce property of a sheet
	sh, err := style.Parse([]byte("[style]\nname = \"deps\"\n[rule.\"*\"]\nreduce = \"always\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	rs, err := inqwire.Draw(context.Background(), []byte(pk), inqwire.Options{DOT: gv.Engine{}, Target: page, Style: sh})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs.Scene.Omitted) != 20 {
		t.Errorf("reduce = \"always\" in a sheet: left out %d", len(rs.Scene.Omitted))
	}
	// gv's own pipeline, asked on the graph
	d, err := gv.Draw(context.Background(), []byte(strings.Replace(pk, "{", "{ reduce=true;", 1)), gv.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Scene.Omitted) != 20 {
		t.Errorf("gv.Draw with reduce=true: left out %d", len(d.Scene.Omitted))
	}

	// written back, the edges left out stay in the source and read back
	// as left out
	out := dot.Bytes(r.Scene, dot.Options{Positions: true})
	if n := strings.Count(string(out), "iw_omitted=implied"); n != 123 {
		t.Fatalf("written back with %d edges marked left out", n)
	}
	back, err := gv.Parse(context.Background(), out)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Omitted) != 123 || len(back.Edges) != 71 {
		t.Errorf("read back: %d left out, %d drawn", len(back.Omitted), len(back.Edges))
	}
}

// Ask lays a reduced diagram out as Draw kept it: its need is that of
// the drawing with the edges left out.
func TestReduceAsk(t *testing.T) {
	http := readDiagram(t, "go-nethttp.dot")
	opt := inqwire.Options{DOT: gv.Engine{}, Target: page}
	r, err := inqwire.Draw(context.Background(), []byte(http), opt)
	if err != nil {
		t.Fatal(err)
	}
	n, err := inqwire.Ask(context.Background(), []byte(http), opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(n.Steps) == 0 || !strings.Contains(n.Steps[0].Reflow, "implied edges left out") {
		t.Fatalf("Ask did not lay out the reduced diagram: %+v", n.Steps)
	}
	if w := n.Steps[0].Width; w > r.Fit.PrintWidth*1.5 {
		t.Errorf("Ask needs %v pt wide for what Draw printed in %v", w, r.Fit.PrintWidth)
	}
}

// graph.hub: the base library every package uses keeps its edges out
// of the drawing and says how many in its name; check notes it.
func TestHubNote(t *testing.T) {
	git := readDiagram(t, "arch-git-deps.dot")
	r := drawDOT(t, git, page, map[string]float64{scene.KnobHub: 0.2})
	glibc := r.Scene.Node("glibc")
	if glibc == nil || glibc.Label == nil || !strings.HasSuffix(glibc.Label.Sub, "more edges in") {
		t.Fatalf("glibc is not drawn as a hub: %+v", glibc)
	}
	var hub string
	for _, p := range r.Problems {
		if p.Code == check.CodeEdgesOmitted && p.Subject == "glibc" {
			hub = p.Message
		}
	}
	if !strings.Contains(hub, "edges into glibc are not drawn") || !strings.Contains(hub, "graph.hub = 0") {
		t.Errorf("hub note: %q", hub)
	}
	plain := drawDOT(t, git, page, nil)
	if check.Crossings(r.Scene) >= check.Crossings(plain.Scene) {
		t.Errorf("hub crossings %d, without %d", check.Crossings(r.Scene), check.Crossings(plain.Scene))
	}
}

// reduce always, on a diagram with nothing implied, still reflows as
// any other: asking for it changes nothing else.
func TestReduceAlwaysStillReflows(t *testing.T) {
	src := readDiagram(t, "go-timeline.dot")
	a := drawDOT(t, src, pocket, map[string]float64{scene.KnobReduce: scene.ReduceAlways})
	b := drawDOT(t, src, pocket, nil)
	if a.Fit.Font != b.Fit.Font || a.Fit.Reflow != b.Fit.Reflow {
		t.Errorf("always: %s; default: %s", a.Fit, b.Fit)
	}
}

package inqwire_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/scene"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func drawDOT(t *testing.T, src string, target scene.Target, k map[string]float64) *inqwire.Result {
	t.Helper()
	r, err := inqwire.Draw(context.Background(), []byte(src), inqwire.Options{DOT: gv.Engine{}, Target: target, Knobs: k})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func hasCode(r *inqwire.Result, code string) bool {
	for _, p := range r.Problems {
		if p.Code == code {
			return true
		}
	}
	return false
}

// A long chain left to right is a strip in a narrow target: it is laid
// out top to bottom instead, prints larger, and says so; reflow=false
// and fit.reflow = 0 keep it as written.
func TestReflowDirection(t *testing.T) {
	var b strings.Builder
	b.WriteString("digraph g { rankdir=LR; node [shape=box, fontsize=8]; ")
	for i := 0; i < 9; i++ {
		fmt.Fprintf(&b, "n%d -> n%d; ", i, i+1)
	}
	b.WriteString("}")
	pocket := scene.Target{Width: 300}
	r := drawDOT(t, b.String(), pocket, nil)
	if !strings.Contains(r.Fit.Reflow, "rank direction TB, not LR") || !hasCode(r, "reflow") {
		t.Fatalf("not reflowed: %v", r.Fit)
	}
	kept := drawDOT(t, b.String(), pocket, map[string]float64{scene.KnobReflow: 0})
	if kept.Fit.Reflow != "" || hasCode(kept, "reflow") {
		t.Errorf("fit.reflow = 0: %v", kept.Fit)
	}
	if r.Fit.Font < 1.5*kept.Fit.Font {
		t.Errorf("reflowed type %v pt, as written %v pt: no gain", r.Fit.Font, kept.Fit.Font)
	}
	if r.Fit.PrintHeight > 300*1.4142+0.01 {
		t.Errorf("reflowed: prints %v tall, past the target's tall aspect", r.Fit.PrintHeight)
	}
	off := drawDOT(t, strings.Replace(b.String(), "rankdir=LR;", "rankdir=LR; reflow=false;", 1), pocket, nil)
	if off.Fit.Reflow != "" || off.Fit.Font != kept.Fit.Font {
		t.Errorf("reflow=false: %v", off.Fit)
	}
	// Without a target nothing is reflowed; at a size where it reads as
	// written, neither.
	if r := drawDOT(t, b.String(), scene.Target{}, nil); r.Fit != nil || hasCode(r, "reflow") {
		t.Errorf("no target: %v", r.Fit)
	}
	if r := drawDOT(t, b.String(), scene.Target{Width: 1000}, nil); r.Fit.Reflow != "" {
		t.Errorf("wide: %v", r.Fit)
	}
}

// A node with many leaves is a ribbon: its leaves are staggered over
// ranks.
func TestReflowStagger(t *testing.T) {
	var b strings.Builder
	b.WriteString("digraph g { node [shape=box, fontsize=7]; root; ")
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&b, "root -> leaf%d; ", i)
	}
	b.WriteString("}")
	r := drawDOT(t, b.String(), scene.Target{Width: 300, Height: 300}, nil)
	if !strings.Contains(r.Fit.Reflow, "leaves staggered") {
		t.Fatalf("not staggered: %v", r.Fit)
	}
	kept := drawDOT(t, b.String(), scene.Target{Width: 300, Height: 300}, map[string]float64{scene.KnobReflow: 0})
	if r.Fit.Font < 1.1*kept.Fit.Font {
		t.Errorf("staggered type %v pt, as written %v pt", r.Fit.Font, kept.Fit.Font)
	}
}

// The diagram set drawn for a pocket and a page target: how each was
// fitted (class, scale, type, print size, reflow, what gave) and the
// problems it draws with, kept in gv/testdata/diagrams/fitted.txt. go
// test . -update rewrites it; the diff is a change's effect on fitting.
func TestDiagramSetFitted(t *testing.T) {
	files, err := filepath.Glob("gv/testdata/diagrams/*.dot")
	if err != nil || len(files) < 5 {
		t.Fatalf("the set has %d diagrams (%v)", len(files), err)
	}
	var b strings.Builder
	for _, target := range []scene.Target{{Width: 300, Class: scene.Pocket}, {Width: 800, Class: scene.Page}} {
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			r := drawDOT(t, string(src), target, nil)
			fmt.Fprintf(&b, "%s at %v: %s\n", filepath.Base(f), target.Width, r.Fit)
			for _, p := range r.Problems {
				if p.Code != "fit" {
					fmt.Fprintf(&b, "  %s %s %s\n", p.Severity, p.Code, p.Subject)
				}
			}
		}
	}
	got := b.String()
	const golden = "gv/testdata/diagrams/fitted.txt"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run go test . -update)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		fixture.Keep("diagrams-fitted.txt", []byte(got))
		t.Errorf("the diagram set fits otherwise than %s (go test . -update, then read the diff):\n%s", golden, got)
	}
}

package inqwire_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
)

const smallMap = `[map]
title = "Small"
assert = ["legend:r"]
[station.a]
name = "Alpha"
at = [9.70, 47.55]
[station.b]
name = "Beta"
at = [9.72, 47.56]
[station.c]
name = "Gamma"
at = [9.74, 47.55]
[line.r]
name = "Red"
colour = "#E2001A"
stations = ["a", "b", "c"]
`

func TestDrawMap(t *testing.T) {
	r, err := inqwire.Draw(context.Background(), []byte(smallMap), inqwire.Options{Assert: []string{"terminus:r:Alpha", "on:r:Nowhere"}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != inqwire.Map || r.Fit != nil || r.Size.Scale != 1 {
		t.Errorf("format %v fit %v scale %v", r.Format, r.Fit, r.Size.Scale)
	}
	if l := r.Line("r"); l == nil || strings.Join(l.Stops, " ") != "a b c" || !l.Listed {
		t.Errorf("line %+v", l)
	}
	if l := r.Label("Beta"); l == nil || !l.Placed || l.Owner != "node b" || l.Box.Empty() {
		t.Errorf("label %+v", l)
	}
	if n := r.Node("c"); n == nil || n.Name != "Gamma" {
		t.Errorf("node %+v", n)
	}
	if len(r.Assertions) != 3 || r.Assertions[0].Source != "legend:r" || !r.Assertions[0].OK ||
		!r.Assertions[1].OK || r.Assertions[2].OK {
		t.Errorf("assertions %+v", r.Assertions)
	}
	failed := false
	for _, p := range r.Problems {
		failed = failed || (p.Code == "assert_invalid" && strings.HasPrefix(p.Subject, "on:r:Nowhere"))
	}
	if !failed {
		t.Error("an extra assertion's failure is not among the problems")
	}
	// Asked afterwards, on the laid-out drawing.
	if o := r.Assert("terminus:r:Gamma"); len(o) != 1 || !o[0].OK {
		t.Errorf("afterwards: %+v", o)
	}
}

func TestDrawTargetAndKnobs(t *testing.T) {
	r, err := inqwire.Draw(context.Background(), []byte(smallMap), inqwire.Options{
		Target: scene.Target{Width: 300}, Knobs: map[string]float64{"size.pocket.font": 8}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Fit == nil || r.Fit.Class != scene.Pocket || r.Fit.Font != 8 || !r.Fit.Fits || len(r.Fit.Gave) > 0 {
		t.Errorf("fit %+v", r.Fit)
	}
	if r.Size.Class != scene.Pocket || r.Size.Width != 300 {
		t.Errorf("size %+v", r.Size)
	}
	if _, err := inqwire.Draw(context.Background(), []byte(smallMap), inqwire.Options{Knobs: map[string]float64{"size.pocket.fnt": 8}}); err == nil {
		t.Error("an unknown style property passed")
	}
}

const smallDOT = `digraph g { a -> b [label="go"]; b -> c; c [xlabel="the end"]; }`

func TestDrawDOT(t *testing.T) {
	if _, err := inqwire.Draw(context.Background(), []byte(smallDOT), inqwire.Options{}); !errors.Is(err, inqwire.ErrNoDOT) {
		t.Errorf("no engine: %v", err)
	}
	r, err := inqwire.Draw(context.Background(), []byte(smallDOT), inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Class: scene.Pocket}})
	if err != nil {
		t.Fatal(err)
	}
	if r.Format != inqwire.DOT || len(r.Nodes) != 3 || len(r.Edges) != 2 {
		t.Errorf("format %v nodes %d edges %d", r.Format, len(r.Nodes), len(r.Edges))
	}
	if l := r.Label("the end"); l == nil || !l.Placed {
		t.Errorf("xlabel %+v", l)
	}
	if r.Fit == nil || r.Fit.Class != scene.Pocket || r.Fit.Scale <= 0 {
		t.Errorf("fit %+v", r.Fit)
	}
	note := false
	for _, p := range r.Problems {
		note = note || p.Code == "fit"
	}
	if !note {
		t.Error("no fit note")
	}
	// A long chain scaled into a pocket box prints its type under the
	// floor, whichever way it runs: it does not fit, whatever its names.
	var b strings.Builder
	b.WriteString("digraph g { rankdir=LR; ")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&b, "n%d -> n%d; ", i, i+1)
	}
	b.WriteString("}")
	r, err = inqwire.Draw(context.Background(), []byte(b.String()), inqwire.Options{DOT: gv.Engine{}, Target: scene.Target{Class: scene.Pocket, Height: 300}})
	if err != nil {
		t.Fatal(err)
	}
	floor := false
	for _, p := range r.Problems {
		floor = floor || p.Code == "fit_floor"
	}
	if r.Fit == nil || r.Fit.Fits || r.Fit.Font >= r.Fit.MinType || !floor {
		t.Errorf("long chain: fit %+v, fit_floor %v", r.Fit, floor)
	}
}

package maplang_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
)

// crowdedLine is a map of n stations on two crossing lines, close
// together: roomy on a large page, crowded in a pocket.
func crowdedLine(n int, extra string) []byte {
	var b strings.Builder
	b.WriteString("[map]\ntitle = \"Fit\"\nlayout = \"schematic\"\nexpand = false\n" + extra + "\n")
	var a, c []string
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("a%d", i)
		fmt.Fprintf(&b, "[station.%s]\nname = \"Station %s Street\"\nat = [%.4f, 50.0]\n", id, strings.Repeat("o", i%4+3), 14.4+float64(i)*0.004)
		a = append(a, `"`+id+`"`)
		id = fmt.Sprintf("c%d", i)
		fmt.Fprintf(&b, "[station.%s]\nname = \"Halt %s Road\"\nat = [%.4f, %.4f]\n", id, strings.Repeat("e", i%5+2), 14.4+float64(n)*0.002, 49.99+float64(i)*0.0025)
		c = append(c, `"`+id+`"`)
	}
	fmt.Fprintf(&b, "[line.a]\nname = \"A\"\ncolour = \"#0057A8\"\nstations = [%s]\n", strings.Join(a, ", "))
	fmt.Fprintf(&b, "[line.c]\nname = \"C\"\ncolour = \"#E2001A\"\nstations = [%s]\n", strings.Join(c, ", "))
	return []byte(b.String())
}

func withCode(ps []check.Problem, code string) []check.Problem {
	var out []check.Problem
	for _, p := range ps {
		if p.Code == code {
			out = append(out, p)
		}
	}
	return out
}

// Without a target nothing is fitted: no name is left out, no fit note.
func TestNoTargetNoFit(t *testing.T) {
	d, err := maplang.Draw(crowdedLine(12, ""), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Solve.Dropped) > 0 || d.Scene.FitReport != nil || len(withCode(d.Problems, check.CodeFit)) > 0 {
		t.Errorf("fitted without a target: dropped %d, report %v", len(d.Solve.Dropped), d.Scene.FitReport)
	}
}

// A roomy target: the report says nothing had to give.
func TestFitNothingGives(t *testing.T) {
	d, err := maplang.Draw(crowdedLine(4, ""), maplang.Options{Target: scene.Target{Class: scene.Poster}})
	if err != nil {
		t.Fatal(err)
	}
	r := d.Scene.FitReport
	if r == nil || len(r.Gave) > 0 || !r.Fits || r.Class != scene.Poster || r.Font != 14 {
		t.Fatalf("report %+v", r)
	}
	if n := withCode(d.Problems, check.CodeFit); len(n) != 1 || !strings.Contains(n[0].Message, "nothing had to give") {
		t.Errorf("fit note %v", n)
	}
}

// A crowded pocket map gives in the give order, stops as soon as it
// fits, and names everything left out; the type never goes below the
// floor.
func TestFitGivesInOrder(t *testing.T) {
	src := crowdedLine(14, "")
	d, err := maplang.Draw(src, maplang.Options{Target: scene.Target{Width: 220, Height: 160}})
	if err != nil {
		t.Fatal(err)
	}
	r := d.Scene.FitReport
	if r == nil || len(r.Gave) == 0 || r.Gave[0] != scene.GiveMinorLabels {
		t.Fatalf("report %+v", r)
	}
	t.Log(r)
	if len(r.Dropped) != len(d.Solve.Dropped) || len(r.Dropped) == 0 {
		t.Errorf("dropped %v, solver %d", r.Dropped, len(d.Solve.Dropped))
	}
	if r.Font < r.MinType-1e-9 {
		t.Errorf("type %v below the floor %v", r.Font, r.MinType)
	}
	if r.Fits != (len(d.Solve.Unplaced) == 0) || (!r.Fits && len(withCode(d.Problems, check.CodeFitFloor)) != 1) {
		t.Errorf("fits %v with %d unplaced", r.Fits, len(d.Solve.Unplaced))
	}
	for _, name := range r.Dropped {
		found := false
		for _, p := range withCode(d.Problems, check.CodeLabelDropped) {
			found = found || p.Subject == name
		}
		if !found {
			t.Errorf("%s left out without label_dropped", name)
		}
	}
	// give = [] gives nothing: no name is left out.
	d, err = maplang.Draw(crowdedLine(14, "give = []"), maplang.Options{Target: scene.Target{Width: 220, Height: 160}})
	if err != nil {
		t.Fatal(err)
	}
	if r := d.Scene.FitReport; len(r.Gave) > 0 || len(d.Solve.Dropped) > 0 {
		t.Errorf("give = []: %+v", r)
	}
	// Type first, with a floor: the type shrinks before anything else
	// and stops at the floor.
	d, err = maplang.Draw(crowdedLine(14, `give = ["type"]`+"\nmin-type = 6.5"), maplang.Options{Target: scene.Target{Width: 220, Height: 160}})
	if err != nil {
		t.Fatal(err)
	}
	t.Log(d.Scene.FitReport)
	if r := d.Scene.FitReport; len(d.Solve.Dropped) > 0 || r.MinType != 6.5 || r.Font < 6.5-1e-9 || (len(r.Gave) > 0 && r.Gave[0] != scene.GiveType) {
		t.Errorf("type first: %+v", r)
	}
}

// Major and key names are never left out; detail takes minor stops'
// names wholesale.
func TestFitImportance(t *testing.T) {
	src := string(crowdedLine(14, `give = ["detail"]`))
	src = strings.Replace(src, "[station.a3]\n", "[station.a3]\nimportance = \"minor\"\n", 1)
	src = strings.Replace(src, "[station.a5]\n", "[station.a5]\nimportance = \"major\"\n", 1)
	d, err := maplang.Draw([]byte(src), maplang.Options{Target: scene.Target{Width: 220, Height: 160}})
	if err != nil {
		t.Fatal(err)
	}
	var minor, major *scene.Node
	for _, n := range d.Scene.Nodes {
		switch n.ID {
		case "a3":
			minor = n
		case "a5":
			major = n
		}
	}
	if minor == nil || major == nil {
		t.Fatal("stations missing")
	}
	t.Log(d.Scene.FitReport)
	if major.XLabel.Dropped {
		t.Error("a major name was left out")
	}
	if r := d.Scene.FitReport; len(r.Gave) == 1 && !minor.XLabel.Dropped {
		t.Error("detail gave, but the minor stop kept its name")
	}
	if _, err := maplang.Read([]byte(strings.Replace(src, `give = ["detail"]`, `give = ["labels"]`, 1))); err == nil {
		t.Error("an unknown give step passed")
	}
}

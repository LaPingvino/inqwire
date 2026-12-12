package maplang_test

import (
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/svg"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestLisbonGolden(t *testing.T) {
	d, err := maplang.Draw(readFixture(t), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := svg.Bytes(d.Scene, svg.Options{Background: "white"})
	if *update {
		if err := os.WriteFile("testdata/lisbon.svg", got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile("testdata/lisbon.svg")
	if err != nil {
		t.Fatalf("%v (run go test ./maplang -update)", err)
	}
	if !fixture.SameSVG(got, want) {
		fixture.Keep("lisbon.svg", got)
		t.Error("lisbon.svg differs from the golden file (go test ./maplang -update, then look at it)")
	}
}

// The fixture draws clean: every assertion holds, no label overlaps,
// is clipped, floats away or is unplaced.
func TestLisbonClean(t *testing.T) {
	d, err := maplang.Draw(readFixture(t), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Problems {
		switch {
		case p.Severity == check.Error:
			t.Errorf("%s", p)
		case p.Code == check.CodeLabelFar || p.Code == check.CodeEdgeThroughNode || p.Code == check.CodeLabelOverNode,
			p.Code == check.CodeLabelGap, p.Code == check.CodeLineLoopsBack, p.Code == check.CodeJunctionOffTrunk,
			p.Code == check.CodeLineDetour, p.Code == check.CodeWaterOverStation, p.Code == check.CodeUntangled:
			t.Errorf("%s", p)
		}
	}
	if len(d.Scene.Assertions) < 20 {
		t.Errorf("only %d assertions read", len(d.Scene.Assertions))
	}
}

// Each assertion fails when the map breaks what it claims.
func TestLisbonAssertionsBite(t *testing.T) {
	src := string(readFixture(t))
	for _, c := range []struct {
		name, from, to, subject string
	}{
		{"Fertagus via Rossio", `"campolide", "pragal"`, `"campolide", "rossio", "pragal"`, "not-via:fertagus:Rossio"},
		{"Fertagus at Cacilhas", `"pragal", "corroios",`, `"pragal", "cacilhas", "corroios",`, "only:cacilhas:mts,ferry"},
		{"Azambuja not the end", `"vila-franca", "azambuja"]`, `"vila-franca", "azambuja", "sacavem"]`, "terminus:azambuja:Azambuja"},
		{"Mar da Palha unnamed", "name = \"Mar da Palha\"\n", "name = \"Mar da Palha\"\nlabel = false\n", "water:Mar da Palha"},
		{"peninsula out at sea", "at = [-9.06, 38.655]", "at = [-9.02, 38.76]", "area:Barreiro peninsula"},
		{"legend off", `legend = { title = "Lines", corner = "sw" }`, "legend = false", "legend"},
		{"no Algés boat", `["porto-brandao", "trafaria", "alges"]`, `["porto-brandao", "trafaria"]`, "on:alges:Algés"},
		{"Sintra short of Alverca", `"povoa", "alverca"]`, `"povoa"]`, "terminus:sintra:Alverca"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !strings.Contains(src, c.from) {
				t.Fatalf("fixture lacks %q", c.from)
			}
			d, err := maplang.Draw([]byte(strings.Replace(src, c.from, c.to, 1)), maplang.Options{})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range d.Problems {
				if p.Subject == c.subject && (p.Code == check.CodeAssertFailed || p.Code == check.CodeAssertInvalid) {
					t.Logf("%s", p)
					return
				}
			}
			t.Errorf("%s did not fail; problems: %v", c.subject, d.Problems)
		})
	}
}

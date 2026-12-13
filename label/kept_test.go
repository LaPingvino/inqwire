package label_test

import (
	"os"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
)

// The local search keeps every candidate's cost up to date as labels
// move instead of recomputing it; after every pass the kept costs must
// equal fresh ones exactly (costs are whole CostUnits, det.go), on the
// crowded fixtures and a large map.
func TestKeptCostsExact(t *testing.T) {
	drift, stop := label.KeptDrift()
	defer stop()
	scenes := []*scene.Scene{fixture.Crowded()}
	for _, f := range []string{"../maplang/testdata/lisbon.toml", "../maplang/testdata/maps/helsinki-tram.toml"} {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m, err := maplang.Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := metro.Layout(m.Scene, m.Layout); err != nil {
			t.Fatal(err)
		}
		scenes = append(scenes, m.Scene)
	}
	for _, s := range scenes {
		label.Solve(s, nil, label.Options{})
	}
	if d := drift(); d != 0 { // costs are whole CostUnits: sums are exact
		t.Errorf("kept costs drift from fresh ones by %g", d)
	}
}

package inqwire_test

import (
	"context"
	"os"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/scene"
)

// Type raised to a min-type floor above the class's (12 pt in a pocket
// column) scales the markers with it, and a station carrying two lines
// grows to hold them after it is placed; the whole marker still stays
// on the canvas (mts at 306 pt: Cacilhas ran 0.6 pt past in a 306 × 600
// frame, a 12 pt marker grown to 14 after the schematic held 6 pt of
// it).
func TestNoNodeClippedAtRaisedFloor(t *testing.T) {
	src, err := os.ReadFile(maps + "mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	give := []scene.GiveStep{scene.GiveMinorLabels, scene.GiveDetail, scene.GiveSpacing, scene.GiveType}
	for _, c := range []struct {
		h   float64
		fit string
	}{{0, ""}, {600, inqwire.FitFrame}, {600, inqwire.FitWidth}, {470, inqwire.FitFrame}, {400, inqwire.FitWidth}} {
		r, err := inqwire.Draw(context.Background(), src, inqwire.Options{Target: scene.Target{Width: 306, Height: c.h, Class: scene.Pocket},
			Knobs: map[string]float64{scene.KnobMinType: 12}, Give: give, Fit: c.fit})
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range r.Problems {
			if p.Code == check.CodeNodeClipped {
				t.Errorf("306 × %g %s: %s: %s", c.h, c.fit, p.Subject, p.Message)
			}
		}
	}
}

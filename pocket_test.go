package inqwire_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// The guide's maps, as a pocket guide draws them (InQuire's nine).
var guideMaps = []string{"mts", "lisbon-metro", "porto", "cp", "interurban", "lisbon-suburban", "aml", "amp", "cp-porto"}

// pocketFrames are column boxes a pocket guide fits maps into: a
// pocket page's column (105 × 148 mm) and narrower and wider ones.
var pocketFrames = []scene.Target{
	{Width: 160, Height: 250, Class: scene.Pocket},
	{Width: 189.64, Height: 294.48, Class: scene.Pocket},
	{Width: 252, Height: 391, Class: scene.Pocket},
}

// No station runs off the canvas in a pocket frame: the schematic keeps
// each station's whole marker (a hub's members spread along it) on the
// canvas, also where the give step spacing has narrowed the margin to
// less than half a grid cell (node_clipped on porto, cp and mts at a
// pocket page's column, InQuire 0.22).
func TestNoNodeClippedInPocketFrames(t *testing.T) {
	sh, err := style.Resolve("pocket-guide", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range guideMaps {
		for _, fr := range pocketFrames {
			t.Run(fmt.Sprintf("%s/%gx%g", name, fr.Width, fr.Height), func(t *testing.T) {
				t.Parallel()
				src, err := os.ReadFile(maps + name + ".toml")
				if err != nil {
					t.Fatal(err)
				}
				r, err := inqwire.Draw(context.Background(), src, inqwire.Options{Target: fr, Style: sh, Fit: inqwire.FitFrame})
				if err != nil {
					t.Fatal(err)
				}
				for _, p := range r.Problems {
					if p.Code == check.CodeNodeClipped {
						t.Errorf("%s: %s", p.Subject, p.Message)
					}
				}
			})
		}
	}
}

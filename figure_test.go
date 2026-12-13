package inqwire_test

import (
	"context"
	"math"
	"os"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// What InQuire places: one Draw result for a figure, its print size the
// whole figure's, its panels' boxes in printed points from the image's
// top-left corner, inside the image, and rescaled with it.
func TestFigureResult(t *testing.T) {
	src, err := os.ReadFile("maplang/testdata/areas/aml-figure.toml")
	if err != nil {
		t.Fatal(err)
	}
	opt := inqwire.Options{Target: scene.Target{Width: 360, Class: scene.Pocket}, Lookup: style.FSLookup(os.DirFS("maplang/testdata/areas"))}
	r, err := inqwire.Draw(context.Background(), src, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Panels) != 2 {
		t.Fatalf("panels: %+v", r.Panels)
	}
	if r.Size.PrintWidth > 360+0.5 {
		t.Errorf("prints %.1f wide, over 360", r.Size.PrintWidth)
	}
	for _, p := range r.Panels {
		if p.Box.Min.X < -0.01 || p.Box.Min.Y < -0.01 || p.Box.Max.X > r.Size.PrintWidth+0.01 || p.Box.Max.Y > r.Size.PrintHeight+0.01 {
			t.Errorf("panel %s at %v, outside %.1f × %.1f", p.ID, p.Box, r.Size.PrintWidth, r.Size.PrintHeight)
		}
		if p.Caption.Empty() || p.Caption.Max.Y > p.Box.Min.Y+0.01 {
			t.Errorf("panel %s caption %v over box %v", p.ID, p.Caption, p.Box)
		}
	}
	if r.Fit == nil || r.Fit.Font < r.Fit.MinType-1e-9 {
		t.Errorf("fit: %v", r.Fit)
	}
	before := r.Panels[1].Box
	r.ScaleBy(0.5)
	after := r.Panels[1].Box
	if math.Abs(after.W()-before.W()/2) > 0.01 || math.Abs(after.Min.Y-before.Min.Y/2) > 0.01 {
		t.Errorf("ScaleBy(0.5): box %v → %v", before, after)
	}
}

package metro

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
)

// A margin wider than half the canvas keeps the centre, never a box
// turned inside out (which mirrored a map drawn very narrow).
func TestKeepInNeverInverts(t *testing.T) {
	c := geom.R(0, 0, 60, 90)
	if k := keepIn(c, 40); k.W() != 0 || k.H() != 30 || k.Min.X != 30 {
		t.Errorf("keepIn(60×90, 40) = %v, want the centre column", k)
	}
	if k := keepIn(c, 5); k != geom.R(5, 5, 50, 80) {
		t.Errorf("keepIn(60×90, 5) = %v", k)
	}
}

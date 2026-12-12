package label

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// The letters' box: no descenders, the space under the baseline is not
// ink; with one, it is.
func TestInk(t *testing.T) {
	box := geom.R(0, 0, 50, 10)
	l := &scene.Label{Text: "Ermesinde", Box: box, Ascent: 7.7}
	ink := Ink(l, 10)
	if ink.Max.Y != 7.7 || ink.Min.Y <= 0 || ink.Min.Y > 0.6 {
		t.Errorf("Ermesinde: ink %v", ink)
	}
	l.Text = "Valongo"
	if ink := Ink(l, 10); ink.Max.Y != 10 {
		t.Errorf("Valongo (g): ink %v", ink)
	}
	l.Text, l.Sub = "Ermesinde", "CP"
	if ink := Ink(l, 10); ink.Max.Y != 10 {
		t.Errorf("with a sublabel: ink %v", ink)
	}
}

// A thin line in the empty space under a name grazes it; a thick line
// at the same place touches the letters; a line through the middle runs
// through it.
func TestLineIn(t *testing.T) {
	ink := geom.R(0, 0.5, 50, 7.2) // y 0.5 .. 7.7
	under := geom.Polyline{geom.Pt(-10, 9), geom.Pt(60, 9)}
	if got := LineIn(under, 1, ink); got > LineInMin {
		t.Errorf("thin line under the letters: %.1f", got)
	}
	if got := LineIn(under, 4, ink); got <= LineInMin {
		t.Errorf("thick line under the letters: %.1f", got)
	}
	mid := geom.Polyline{geom.Pt(-10, 4), geom.Pt(60, 4)}
	if got := LineIn(mid, 1, ink); got < 49 {
		t.Errorf("line through the letters: %.1f", got)
	}
}

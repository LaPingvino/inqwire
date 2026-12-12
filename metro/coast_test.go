package metro

import (
	"testing"

	"github.com/LaPingvino/inqwire/geom"
)

// A shore with a small bay: simplified at a coarse tolerance the bay
// goes, unless a station stands in it, which keeps it on land.
func TestOctiRingKeepsStationsDry(t *testing.T) {
	water := []geom.Point{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 50}, {X: 60, Y: 50}, {X: 55, Y: 42}, {X: 50, Y: 42}, {X: 45, Y: 50}, {X: 0, Y: 50}}
	station := geom.Pt(50, 47) // on land, in the notch the bay's shore makes
	if geom.Polygon(water).Contains(station) {
		t.Fatal("the station should start on land")
	}
	coarse := octiRing(water, 20, nil)
	if !geom.Polygon(coarse).Contains(station) {
		t.Fatal("without keep points the coarse shore should run over the station (else this test proves nothing)")
	}
	kept := octiRing(water, 20, []geom.Point{station})
	if geom.Polygon(kept).Contains(station) {
		t.Errorf("the shore moved over the station: %v", kept)
	}
}

func TestClipRing(t *testing.T) {
	big := []geom.Point{{X: -1000, Y: -1000}, {X: 1000, Y: -1000}, {X: 1000, Y: 50}, {X: -1000, Y: 50}}
	c := clipRing(big, geom.R(0, 0, 100, 100))
	b := geom.Polygon(c).Bounds()
	if b.Min.X < 0 || b.Max.X > 100 || b.Min.Y < 0 || b.Max.Y != 50 {
		t.Errorf("clipped to %v", b)
	}
}

func TestPushOut(t *testing.T) {
	sq := geom.Polygon{{X: 0, Y: 0}, {X: 100, Y: 0}, {X: 100, Y: 100}, {X: 0, Y: 100}}
	p := geom.Pt(50, 97)
	out := pushOut(sq, p, 6)
	if out.Contains(p) || !out.Contains(geom.Pt(50, 85)) {
		t.Errorf("pushOut: %v", out)
	}
}

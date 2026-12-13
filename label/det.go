package label

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Identical choices on every platform. Go may fuse a multiply and an
// add into one instruction (arm64 does, amd64 does not), so the same
// expression can differ in its last bit between machines; a solver that
// compares such values exactly, or sums many of them, can then choose
// differently somewhere in a large map and the drawing differs. Two
// rules keep every choice the same:
//
//   - Geometry is snapped to a grid of 1/1024 pt (Snap) before it is
//     compared: node positions, edge paths, candidate boxes. Sums and
//     differences of snapped coordinates, and products of two such
//     differences, are exact in float64, so whether two boxes overlap or
//     a line runs along a label's edge is decided alike everywhere.
//   - Every cost is quantised to an integer number of CostUnit (Q)
//     before it is compared or added up, so sums are exact sums of
//     integers (well within float64's 53 bits) whatever the order, and
//     the costs kept as labels move equal costs computed afresh.
//
// A value that differs between platforms by a last bit lands on the
// same grid point unless it lies exactly half way between two, which a
// grid this fine leaves to chance far below anything a test sees.

// SnapGrid is the geometry grid, in points: a power of two, so snapped
// values are exact binary fractions.
const SnapGrid = 1.0 / 1024

// CostUnit is the cost quantum.
const CostUnit = 1.0 / 4096

// Snap rounds v to the geometry grid.
func Snap(v float64) float64 { return math.Round(float64(v/SnapGrid)) * SnapGrid }

// SnapPt snaps both coordinates of p.
func SnapPt(p geom.Point) geom.Point { return geom.Pt(Snap(p.X), Snap(p.Y)) }

// SnapRect snaps both corners of r.
func SnapRect(r geom.Rect) geom.Rect { return geom.Rect{Min: SnapPt(r.Min), Max: SnapPt(r.Max)} }

func snapPath(p geom.Polyline) geom.Polyline {
	out := make(geom.Polyline, len(p))
	for i, q := range p {
		out[i] = SnapPt(q)
	}
	return out
}

// Q quantises a cost to a whole number of CostUnit.
func Q(c float64) float64 {
	if math.IsInf(c, 0) || math.IsNaN(c) {
		return c
	}
	return math.Round(float64(c/CostUnit)) * CostUnit
}

// snapScene snaps the positions and sizes the solver compares against:
// nodes, group bounds, edge routes. It changes the drawing by under a
// thousandth of a point.
func snapScene(s *scene.Scene) {
	for _, n := range s.Nodes {
		if n.Positioned {
			n.Pos = SnapPt(n.Pos)
			n.Size = SnapPt(n.Size)
		}
	}
	for _, g := range s.Groups {
		if !g.Bounds.Empty() {
			g.Bounds = SnapRect(g.Bounds)
		}
	}
	for _, e := range s.Edges {
		for i, p := range e.Route {
			e.Route[i] = SnapPt(p)
		}
	}
}

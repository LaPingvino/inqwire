package metro

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
)

// Angle sets: the directions a schematic map's lines run in, as the
// step between them in degrees, starting from the horizontal.
const (
	Octilinear = 45 // horizontal, vertical and the diagonals
	Orthogonal = 90 // horizontal and vertical only
	Hexalinear = 60 // horizontal and the four directions at 60° to it
)

// step is the angle set's step in degrees (Octilinear when unset).
func (o Options) step() float64 {
	if o.Angles == 0 {
		return Octilinear
	}
	return o.Angles
}

// inSet reports whether direction d lies within half a degree of a
// multiple of step degrees.
func inSet(d geom.Point, step float64) bool {
	if step == Octilinear {
		return octilinear(d)
	}
	a := math.Atan2(d.Y, d.X) * 180 / math.Pi / step
	return math.Abs(a-math.Round(a)) < 0.5/step
}

// setDev is how far direction d is from the set, as sin²(180/step·θ):
// 0 on a direction of the set, 1 halfway between two.
func setDev(d geom.Point, step float64) float64 {
	if step == Octilinear {
		return octDev(d)
	}
	s := math.Sin(180 / step * math.Atan2(d.Y, d.X))
	return s * s
}

// sin30 is sin(k·30°) for k = 0 … 3.
var sin30 = [4]float64{0, 0.5, 0.8660254037844386, 1}

// unitAt is the unit direction at deg degrees, a multiple of 30, from
// a table: every platform gets the same.
func unitAt(deg float64) geom.Point {
	k := int(math.Round(deg/30)) % 12
	if k < 0 {
		k += 12
	}
	sinK := func(k int) float64 {
		k %= 12
		switch {
		case k <= 3:
			return sin30[k]
		case k <= 6:
			return sin30[6-k]
		case k <= 9:
			return -sin30[k-6]
		}
		return -sin30[12-k]
	}
	return geom.Pt(sinK(k+3), sinK(k))
}

// cornersIn are the two one-corner routes from a to b in the angle
// set: along the set direction on one side of b–a's own direction
// first, or along the one on its other side first. The octilinear set
// keeps its own rule (corners: diagonal first).
func cornersIn(a, b geom.Point, step float64) [2]geom.Point {
	if step == Octilinear {
		return corners(a, b)
	}
	d := b.Sub(a)
	th := math.Atan2(d.Y, d.X) * 180 / math.Pi
	lo := math.Floor(th/step) * step
	u, v := unitAt(lo), unitAt(lo+step)
	det := float64(u.X*v.Y) - float64(u.Y*v.X)
	if det == 0 {
		return [2]geom.Point{b, b}
	}
	al := (float64(d.X*v.Y) - float64(d.Y*v.X)) / det
	be := (float64(u.X*d.Y) - float64(u.Y*d.X)) / det
	return [2]geom.Point{a.Add(u.Scale(al)), a.Add(v.Scale(be))}
}

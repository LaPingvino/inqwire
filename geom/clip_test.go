package geom

import (
	"math"
	"testing"
)

func areaOf(rings []Polygon) float64 {
	// even-odd: a ring inside another is a hole
	a := 0.0
	for i, r := range rings {
		depth := 0
		for j, o := range rings {
			if i != j && len(r) > 0 && o.Contains(mid(r[0], r[1])) {
				depth++
			}
		}
		if depth%2 == 0 {
			a += r.Area()
		} else {
			a -= r.Area()
		}
	}
	return a
}

// A square less a concave bite, a hole, nothing and everything.
func TestDifference(t *testing.T) {
	sq := Polygon{{0, 0}, {10, 0}, {10, 10}, {0, 10}}
	// an L-shaped bite over the right edge: 4×8 strip plus 4×2 foot
	bite := Polygon{{6, 1}, {14, 1}, {14, 9}, {12, 9}, {12, 3}, {6, 3}}
	got := Difference([]Polygon{sq}, []Polygon{bite})
	// inside the square the bite is 4×2 (x 6..10, y 1..3) only
	if a := areaOf(got); math.Abs(a-92) > 1e-9 {
		t.Errorf("square less the bite: area %v, want 92 (%v)", a, got)
	}
	hole := Polygon{{3, 3}, {5, 3}, {5, 5}, {3, 5}}
	if a := areaOf(Difference([]Polygon{sq}, []Polygon{hole})); math.Abs(a-96) > 1e-9 {
		t.Errorf("square less an inner square: area %v, want 96", a)
	}
	far := Polygon{{20, 20}, {30, 20}, {30, 30}}
	if got := Difference([]Polygon{sq}, []Polygon{far}); len(got) != 1 || areaOf(got) != 100 {
		t.Errorf("a clip apart: %v", got)
	}
	all := Polygon{{-1, -1}, {11, -1}, {11, 11}, {-1, 11}}
	if got := Difference([]Polygon{sq}, []Polygon{all}); len(got) != 0 {
		t.Errorf("a clip round it: %v", got)
	}
	// a clip cutting the square in two
	band := Polygon{{-1, 4}, {11, 4}, {11, 6}, {-1, 6}}
	if got := Difference([]Polygon{sq}, []Polygon{band}); len(got) != 2 || math.Abs(areaOf(got)-80) > 1e-9 {
		t.Errorf("a band through it: %v", got)
	}
}

// Two neighbours sharing a border, cut by one clip: the cut borders
// meet vertex for vertex, so a topology of the pieces finds the shared
// arc, and the pieces' areas sum to the whole less the clip.
func TestDifferenceNeighbours(t *testing.T) {
	left := Polygon{{0, 0}, {5, 0}, {5.3, 5}, {5, 10}, {0, 10}}
	right := Polygon{{5, 0}, {10, 0}, {10, 10}, {5, 10}, {5.3, 5}}
	water := Polygon{{-1, 7.1}, {11, 6.3}, {11, 12}, {-1, 12}}
	l := Difference([]Polygon{left}, []Polygon{water})
	r := Difference([]Polygon{right}, []Polygon{water})
	if len(l) != 1 || len(r) != 1 {
		t.Fatalf("pieces: %v %v", l, r)
	}
	whole := Difference([]Polygon{{{0, 0}, {10, 0}, {10, 10}, {0, 10}}}, []Polygon{water})
	if d := math.Abs(areaOf(l) + areaOf(r) - areaOf(whole)); d > 1e-9 {
		t.Errorf("areas: %v + %v against %v", areaOf(l), areaOf(r), areaOf(whole))
	}
	shared := map[Point]bool{}
	for _, p := range l[0] {
		shared[p] = true
	}
	n := 0
	for _, p := range r[0] {
		if shared[p] {
			n++
		}
	}
	if n < 3 { // (5,0), (5.3,5) and the cut point on the border
		t.Errorf("the neighbours share %d vertices, want 3: %v | %v", n, l[0], r[0])
	}
	top := NewTopology([]Polygon{l[0], r[0]})
	twice := 0
	for _, n := range top.SharedArcs() {
		if n == 2 {
			twice++
		}
	}
	if twice != 1 {
		t.Errorf("arcs used by both: %d, want 1 (%v)", twice, top.SharedArcs())
	}
}

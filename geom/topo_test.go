package geom

import (
	"math"
	"testing"
)

// Two squares side by side and a third below both: the shared borders
// are arcs used twice, each kept once.
func threeFaces() []Polygon {
	return []Polygon{
		{Pt(0, 0), Pt(10, 0), Pt(10, 10), Pt(0, 10)},
		{Pt(10, 0), Pt(20, 0), Pt(20, 10), Pt(10, 10)},
		{Pt(0, 10), Pt(10, 10), Pt(20, 10), Pt(20, 20), Pt(0, 20)},
	}
}

func TestTopologySharesArcs(t *testing.T) {
	top := NewTopology(threeFaces())
	shared := 0
	for _, n := range top.SharedArcs() {
		if n == 2 {
			shared++
		}
		if n > 2 {
			t.Fatalf("an arc used %d times", n)
		}
	}
	// 0|1 border, 0|2 border, 1|2 border
	if shared != 3 {
		t.Errorf("%d shared arcs, want 3 (arcs %v)", shared, top.Arcs)
	}
	for i, r := range threeFaces() {
		if got, want := top.Ring(i).Area(), r.Area(); math.Abs(got-want) > 1e-9 {
			t.Errorf("ring %d rebuilt with area %v, want %v", i, got, want)
		}
	}
}

// Simplifying the arcs once keeps neighbours' borders identical: a
// wiggly shared border simplified is the same points on both sides.
func TestSimplifyKeepsSharedBorders(t *testing.T) {
	var wiggle []Point
	for x := 0.0; x <= 100; x += 5 {
		wiggle = append(wiggle, Pt(x, 50+math.Sin(x)*0.4))
	}
	a := Polygon{Pt(0, 0), Pt(100, 0)}
	for i := len(wiggle) - 1; i >= 0; i-- {
		a = append(a, wiggle[i])
	}
	b := Polygon{Pt(0, 100)}
	b = append(b, wiggle...)
	b = append(b, Pt(100, 100))
	top := NewTopology([]Polygon{a, b}).Simplify(1)
	ra, rb := top.Ring(0), top.Ring(1)
	onA := map[Point]bool{}
	for _, p := range ra {
		onA[p] = true
	}
	shared := 0
	seen := map[Point]bool{}
	for _, p := range rb {
		if p.Y > 40 && p.Y < 60 && !seen[p] {
			seen[p] = true
			if !onA[p] {
				t.Errorf("border point %v of b is not on a", p)
			}
			shared++
		}
	}
	if shared != 2 {
		t.Errorf("the wiggle simplified to %d points, want its 2 ends", shared)
	}
}

func TestOutlineIsUnion(t *testing.T) {
	top := NewTopology(threeFaces())
	out := top.Outline([]int{0, 1})
	if len(out) != 1 {
		t.Fatalf("%d rings, want 1", len(out))
	}
	if got := out[0].Area(); math.Abs(got-200) > 1e-9 {
		t.Errorf("union area %v, want 200", got)
	}
	// No point of the outline lies inside the union (the 0|1 border is gone).
	for _, p := range out[0] {
		if p == Pt(10, 5) {
			t.Errorf("inner border point kept")
		}
	}
	if all := top.Outline([]int{0, 1, 2}); len(all) != 1 || math.Abs(all[0].Area()-400) > 1e-9 {
		t.Errorf("outline of all: %v", all)
	}
}

func TestClosedArcAndHole(t *testing.T) {
	outer := Polygon{Pt(0, 0), Pt(30, 0), Pt(30, 30), Pt(0, 30)}
	hole := Polygon{Pt(10, 10), Pt(20, 10), Pt(20, 20), Pt(10, 20)}
	island := Polygon{Pt(20, 20), Pt(20, 10), Pt(10, 10), Pt(10, 20)} // the hole, filled, other way round
	top := NewTopology([]Polygon{outer, hole, island})
	n := top.SharedArcs()
	if top.Rings[1][0].Arc != top.Rings[2][0].Arc || n[top.Rings[1][0].Arc] != 2 {
		t.Errorf("hole and island do not share their arc: %v", top.Rings)
	}
	if a := top.Ring(2).Area(); a != 100 {
		t.Errorf("island area %v", a)
	}
}

func TestPoleOfInaccessibility(t *testing.T) {
	// An L: the pole is in the thick part, not at the bounding box's centre.
	l := Polygon{Pt(0, 0), Pt(100, 0), Pt(100, 20), Pt(20, 20), Pt(20, 100), Pt(0, 100)}
	p, d := PoleOfInaccessibility([]Polygon{l}, 0.25)
	if !l.Contains(p) || d < 9.5 {
		t.Errorf("pole %v at %v from the border", p, d)
	}
}

func TestClipHalf(t *testing.T) {
	sq := Polygon{Pt(0, 0), Pt(10, 0), Pt(10, 10), Pt(0, 10)}
	left := sq.ClipHalf(Pt(4, -1), Pt(4, 11), Pt(0, 5))
	right := sq.ClipHalf(Pt(4, -1), Pt(4, 11), Pt(10, 5))
	if math.Abs(left.Area()-40) > 1e-9 || math.Abs(right.Area()-60) > 1e-9 {
		t.Errorf("halves %v, %v", left.Area(), right.Area())
	}
}

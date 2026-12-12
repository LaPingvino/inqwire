package geom

import (
	"math"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestSegmentLengthIn(t *testing.T) {
	r := R(0, 0, 10, 10)
	for _, c := range []struct {
		a, b Point
		want float64
	}{
		{Pt(-5, 5), Pt(15, 5), 10},
		{Pt(2, 2), Pt(4, 2), 2},
		{Pt(-5, -5), Pt(-1, 20), 0},
		{Pt(-5, -5), Pt(15, 15), math.Sqrt2 * 10},
	} {
		if got := SegmentLengthIn(c.a, c.b, r); !near(got, c.want) {
			t.Errorf("%v-%v: %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestRect(t *testing.T) {
	a, b := R(0, 0, 10, 10), R(5, 5, 10, 10)
	if !near(a.Overlap(b), 25) || !near(a.Gap(R(13, 14, 1, 1)), 5) || !near(a.OutsideArea(b), 75) {
		t.Error("overlap, gap or outside area wrong")
	}
	if u := (Rect{}).Union(b); u != b {
		t.Errorf("union with zero: %v", u)
	}
}

func TestPolygonAndBezier(t *testing.T) {
	sq := Polygon{Pt(0, 0), Pt(10, 0), Pt(10, 10), Pt(0, 10)}
	if !sq.Contains(Pt(5, 5)) || sq.Contains(Pt(15, 5)) {
		t.Error("contains")
	}
	if c := sq.CoverOf(R(5, 0, 10, 10), 4); !near(c, 0.5) {
		t.Errorf("cover %v", c)
	}
	line := Bezier{Pt(0, 0), Pt(1, 0), Pt(2, 0), Pt(3, 0)}.Flatten(3)
	if len(line) != 4 || !near(line.Length(), 3) {
		t.Errorf("flatten %v", line)
	}
	if p, d := (Polyline{Pt(0, 0), Pt(10, 0), Pt(10, 10)}).At(0.75); !near(p.X, 10) || !near(p.Y, 5) || !near(d.Y, 1) {
		t.Errorf("at: %v %v", p, d)
	}
}

package check

import (
	"fmt"
	"math"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Region assertions (docs/MAPS.md, "Regions, groups and values"):
// groups-complete, borders-source, area-labels and sectors-tile.

// regionAssertionKinds are the region assertions' forms, for
// AssertionKinds.
var regionAssertionKinds = []string{
	"groups-complete — every region is in exactly one group, and every group has members",
	"borders-source — every border drawn (a region's or a group's) runs along the source's borders, and no border between two members of a group is drawn as the group's",
	"area-labels — every region's, group's and sector's name is drawn inside it, or on a leader from a point inside it",
	"sectors-tile:AREA — the sectors of the area cover it: their areas sum to its area and no two overlap",
}

func init() {
	AssertionKinds = append(AssertionKinds, regionAssertionKinds...)
}

// regionAssertion checks a region assertion; false when a is none.
func (c *checker) regionAssertion(a scene.Assertion, laid bool, bad, fail func(string, ...any)) bool {
	switch a.Kind {
	case "groups-complete":
		c.groupsComplete(fail)
	case "borders-source":
		if laid {
			c.bordersSource(fail)
		}
	case "area-labels":
		if laid {
			c.regionLabels(fail)
		}
	case "sectors-tile":
		if len(a.Args) != 1 {
			bad("wants sectors-tile:AREA")
			return true
		}
		if laid {
			c.sectorsTile(a.Args[0], bad, fail)
		}
	default:
		return false
	}
	return true
}

func (c *checker) groupsComplete(fail func(string, ...any)) {
	var loose []string
	for _, a := range c.s.Areas {
		if a.Region && a.In == "" {
			loose = append(loose, a.ID)
		}
	}
	if len(loose) > 0 {
		fail("%d regions in no group: %s", len(loose), strings.Join(firstN(loose, 6), ", "))
	}
	for _, a := range c.s.Areas {
		if a.Kind == "group" && len(a.Members) == 0 {
			fail("group %s has no members", a.ID)
		}
		for _, m := range a.Members {
			if ma := c.s.Area(m); ma == nil || ma.In != a.ID {
				fail("group %s lists %s, which is not drawn in it", a.ID, m)
			}
		}
	}
}

func firstN(xs []string, n int) []string {
	if len(xs) <= n {
		return xs
	}
	return append(xs[:n:n], fmt.Sprintf("and %d more", len(xs)-n))
}

// segKey is an undirected segment, rounded to 1/1024 pt (the solver's
// snap), so the same border drawn twice keys alike.
type segKey [4]int64

func keyOf(a, b geom.Point) segKey {
	q := func(v float64) int64 { return int64(math.Round(v * 1024)) }
	k := segKey{q(a.X), q(a.Y), q(b.X), q(b.Y)}
	if k[0] > k[2] || (k[0] == k[2] && k[1] > k[3]) {
		k = segKey{k[2], k[3], k[0], k[1]}
	}
	return k
}

// bordersSource holds that each region's and group's drawn rings are
// made of its arcs (Area.Arcs, the topology's arcs it runs along) and
// that a group's arcs are only those one member uses: every arc of
// every region is a source border, so a drawn segment that is not on an
// arc is an invented border, and a group arc between two of its members
// a border drawn that the group should not have.
func (c *checker) bordersSource(fail func(string, ...any)) {
	source := map[segKey]int{} // how many regions use the segment
	for _, a := range c.s.Areas {
		if !a.Region {
			continue
		}
		for _, arc := range a.Arcs {
			for i := 1; i < len(arc); i++ {
				source[keyOf(arc[i-1], arc[i])]++
			}
		}
	}
	for _, a := range c.s.Areas {
		if !a.Region && len(a.Members) == 0 || !a.Visible() {
			continue
		}
		invented, inner := 0, 0
		for _, ring := range a.Rings {
			for i := range ring {
				p, q := ring[i], ring[(i+1)%len(ring)]
				if p == q {
					continue
				}
				n, ok := source[keyOf(p, q)]
				switch {
				case !ok:
					invented++
				case len(a.Members) > 0 && n > 1 && c.bothMembers(a, p, q):
					inner++
				}
			}
		}
		if invented > 0 {
			fail("%s draws %d border segments that are no source border", a.ID, invented)
		}
		if inner > 0 {
			fail("group %s draws %d segments of a border between its own members", a.ID, inner)
		}
	}
}

// bothMembers reports whether two members of group g use the segment.
func (c *checker) bothMembers(g *scene.Area, p, q geom.Point) bool {
	k := keyOf(p, q)
	n := 0
	for _, m := range g.Members {
		ma := c.s.Area(m)
		if ma == nil {
			continue
		}
		found := false
		for _, arc := range ma.Arcs {
			for i := 1; i < len(arc) && !found; i++ {
				found = keyOf(arc[i-1], arc[i]) == k
			}
		}
		if found {
			n++
		}
	}
	return n > 1
}

// regionLabels holds that every visible region's, group's and sector's
// name is inside it (its box's centre, and four fifths of the box: the
// label solver counts a name more than a fifth off its own area as a
// conflict), or on a leader that starts inside it.
func (c *checker) regionLabels(fail func(string, ...any)) {
	for _, a := range c.s.Areas {
		if !regionLike(a) || !a.Visible() || a.Label == nil || a.Label.Text == "" {
			continue
		}
		l := a.Label
		switch {
		case !l.Placed:
			fail("the name of %s is not placed", a.ID)
		case len(l.Leader) > 1:
			if !a.Contains(l.Leader[0]) {
				fail("the leader of %s's name starts outside it", a.ID)
			}
		case !a.Contains(l.Box.Center()) || areaShare(a, l.Box) < 0.8-1e-9:
			fail("the name of %s is not inside it", a.ID)
		}
	}
}

// regionLike reports whether a is a region, a group of regions or a
// sector.
func regionLike(a *scene.Area) bool { return a.Region || len(a.Members) > 0 || a.SectorOf != "" }

// areaShare is the share of box r inside area a (sampled).
func areaShare(a *scene.Area, r geom.Rect) float64 {
	in, n := 0, 0
	for i := 0; i < 5; i++ {
		for j := 0; j < 3; j++ {
			p := geom.Pt(r.Min.X+r.W()*(float64(i)+0.5)/5, r.Min.Y+r.H()*(float64(j)+0.5)/3)
			n++
			if a.Contains(p) {
				in++
			}
		}
	}
	return float64(in) / float64(n)
}

// ringsArea is the area of rings taken even–odd: outer rings less the
// holes inside them (a ring inside an odd number of others is a hole).
func ringsArea(rings []geom.Polygon) float64 {
	total := 0.0
	for i, r := range rings {
		depth := 0
		for j, o := range rings {
			if i != j && len(r) > 0 && o.Contains(r[0]) {
				depth++
			}
		}
		if depth%2 == 0 {
			total += r.Area()
		} else {
			total -= r.Area()
		}
	}
	return total
}

func (c *checker) sectorsTile(name string, bad, fail func(string, ...any)) {
	parent := c.s.Area(name)
	if parent == nil {
		bad("no area %q", name)
		return
	}
	var kids []*scene.Area
	sum := 0.0
	for _, a := range c.s.Areas {
		if a.SectorOf == parent.ID {
			kids = append(kids, a)
			sum += ringsArea(a.Rings)
		}
	}
	if len(kids) == 0 {
		fail("%s has no sectors", parent.ID)
		return
	}
	whole := ringsArea(parent.Rings)
	if whole <= 0 {
		fail("%s is not drawn", parent.ID)
		return
	}
	if gap := (whole - sum) / whole; math.Abs(gap) > 1e-6 {
		if gap > 0 {
			fail("the sectors of %s leave %.2f%% of it uncovered", parent.ID, 100*gap)
		} else {
			fail("the sectors of %s cover %.2f%% more than it: they overlap", parent.ID, -100*gap)
		}
	}
	// no two overlap: a sample point of each sector's cell lies in no
	// other sector
	for i, a := range kids {
		for _, ring := range a.Rings {
			p := innerPoint(ring)
			for j, b := range kids {
				if i != j && b.Contains(p) {
					fail("sectors %s and %s overlap", a.ID, b.ID)
				}
			}
		}
	}
}

// innerPoint is a point inside the ring: its pole of inaccessibility.
func innerPoint(r geom.Polygon) geom.Point {
	p, _ := geom.PoleOfInaccessibility([]geom.Polygon{r}, 0.5)
	return p
}

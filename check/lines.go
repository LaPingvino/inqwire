package check

import (
	"math"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Line shapes a reader trips over: a line that doubles back at a stop,
// and a junction that sits behind the end of the trunk leading to it
// (the trunk has to turn back to reach the hub where the lines part).

// loopTurn is the turn, in degrees, at which a line doubles back: a
// schematic line turns 90° at most, 135° is a hairpin.
const loopTurn = 130

// nodeName is how reports call a station: its name, or its hub's.
func (c *checker) nodeName(id string) string {
	if n := c.s.Node(id); n != nil && n.XLabel != nil {
		if t := strings.TrimSpace(n.XLabel.Lines()[0]); t != "" {
			return t
		}
	}
	for _, g := range c.s.Groups {
		if g.Kind != "hub" || g.Label == nil {
			continue
		}
		for _, m := range g.Members {
			if m == id {
				return strings.TrimSpace(g.Label.Lines()[0])
			}
		}
	}
	return id
}

// turn is how much a → v → b turns at v, in degrees.
func turn(a, v, b geom.Point) float64 {
	u, w := a.Sub(v), b.Sub(v)
	if u.Len() == 0 || w.Len() == 0 {
		return 0
	}
	cos := (float64(u.X*w.X) + float64(u.Y*w.Y)) / float64(u.Len()*w.Len())
	return 180 - math.Acos(math.Max(-1, math.Min(1, cos)))*180/math.Pi
}

// stops are a line's positioned stops, a stop repeated in a row dropped.
func (c *checker) stops(l *scene.Line) ([]string, []geom.Point) {
	var ids []string
	var pts []geom.Point
	for _, id := range l.Stops {
		n := c.s.Node(id)
		if n == nil || !n.Positioned {
			return nil, nil
		}
		if len(ids) > 0 && ids[len(ids)-1] == id {
			continue
		}
		ids = append(ids, id)
		pts = append(pts, n.Pos)
	}
	return ids, pts
}

func (c *checker) lineShapes() {
	type arrival struct {
		line         *scene.Line
		before, next string // the stop before the junction's predecessor, and after the junction
	}
	// Lines arriving at J from P: key P→J.
	arrive := map[[2]string][]arrival{}
	for _, l := range c.s.Lines {
		if l.Mode == "ferry" {
			continue
		}
		ids, pts := c.stops(l)
		for i := 1; i+1 < len(ids); i++ {
			if t := turn(pts[i-1], pts[i], pts[i+1]); t >= loopTurn {
				c.add(Warning, CodeLineLoopsBack, l.ID, "turns back %.0f° at %s (%s → %s → %s)", t,
					c.nodeName(ids[i]), c.nodeName(ids[i-1]), c.nodeName(ids[i]), c.nodeName(ids[i+1]))
			}
		}
		// Both directions: a junction is where lines part, whichever way
		// they are written.
		for _, dir := range []int{1, -1} {
			for k := 1; k < len(ids); k++ {
				i := k
				if dir < 0 {
					i = len(ids) - 1 - k
				}
				p, j := ids[i-dir], ids[i]
				a := arrival{line: l}
				if q := i - 2*dir; q >= 0 && q < len(ids) {
					a.before = ids[q]
				}
				if nx := i + dir; nx >= 0 && nx < len(ids) {
					a.next = ids[nx]
				}
				arrive[[2]string{p, j}] = append(arrive[[2]string{p, j}], a)
			}
		}
	}
	seen := map[string]bool{}
	for _, l := range c.s.Lines {
		ids, _ := c.stops(l)
		for i := 1; i < len(ids); i++ {
			for _, key := range [][2]string{{ids[i-1], ids[i]}, {ids[i], ids[i-1]}} {
				as := arrive[key]
				nexts := map[string]bool{}
				before := ""
				for _, a := range as {
					if a.next != "" {
						nexts[a.next] = true
					}
					if a.before != "" {
						before = a.before
					}
				}
				p, j := key[0], key[1]
				if len(as) < 2 || len(nexts) < 2 || before == "" || seen[p+"→"+j] {
					continue
				}
				seen[p+"→"+j] = true
				q, pp, jj := c.s.Node(before).Pos, c.s.Node(p).Pos, c.s.Node(j).Pos
				if t := turn(q, pp, jj); t > 90 {
					c.add(Warning, CodeJunctionOffTrunk, c.nodeName(j),
						"lies behind the trunk: the lines from %s reach %s and turn back %.0f° to the junction", c.nodeName(before), c.nodeName(p), t)
				}
			}
		}
	}
}

// detourRatio is how much longer than the straight way between its
// stops a link may be drawn: a schematic corner costs at most 8 %, a
// context line along its corridor some more; past this the map invents
// a route.
const detourRatio = 1.5

// detours reports links of lines drawn far longer than the straight way
// between their stops. An edge that is no piece of a line (a DOT
// diagram's arrow) is left alone: a hierarchical layout routes arrows
// round the ranks between their ends by design.
func (c *checker) detours() {
	for _, e := range c.s.Edges {
		l := c.s.Line(e.Line)
		if l == nil || l.Mode == "ferry" {
			continue
		}
		a, b := c.s.Node(e.From), c.s.Node(e.To)
		p := c.s.EdgePath(e)
		if a == nil || b == nil || len(p) < 2 {
			continue
		}
		straight := a.Pos.Dist(b.Pos)
		if straight < 1 {
			continue
		}
		if r := p.Length() / straight; r > detourRatio {
			hint := ""
			if l != nil && len(l.Stops) == 2 {
				hint = `; a context line may read better as context = "badge"`
			}
			c.add(Warning, CodeLineDetour, e.ID, "is drawn %.1f times as long as the straight way from %s to %s%s",
				r, c.nodeName(e.From), c.nodeName(e.To), hint)
		}
	}
}

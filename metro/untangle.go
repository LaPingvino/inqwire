package metro

import (
	"fmt"
	"math"

	"github.com/LaPingvino/inqwire/geom"
)

// Untangling: a line that doubles back at a stop (Cova da Piedade →
// Pragal → Parque da Paz, where Pragal lies a few hundred metres behind
// Cova da Piedade) cannot be drawn as a schematic line: the stop order
// says forwards, the positions say backwards. At map scale such a short
// link's direction is noise (approximated stops, a station's entrance
// rather than its platforms), so before the schematic layout the stop
// at the far end of the short link is moved to where the line goes on:
// from its predecessor, the same distance, towards the stops the lines
// continue to. Topology is kept, and so is every long link's direction.
// Each move is reported (Result.Untangled), since the given positions
// may simply be wrong.

// hairpinTurn is the turn beyond which a line doubles back at a stop:
// a schematic line turns by 90° at most; 135° is a hairpin.
const hairpinTurn = 130 * math.Pi / 180

// shortLink is the length, in grid steps, under which a link's
// direction may be overruled to untangle a line.
const shortLink = 2.0

// Untangled is one stop moved before the schematic layout.
type Untangled struct {
	Line     string    // the line that doubled back
	Stops    [3]string // the stops before, at and after the turn, by node ID
	Moved    string    // the node ID (a hub's first member) that was moved
	Hub      string    // the hub ID when a hub was moved
	Turn     float64   // degrees, in the given positions
	Distance float64   // how far it moved, in points
}

func (u Untangled) String() string {
	return fmt.Sprintf("line %s turns back %.0f° at %s (%s → %s → %s)", u.Line, u.Turn, u.Stops[1], u.Stops[0], u.Stops[1], u.Stops[2])
}

// turnAt is how much a path a → v → b turns at v, in radians: 0
// straight on, π straight back.
func turnAt(a, v, b geom.Point) float64 {
	return math.Pi - angleBetween(a.Sub(v), b.Sub(v))
}

// lineVerts are the verts a line visits, hubs collapsed, repeats dropped.
func (l *layout) lineVerts(stops []string) []int {
	var vs []int
	for _, st := range stops {
		v, ok := l.vertOf[st]
		if ok && (len(vs) == 0 || vs[len(vs)-1] != v) {
			vs = append(vs, v)
		}
	}
	return vs
}

// hairpins lists every (line, i) where the line's i-th vert turns back
// at the given positions.
func (l *layout) hairpins(pos []geom.Point) [][3]int {
	var out [][3]int
	for _, ln := range l.s.Lines {
		if ln.Mode == "ferry" {
			continue
		}
		vs := l.lineVerts(ln.Stops)
		for i := 1; i+1 < len(vs); i++ {
			if vs[i-1] != vs[i+1] && turnAt(pos[vs[i-1]], pos[vs[i]], pos[vs[i+1]]) > hairpinTurn {
				out = append(out, [3]int{vs[i-1], vs[i], vs[i+1]})
			}
		}
	}
	return out
}

// untangle moves the far end of a short link that makes a line turn
// back, as long as that lowers the number of such turns.
func (l *layout) untangle(res *Result) {
	if len(l.verts) < 3 {
		return
	}
	for iter := 0; iter < 2*len(l.verts); iter++ {
		hp := l.hairpins(l.p0)
		if len(hp) == 0 {
			return
		}
		moved := false
		for _, t := range hp {
			u, v, w := t[0], t[1], t[2]
			// Move across the shorter link: v when u–v is short, else
			// (w–v short) v as seen from w.
			from := u
			if l.p0[w].Dist(l.p0[v]) < l.p0[u].Dist(l.p0[v]) {
				from = w
			}
			d := l.p0[from].Dist(l.p0[v])
			// A pinned station's place is the author's drawing, not noise.
			if d >= shortLink*l.grid || l.verts[u].pinned || l.verts[v].pinned || l.verts[w].pinned {
				continue
			}
			// Where the lines go on from v, seen from the other side.
			var dir geom.Point
			for _, ln := range l.s.Lines {
				vs := l.lineVerts(ln.Stops)
				for i := 1; i+1 < len(vs); i++ {
					if vs[i] != v {
						continue
					}
					var next int
					switch from {
					case vs[i-1]:
						next = vs[i+1]
					case vs[i+1]:
						next = vs[i-1]
					default:
						continue
					}
					if q := l.p0[next].Sub(l.p0[from]); q.Len() > 0 {
						dir = dir.Add(q.Scale(1 / q.Len()))
					}
				}
			}
			if dir.Len() < 1e-9 {
				continue
			}
			old := l.p0[v]
			l.p0[v] = l.p0[from].Add(dir.Scale(d / dir.Len()))
			if len(l.hairpins(l.p0)) >= len(hp) {
				l.p0[v] = old
				continue
			}
			line := ""
			for _, ln := range l.s.Lines {
				vs := l.lineVerts(ln.Stops)
				for i := 1; i+1 < len(vs) && line == ""; i++ {
					if vs[i-1] == t[0] && vs[i] == t[1] && vs[i+1] == t[2] || vs[i-1] == t[2] && vs[i] == t[1] && vs[i+1] == t[0] {
						line = ln.ID
					}
				}
			}
			un := Untangled{Line: line, Moved: l.verts[v].nodes[0].ID, Turn: turnAt(l.p0[u], old, l.p0[w]) * 180 / math.Pi,
				Distance: old.Dist(l.p0[v])}
			if l.verts[v].hub != nil {
				un.Hub = l.verts[v].hub.ID
			}
			for i, x := range t {
				un.Stops[i] = l.vertName(x)
			}
			res.Untangled = append(res.Untangled, un)
			moved = true
			break
		}
		if !moved {
			return
		}
	}
}

// vertName is how reports call a vert: its hub's ID, else its node's ID.
func (l *layout) vertName(v int) string {
	if h := l.verts[v].hub; h != nil {
		return h.ID
	}
	return l.verts[v].nodes[0].ID
}

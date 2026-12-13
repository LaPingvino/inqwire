package check

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Style assertions: what a style sheet promises about every drawing in
// it ([style.asserts] in docs/STYLES.md), checked like a source's.
var styleAssertionKinds = []string{
	"angles-in:SET[:not=A,B] — every straight piece of every edge, and both end directions of every curve, runs at an angle of SET (octilinear: multiples of 45°; orthogonal: of 90°; hexalinear: horizontal and at 60°; any); not= leaves out lines and edges of those classes or modes (ferries cross water straight)",
	"labels:horizontal — every name lies horizontal (none turned along its feature)",
	"markers:CLASS=MARKER — every drawn node of class CLASS has that marker (circle, dot, tick, box, none)",
	"min-type:SIZE — every drawn text prints at SIZE points at least (5.5 or 5.5pt)",
	"label-distance:LENGTH — every name placed beside its node lies within LENGTH of it (points, or em of its own type; a tenth of an em of slack); a name on a leader line is tied to its node by the line",
	"legend-clear — the legend covers no node, hub, box, name or line",
}

func init() {
	AssertionKinds = append(AssertionKinds, styleAssertionKinds...)
}

// styleAssertion checks a style assertion; ok is false for a kind that
// is no style assertion.
func (c *checker) styleAssertion(a scene.Assertion, laid bool, bad, fail func(string, ...any)) bool {
	switch a.Kind {
	case "angles-in":
		c.anglesIn(a, laid, bad, fail)
	case "labels":
		if len(a.Args) != 1 || a.Args[0] != "horizontal" {
			bad("wants labels:horizontal")
			break
		}
		if laid {
			var turned []string
			for _, l := range c.s.Labels() {
				if l.Label.Placed && l.Label.Angle != 0 {
					turned = append(turned, fmt.Sprintf("%s turned %g°", l.Name(), l.Label.Angle))
				}
			}
			if len(turned) > 0 {
				fail("%d %s not horizontal: %s", len(turned), scene.Plural(len(turned), "name is", "names are"), places(turned))
			}
		}
	case "markers":
		c.markers(a, laid, bad, fail)
	case "min-type":
		c.minType(a, laid, bad, fail)
	case "label-distance":
		c.labelDistance(a, laid, bad, fail)
	case "legend-clear":
		c.legendClear(a, laid, bad, fail)
	default:
		return false
	}
	return true
}

// places lists up to four places and how many more.
func places(xs []string) string {
	if len(xs) <= 4 {
		return strings.Join(xs, "; ")
	}
	return fmt.Sprintf("%s; and %d more", strings.Join(xs[:4], "; "), len(xs)-4)
}

// angleIn reports whether direction d lies in the angle set, within
// about a degree. Only rounded products, no atan2: the same answer on
// every machine.
func angleIn(set string, d geom.Point) bool {
	ax, ay := math.Abs(d.X), math.Abs(d.Y)
	n := math.Sqrt(float64(ax*ax) + float64(ay*ay))
	if n < 1e-9 {
		return true
	}
	eps := 0.018 * n // sin 1°
	switch set {
	case "orthogonal":
		return ax <= eps || ay <= eps
	case "octilinear":
		return ax <= eps || ay <= eps || math.Abs(ax-ay) <= float64(eps*math.Sqrt2)
	case "hexalinear":
		// horizontal, or at 60° to it: |dy| = √3·|dx|
		return ay <= eps || math.Abs(ay-float64(ax*math.Sqrt(3))) <= 2*eps
	}
	return true
}

func degrees(d geom.Point) string {
	a := math.Atan2(-d.Y, d.X) * 180 / math.Pi
	if a < 0 {
		a += 360
	}
	return strconv.FormatFloat(math.Round(a), 'f', -1, 64) + "°"
}

func (c *checker) anglesIn(a scene.Assertion, laid bool, bad, fail func(string, ...any)) {
	if len(a.Args) < 1 || len(a.Args) > 2 {
		bad("wants angles-in:SET or angles-in:SET:not=A,B")
		return
	}
	set := a.Args[0]
	if set != "octilinear" && set != "orthogonal" && set != "hexalinear" && set != "any" {
		bad("the set is octilinear, orthogonal, hexalinear or any")
		return
	}
	except := map[string]bool{}
	if len(a.Args) == 2 {
		v, ok := strings.CutPrefix(a.Args[1], "not=")
		if !ok {
			bad("wants not=A,B after the set")
			return
		}
		for _, x := range strings.Split(v, ",") {
			except[strings.TrimSpace(x)] = true
		}
	}
	if !laid || set == "any" {
		return
	}
	var off []string
	for _, e := range c.s.Edges {
		names := strings.Fields(e.Class)
		if l := c.s.Line(e.Line); l != nil {
			names = append(names, l.ID, l.Mode)
			names = append(names, strings.Fields(l.Class)...)
		}
		skip := false
		for _, n := range names {
			skip = skip || except[n]
		}
		if skip || len(e.Route) < 4 {
			continue
		}
		r := e.Route
		for i := 0; i+3 < len(r); i += 3 {
			p0, p1, p2, p3 := r[i], r[i+1], r[i+2], r[i+3]
			chord := p3.Sub(p0)
			if chord.Len() < 0.5 {
				continue
			}
			// A straight piece has its controls on the chord.
			straight := math.Abs(cross(chord, p1.Sub(p0))) <= float64(1e-3*chord.Len()*chord.Len()) &&
				math.Abs(cross(chord, p2.Sub(p0))) <= float64(1e-3*chord.Len()*chord.Len())
			var dirs []geom.Point
			if straight {
				dirs = []geom.Point{chord}
			} else {
				dirs = []geom.Point{p1.Sub(p0), p3.Sub(p2)}
			}
			bent := false
			for _, d := range dirs {
				if d.Len() > 1e-6 && !angleIn(set, d) {
					off = append(off, fmt.Sprintf("edge %s at %s near (%.0f, %.0f)", e.ID, degrees(d), p0.X, p0.Y))
					bent = true
					break
				}
			}
			if bent {
				break // one place per edge
			}
		}
	}
	if len(off) > 0 {
		fail("%d %s the %s angles: %s", len(off), scene.Plural(len(off), "edge leaves", "edges leave"), set, places(off))
	}
}

func cross(a, b geom.Point) float64 { return float64(a.X*b.Y) - float64(a.Y*b.X) }

var markerShapes = map[string]scene.Shape{"circle": scene.Circle, "dot": scene.Point, "tick": scene.Tick, "box": scene.Box, "none": scene.Plain}

func (c *checker) markers(a scene.Assertion, laid bool, bad, fail func(string, ...any)) {
	var class, marker string
	if len(a.Args) == 1 {
		class, marker, _ = strings.Cut(a.Args[0], "=")
	}
	want, ok := markerShapes[marker]
	if class == "" || !ok {
		bad("wants markers:CLASS=MARKER (circle, dot, tick, box, none)")
		return
	}
	inHub := map[string]bool{}
	for _, g := range c.s.Groups {
		if g.Kind == "hub" {
			for _, m := range c.s.AllMembers(g) {
				inHub[m] = true
			}
		}
	}
	var off []string
	for _, n := range c.s.Nodes {
		has := false
		for _, x := range strings.Fields(n.Class) {
			has = has || x == class
		}
		if has && !inHub[n.ID] && n.Shape != want {
			off = append(off, fmt.Sprintf("%s is a %s", nodeName(n), n.Shape))
		}
	}
	if len(off) > 0 {
		fail("%d %s of class %s %s not %s: %s", len(off), scene.Plural(len(off), "node", "nodes"), class, scene.Plural(len(off), "is", "are"), marker, places(off))
	}
}

func nodeName(n *scene.Node) string {
	if n.XLabel != nil && n.XLabel.Text != "" {
		return n.XLabel.Lines()[0]
	}
	if n.Label != nil && n.Label.Text != "" {
		return n.Label.Lines()[0]
	}
	return n.ID
}

func sizeArg(v string) (float64, bool, bool) {
	v = strings.TrimSpace(v)
	em := strings.HasSuffix(v, "em")
	v = strings.TrimSuffix(strings.TrimSuffix(v, "em"), "pt")
	f, err := strconv.ParseFloat(v, 64)
	return f, em, err == nil && f > 0
}

func (c *checker) minType(a scene.Assertion, laid bool, bad, fail func(string, ...any)) {
	if len(a.Args) != 1 {
		bad("wants min-type:SIZE")
		return
	}
	min, em, ok := sizeArg(a.Args[0])
	if !ok || em {
		bad("wants a type size in points: min-type:5.5")
		return
	}
	if !laid {
		return
	}
	scale := c.s.Scale
	if scale <= 0 {
		scale = 1
	}
	var off []string
	for _, l := range c.s.Labels() {
		if !label.Drawn(l) {
			continue
		}
		f := float64(label.FontOf(l.Style).Size * scale)
		if f < min-1e-9 {
			off = append(off, fmt.Sprintf("%s at %s pt", l.Name(), num(f)))
			continue
		}
		if l.Label.Sub != "" && l.Label.SubSize > 0 && float64(l.Label.SubSize*scale) < min-1e-9 {
			off = append(off, fmt.Sprintf("%s's second line at %s pt", l.Name(), num(float64(l.Label.SubSize*scale))))
		}
		if len(l.Label.Badges) > 0 && l.Label.BadgeSize > 0 && float64(l.Label.BadgeSize*scale) < min-1e-9 {
			off = append(off, fmt.Sprintf("%s's badges at %s pt", l.Name(), num(float64(l.Label.BadgeSize*scale))))
		}
	}
	if !c.s.Legend.Box.Empty() {
		if f := float64(label.LegendFont(c.s).Size * scale); f < min-1e-9 {
			off = append(off, fmt.Sprintf("the legend at %s pt", num(f)))
		}
		if len(c.s.LegendNotes()) > 0 {
			if f := float64(label.NoteFont(c.s).Size * scale); f < min-1e-9 {
				off = append(off, fmt.Sprintf("the notes at %s pt", num(f)))
			}
		}
	}
	if len(off) > 0 {
		fail("%d %s under %s pt: %s", len(off), scene.Plural(len(off), "text prints", "texts print"), num(min), places(off))
	}
}

func num(f float64) string { return strconv.FormatFloat(math.Round(f*100)/100, 'f', -1, 64) }

func (c *checker) labelDistance(a scene.Assertion, laid bool, bad, fail func(string, ...any)) {
	if len(a.Args) != 1 {
		bad("wants label-distance:LENGTH")
		return
	}
	d, em, ok := sizeArg(a.Args[0])
	if !ok {
		bad("wants a length: label-distance:1.5em or label-distance:6")
		return
	}
	if !laid {
		return
	}
	var off []string
	for _, l := range c.s.Labels() {
		if !l.Label.Placed || len(l.Label.Leader) > 1 || (l.Kind != scene.NodeOutside && l.Kind != scene.GroupOutside) {
			continue
		}
		max := d
		if em {
			max = float64(d * label.FontOf(l.Style).Size)
		}
		// A tenth of a font size of slack, as label_far has: the solver
		// measures from the marker, the check from the node's drawn edge.
		if g := c.anchorDist(l); g > max+float64(0.1*label.FontOf(l.Style).Size) {
			off = append(off, fmt.Sprintf("%s %s pt from it", l.Name(), num(g)))
		}
	}
	if len(off) > 0 {
		fail("%d %s further than %s from %s: %s", len(off), scene.Plural(len(off), "name lies", "names lie"), a.Args[0], scene.Plural(len(off), "its node", "their node"), places(off))
	}
}

func (c *checker) legendClear(a scene.Assertion, laid bool, bad, fail func(string, ...any)) {
	if len(a.Args) != 0 {
		bad("wants legend-clear")
		return
	}
	s := c.s
	b := s.Legend.Box
	if !laid || b.Empty() {
		return
	}
	var off []string
	for _, n := range s.Nodes {
		if n.Positioned && n.Bounds().Overlap(b) > 0 {
			off = append(off, "node "+nodeName(n))
		}
	}
	for _, g := range s.Groups {
		if (g.Kind == "hub" || g.Kind == "box") && g.Bounds.Overlap(b) > 0 {
			off = append(off, g.Kind+" "+g.ID)
		}
	}
	for _, l := range s.Labels() {
		if l.Label.Placed && l.Label.Box.Overlap(b) > 0 {
			off = append(off, "name "+l.Name())
		}
	}
	for _, e := range s.Edges {
		if p := s.EdgePath(e); len(p) > 1 && p.LengthIn(b) > LineInMinLegend {
			off = append(off, "edge "+e.ID)
		}
	}
	if len(off) > 0 {
		fail("the legend at (%.0f, %.0f, %.0f × %.0f) covers %s", b.Min.X, b.Min.Y, b.W(), b.H(), places(off))
	}
}

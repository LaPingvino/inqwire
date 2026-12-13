package check

import (
	"fmt"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

type report func(format string, args ...any)

// hubJoins checks a hub capsule: it joins its stations by drawing them
// together, so each must lie inside it and no other station may.
func (c *checker) hubJoins(g *scene.Group, members []string, laid bool, fail report) {
	if !laid || g.Bounds.Empty() {
		return
	}
	in := map[string]bool{}
	for _, m := range members {
		in[m] = true
		if n := c.s.Node(m); n != nil && !g.Bounds.ContainsRect(n.Bounds()) {
			fail("node %s lies outside the hub's capsule", m)
		}
	}
	for _, n := range c.s.Nodes {
		if !in[n.ID] && n.Positioned && g.Bounds.Contains(n.Pos) {
			fail("the capsule also covers node %s, which is not in the hub", n.ID)
		}
	}
}

// nameOf is the label that names a node: its own, or its hub's.
func (c *checker) nameOf(n *scene.Node) (*scene.Label, geom.Rect, scene.Style) {
	if n.XLabel != nil {
		return n.XLabel, n.Bounds(), c.s.Resolve(n.Class, n.Style)
	}
	for _, g := range c.s.Groups {
		if g.Kind != "hub" || g.Label == nil {
			continue
		}
		for _, m := range c.s.AllMembers(g) {
			if m == n.ID {
				return g.Label, g.Bounds, c.s.Resolve(g.Class, g.Style)
			}
		}
	}
	return nil, geom.Rect{}, scene.Style{}
}

func (c *checker) terminus(a scene.Assertion, laid bool, bad, fail report) {
	if len(a.Args) != 2 {
		bad("wants terminus:LINE:NODE")
		return
	}
	l := c.s.Line(a.Args[0])
	if l == nil {
		bad("no line %q", a.Args[0])
		return
	}
	ns := c.findNodes(a.Args[1])
	if len(ns) == 0 {
		bad("no node %q", a.Args[1])
		return
	}
	if len(l.Stops) == 0 {
		fail("line %s has no stops", l.ID)
		return
	}
	var n *scene.Node
	first := false
	for _, x := range ns {
		if l.Stops[0] == x.ID {
			n, first = x, true
		} else if l.Stops[len(l.Stops)-1] == x.ID {
			n = x
		}
	}
	if n == nil {
		fail("%s is not an end of %s (its ends are %s and %s)", a.Args[1], l.ID, l.Stops[0], l.Stops[len(l.Stops)-1])
		return
	}
	if !laid {
		return
	}
	// The drawn route must end at the station.
	var end *geom.Point
	for _, e := range c.s.LineEdges(l.ID) {
		p := c.s.EdgePath(e)
		if len(p) < 2 {
			continue
		}
		switch {
		case first && e.From == n.ID:
			end = &p[0]
		case first && e.To == n.ID:
			end = &p[len(p)-1]
		case !first && e.To == n.ID:
			end = &p[len(p)-1]
		case !first && e.From == n.ID:
			end = &p[0]
		}
		if end != nil {
			break
		}
	}
	if end == nil || !n.Bounds().Inset(-2).Contains(*end) {
		fail("the drawn route of %s does not end at %s", l.ID, a.Args[1])
	}
	lab, anchor, st := c.nameOf(n)
	switch {
	case lab == nil:
		fail("%s has no name on the map", a.Args[1])
	case !lab.Placed:
		fail("the name of %s is not placed", a.Args[1])
	default:
		if d := anchor.Gap(lab.Box); d > c.opt.FarFactor*label.FontOf(st).Size {
			fail("the name of %s floats %s pt from its station%s", a.Args[1], f1(d), c.whyLabel(lab))
		}
	}
}

// matches reports whether a line answers to one of the names: its ID,
// its mode or one of its classes.
func matches(l *scene.Line, names map[string]bool) bool {
	if names[l.ID] || (l.Mode != "" && names[l.Mode]) {
		return true
	}
	for _, cl := range strings.Fields(l.Class) {
		if names[cl] {
			return true
		}
	}
	return false
}

func (c *checker) only(a scene.Assertion, bad, fail report) {
	if len(a.Args) != 2 {
		bad("wants only:NODE:A,B,…")
		return
	}
	ns := c.findNodes(a.Args[0])
	if len(ns) == 0 {
		bad("no node %q", a.Args[0])
		return
	}
	names := map[string]bool{}
	for _, x := range strings.Split(a.Args[1], ",") {
		if x = strings.TrimSpace(x); x != "" {
			names[x] = true
		}
	}
	if len(names) == 0 {
		bad("wants only:NODE:A,B,…")
		return
	}
	if msg := c.unknownNames(a.Args[0], a.Args[1]); msg != "" {
		bad("%s", msg)
		return
	}
	at := map[string]bool{}
	for _, n := range ns {
		at[n.ID] = true
		for _, m := range n.Modes {
			if !names[m] {
				fail("%s declares mode %s", a.Args[0], m)
			}
		}
	}
	for _, l := range c.s.Lines {
		stops := false
		for _, st := range l.Stops {
			stops = stops || at[st]
		}
		if stops && !matches(l, names) {
			mode := ""
			if l.Mode != "" {
				mode = " (" + l.Mode + ")"
			}
			fail("%s is served by %s%s", a.Args[0], l.ID, mode)
		}
	}
}

// unknownNames checks the names of an only assertion against the map:
// each must be a line ID, a mode or a class some line has, or a mode a
// station declares. For a name that is none but seems to mean some
// lines (a network name, "mts", for lines mts1, mts2 and mts3), it
// suggests their modes ("tram"). "" otherwise.
func (c *checker) unknownNames(node, list string) string {
	known := map[string]bool{}
	for _, l := range c.s.Lines {
		known[l.ID] = true
		if l.Mode != "" {
			known[l.Mode] = true
		}
		for _, cl := range strings.Fields(l.Class) {
			known[cl] = true
		}
	}
	for _, n := range c.s.Nodes {
		for _, m := range n.Modes {
			known[m] = true
		}
	}
	var suggest, unknown []string
	var lines []string
	seen := map[string]bool{}
	for _, x := range strings.Split(list, ",") {
		if x = strings.TrimSpace(x); x == "" {
			continue
		}
		if known[x] {
			if !seen[x] {
				seen[x] = true
				suggest = append(suggest, x)
			}
			continue
		}
		unknown = append(unknown, fmt.Sprintf("%q", x))
		lx := strings.ToLower(x)
		for _, l := range c.s.Lines {
			if !strings.HasPrefix(strings.ToLower(l.ID), lx) && !strings.Contains(strings.ToLower(l.Label), lx) {
				continue
			}
			lines = append(lines, l.ID)
			if m := l.Mode; m != "" && !seen[m] {
				seen[m] = true
				suggest = append(suggest, m)
			}
		}
	}
	if len(unknown) == 0 || len(lines) == 0 {
		// A mode nothing on this map has is still a fair claim (only
		// tram, where the rail line then fails it).
		return ""
	}
	meant := "line " + lines[0] + " looks"
	if len(lines) > 1 {
		meant = "lines " + strings.Join(lines, ", ") + " look"
	}
	return fmt.Sprintf("%s: no line, mode or class of that name (only takes line IDs, modes and classes); %s meant: did you mean only:%s:%s?",
		strings.Join(unknown, ", "), meant, node, strings.Join(suggest, ","))
}

// home is where an area's name belongs: the area itself when it has
// rings, else the area it is part of.
func (c *checker) home(a *scene.Area) *scene.Area {
	if len(a.Rings) > 0 {
		return a
	}
	if a.Part != "" {
		if p := c.s.Area(a.Part); p != nil && len(p.Rings) > 0 {
			return p
		}
	}
	return nil
}

func (c *checker) named(a scene.Assertion, laid bool, bad, fail report) {
	if len(a.Args) != 1 {
		bad("wants %s:NAME", a.Kind)
		return
	}
	ar := c.s.Area(a.Args[0])
	if ar == nil {
		fail("no area or feature %q", a.Args[0])
		return
	}
	if a.Kind == "water" && ar.Kind != "water" {
		fail("%s is %s, not water", a.Args[0], ar.Kind)
		return
	}
	if !laid {
		return
	}
	home := c.home(ar)
	if home == nil {
		fail("%s is not drawn (no rings, and not part of an area that has them)", a.Args[0])
		return
	}
	canvas := c.s.Canvas
	if canvas.Empty() {
		canvas = c.s.Bounds()
	}
	if home.Bounds().Overlap(canvas) == 0 {
		fail("%s lies off the canvas", a.Args[0])
		return
	}
	if ar.Anchor != nil && !canvas.Contains(*ar.Anchor) {
		fail("the place of %s lies off the canvas", a.Args[0])
	}
	if ar.Anchor != nil && home != ar {
		if in := home.Contains(*ar.Anchor); in != (ar.Kind == home.Kind) {
			side := "on the " + home.Kind
			if in {
				side = "off the " + home.Kind
			}
			fail("the place of %s is no longer %s: the drawn shore has gone over it", a.Args[0], side)
		}
	}
	l := ar.Label
	switch {
	case l == nil:
		fail("%s has no name on the map", a.Args[0])
		return
	case !l.Placed:
		fail("the name of %s is not placed", a.Args[0])
		return
	}
	if c.s.CanvasFixed && !c.s.Canvas.ContainsRect(l.Box) {
		fail("the name of %s runs past the canvas edge", a.Args[0])
	}
	if off, ok := label.OffArea(c.s, ar); ok && off > 0.5 {
		fail("the name of %s %s%s", a.Args[0], offWords(ar, home, off), c.whyOff(ar))
	}
}

// whyOff says why an area's name lies off its area: what took its
// place, or that it has none there.
func (c *checker) whyOff(a *scene.Area) string {
	if w := c.why(areaRef(a)); w != "" {
		return w
	}
	return "; nowhere on it within reach has room for the whole name"
}

// offWords says where an area's name lies that is off fraction off its
// own area.
func offWords(a, home *scene.Area, off float64) string {
	if a.Kind != home.Kind {
		return fmt.Sprintf("lies mostly on the %s around it (%d%%)", home.Kind, int(off*100+0.5))
	}
	return fmt.Sprintf("lies mostly off it (%d%% on it)", int((1-off)*100+0.5))
}

// areaLabels reports the area names mostly off their own area that no
// area: or water: assertion asks about (one that does reports it).
func (c *checker) areaLabels() {
	asked := map[*scene.Area]bool{}
	for _, a := range c.s.Assertions {
		if (a.Kind == "area" || a.Kind == "water") && len(a.Args) == 1 {
			if ar := c.s.Area(a.Args[0]); ar != nil {
				asked[ar] = true
			}
		}
	}
	for _, ar := range c.s.Areas {
		off, ok := label.OffArea(c.s, ar)
		if !ok || off <= 0.5 || asked[ar] {
			continue
		}
		r := areaRef(ar)
		c.add(Info, CodeAreaLabelOff, r.Name(), "its name %s%s", offWords(ar, c.home(ar), off), c.whyOff(ar))
	}
}

func areaRef(a *scene.Area) scene.LabelRef {
	return scene.LabelRef{Label: a.Label, Kind: scene.AreaName, Area: a}
}

func (c *checker) legend(a scene.Assertion, laid bool, bad, fail report) {
	if len(a.Args) > 1 {
		bad("wants legend or legend:LINE")
		return
	}
	s := c.s
	if !s.Legend.Show {
		fail("the legend is switched off")
		return
	}
	entries := map[string]bool{}
	for _, e := range s.LegendEntries() {
		for _, id := range e.Lines {
			entries[id] = true
		}
	}
	if len(a.Args) == 1 {
		l := s.Line(a.Args[0])
		if l == nil {
			bad("no line %q", a.Args[0])
			return
		}
		if l.Label == "" || !entries[l.ID] {
			fail("the legend does not list line %s", l.ID)
		}
	} else {
		for _, l := range s.Lines {
			if len(s.LineEdges(l.ID)) == 0 || l.Unlisted {
				continue // not drawn, or kept out of the legend on purpose
			}
			if l.Label == "" {
				fail("line %s is drawn but has no legend text", l.ID)
			}
		}
	}
	if !laid {
		return
	}
	b := s.Legend.Box
	if b.Empty() {
		fail("the legend is not placed")
		return
	}
	if s.CanvasFixed && !s.Canvas.ContainsRect(b) {
		fail("the legend runs past the canvas edge")
	}
	for _, n := range s.Nodes {
		if n.Positioned && n.Bounds().Overlap(b) > 0 {
			fail("the legend covers node %s", n.ID)
		}
	}
}

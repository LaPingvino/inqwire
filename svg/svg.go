// Package svg writes a laid-out scene as SVG. Text stays real <text>
// (never paths), so a consumer such as InQuire's SVG renderer can see,
// measure and check the labels. The output is deterministic: the same
// scene always gives the same bytes.
package svg

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Options tune the output.
type Options struct {
	// Margin round the drawing when the canvas is not fixed, in
	// printed points, over the scene's own (style property fit.margin,
	// default 4, which may be 0); 0 keeps the scene's.
	Margin     float64
	Background string // CSS colour of a full-size background rectangle; "" none
}

// Render writes s as an SVG document. Labels must have been measured and
// placed (label.Solve) for text to appear where the checks saw it.
func Render(w io.Writer, s *scene.Scene, opt Options) error {
	r := &renderer{s: s}
	r.render(opt)
	_, err := w.Write(r.buf.Bytes())
	return err
}

// Bytes is Render into a byte slice.
func Bytes(s *scene.Scene, opt Options) []byte {
	var b bytes.Buffer
	_ = Render(&b, s, opt)
	return b.Bytes()
}

type renderer struct {
	s   *scene.Scene
	buf bytes.Buffer
	// halo draws text with a white outline under it (station and line
	// names on a map, which lines, shores and water run past), in
	// haloColour ("" white) at haloWidth of the type size (0: 0.28).
	halo       bool
	haloColour string
	haloWidth  float64
}

func (r *renderer) printf(format string, a ...any) { fmt.Fprintf(&r.buf, format, a...) }

// num formats a coordinate: two decimals at most, no trailing zeros, no
// "-0".
func num(f float64) string {
	f = math.Round(f*100) / 100
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

func esc(s string) string {
	var b strings.Builder
	for _, c := range s {
		switch c {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			b.WriteString("&quot;")
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// id makes an XML-safe id from an element ID.
func id(prefix, s string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for _, c := range s {
		if c < 128 && (c == '-' || c == '_' || c == '.' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			b.WriteRune(c)
		} else {
			fmt.Fprintf(&b, "_%x_", c)
		}
	}
	return b.String()
}

func (r *renderer) render(opt Options) {
	s := r.s
	if opt.Margin > 0 {
		k := map[string]float64{}
		for n, v := range s.Knobs {
			k[n] = v
		}
		k[scene.KnobMargin] = opt.Margin
		c := *s
		c.Knobs = k
		s = &c
	}
	view := s.View()
	if view.Empty() {
		view = geom.R(0, 0, 1, 1)
	}
	// The root's width and height are the drawing as printed: the view
	// scaled by the scene's Scale (a diagram fitted into a target prints
	// at the target's size); the viewBox is in canvas points.
	scale := s.Scale
	if scale <= 0 {
		scale = 1
	}
	r.printf(`<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="%s %s %s %s">`+"\n",
		num(float64(view.W()*scale)), num(float64(view.H()*scale)), num(view.Min.X), num(view.Min.Y), num(view.W()), num(view.H()))
	if s.Name != "" {
		r.printf("<title>%s</title>\n", esc(s.Name))
	}
	if s.Figure != nil {
		// the main drawing in its own canvas, the panels after it
		r.body(s, s.Canvas, opt)
		r.figure(s.Figure, opt)
	} else {
		r.body(s, view, opt)
	}
	r.printf("</svg>\n")
}

// body writes a drawing's content within its view: clipped to it when
// its canvas is fixed, on its background.
func (r *renderer) body(s *scene.Scene, view geom.Rect, opt Options) {
	if s.CanvasFixed {
		r.printf(`<defs><clipPath id="canvas"><rect x="%s" y="%s" width="%s" height="%s"/></clipPath></defs>`+"\n",
			num(view.Min.X), num(view.Min.Y), num(view.W()), num(view.H()))
		r.printf(`<g clip-path="url(#canvas)">` + "\n")
	}
	if bg := or(s.Background, opt.Background); bg != "" {
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="%s"/>`+"\n",
			num(view.Min.X), num(view.Min.Y), num(view.W()), num(view.H()), esc(bg))
	}
	r.rangePatterns()
	labels := s.Labels()
	// A hub is drawn as one station: its capsule over the lines that
	// meet in it, without its members' own circles (two rings inside a
	// ring read as two stations).
	inHub := map[string]bool{}
	for _, g := range s.Groups {
		if g.Kind == "hub" && g.Visible() && !g.Bounds.Empty() {
			for _, m := range s.AllMembers(g) {
				inHub[m] = true
			}
		}
	}
	for _, layer := range r.layers() {
		if layer.Hidden {
			continue
		}
		if layer.Name != "" {
			r.printf(`<g id="%s">`+"\n", id("layer-", layer.Name))
		}
		for _, a := range s.Areas {
			if a.Layer == layer.Name {
				r.area(a)
			}
		}
		for _, g := range s.Groups {
			if g.Layer == layer.Name && g.Visible() && !g.Bounds.Empty() && g.Kind != "hub" {
				r.group(g)
			}
		}
		for _, e := range s.Edges {
			if e.Layer == layer.Name {
				r.edge(e)
			}
		}
		for _, g := range s.Groups {
			if g.Layer == layer.Name && g.Visible() && !g.Bounds.Empty() && g.Kind == "hub" {
				r.group(g)
			}
		}
		for _, n := range s.Nodes {
			if n.Layer == layer.Name && n.Positioned && !inHub[n.ID] {
				r.node(n)
			}
		}
		for _, l := range labels {
			if l.Layer == layer.Name && l.Label.Placed && len(l.Label.Leader) > 1 {
				r.leader(l.Label.Leader)
			}
		}
		for _, l := range labels {
			if l.Layer == layer.Name && l.Label.Placed {
				if l.Label.Pill {
					r.pill(l.Label, or(l.Style.Stroke, "#444444"))
					st := l.Style
					st.FontColor = "#ffffff"
					r.text(l.Label, st, true)
					continue
				}
				fixed := l.Kind == scene.NodeInside || l.Kind == scene.GroupTitle || l.Kind == scene.GroupBody
				r.halo = !fixed && r.s.CanvasFixed && l.Kind != scene.AreaName && l.Style.Halo != "none"
				r.haloColour, r.haloWidth = l.Style.Halo, l.Style.HaloWidth
				st := l.Style
				if l.Kind == scene.AreaName {
					st.FontColor = r.s.NameColour(l.Area, st.FontColor)
				}
				r.text(l.Label, st, (fixed && l.Kind != scene.GroupBody) || l.Kind == scene.AreaName)
				r.halo = false
			}
		}
		if layer.Name != "" {
			r.printf("</g>\n")
		}
	}
	r.legend()
	r.attribution()
	if s.CanvasFixed {
		r.printf("</g>\n")
	}
}

// layers is the drawing order: "" first, then the declared layers, then
// layers used but not declared, in order of first use.
func (r *renderer) layers() []scene.Layer {
	out := []scene.Layer{{}}
	seen := map[string]bool{"": true}
	for _, l := range r.s.Layers {
		if !seen[l.Name] {
			seen[l.Name] = true
			out = append(out, l)
		} else if l.Name == "" {
			out[0].Hidden = l.Hidden
		}
	}
	use := func(name string) {
		if !seen[name] {
			seen[name] = true
			out = append(out, scene.Layer{Name: name})
		}
	}
	for _, a := range r.s.Areas {
		use(a.Layer)
	}
	for _, g := range r.s.Groups {
		use(g.Layer)
	}
	for _, e := range r.s.Edges {
		use(e.Layer)
	}
	for _, n := range r.s.Nodes {
		use(n.Layer)
	}
	return out
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

// paint writes stroke, fill and dash attributes.
func (r *renderer) paint(st scene.Style, stroke, fill string, width float64) {
	r.printf(` fill="%s" stroke="%s"`, esc(or(st.Fill, fill)), esc(or(st.Stroke, stroke)))
	if st.StrokeWidth > 0 {
		width = st.StrokeWidth
	}
	if width != 1 {
		r.printf(` stroke-width="%s"`, num(width))
	}
	if len(st.Dash) > 0 {
		parts := make([]string, len(st.Dash))
		for i, d := range st.Dash {
			parts[i] = num(d)
		}
		r.printf(` stroke-dasharray="%s"`, strings.Join(parts, " "))
	}
}

// areaFill is the default fill by area kind.
func areaFill(kind string) string {
	switch kind {
	case "water":
		return "#cfe3f3"
	case "land":
		return "#f2efe9"
	case "park":
		return "#d8ecd0"
	}
	return "#eeeeee"
}

// rangePatterns writes a stripe pattern for every range of values the
// areas use: the two ends' colours in diagonal bands.
func (r *renderer) rangePatterns() {
	seen := map[string]bool{}
	var defs strings.Builder
	add := func(lo, hi string) {
		id := scene.RangeID(lo, hi)
		if seen[id] {
			return
		}
		seen[id] = true
		fmt.Fprintf(&defs, `<pattern id="%s" patternUnits="userSpaceOnUse" width="6" height="6" patternTransform="rotate(45)"><rect width="6" height="6" fill="%s"/><rect width="3" height="6" fill="%s"/></pattern>`+"\n", id, esc(lo), esc(hi))
	}
	for _, a := range r.s.Areas {
		if lo, hi, ok := r.s.Fill(a); ok && lo != hi && a.Visible() {
			add(lo, hi)
		}
	}
	for _, e := range r.s.LegendEntries() {
		if strings.HasPrefix(e.Style.Fill, "url(#range-") {
			sc := r.s.ValueScale
			for _, a := range r.s.Areas {
				if a.HasValue && a.ValueMax > a.Value {
					add(sc.Colour(sc.Step(a.Value)), sc.Colour(sc.Step(a.ValueMax)))
				}
			}
			break
		}
	}
	if defs.Len() > 0 {
		r.printf("<defs>\n%s</defs>\n", defs.String())
	}
}

// regionPaint is the default stroke, width and dash of a region, a group
// of regions or a sector: white borders, a group's heavier, a sector's
// dashed (its border is not a source border).
func regionPaint(a *scene.Area) (string, float64, []float64, bool) {
	switch {
	case a.Kind == "sector":
		return "#ffffff", 0.8, []float64{2, 1.5}, true
	case len(a.Members) > 0:
		return "#ffffff", 1.4, nil, true
	case a.Region:
		return "#ffffff", 0.6, nil, true
	}
	return "", 0, nil, false
}

func (r *renderer) area(a *scene.Area) {
	if !a.Visible() {
		return // drawn as its group
	}
	st := r.s.AreaStyle(a)
	if st.Fill == "" {
		if lo, hi, ok := r.s.Fill(a); ok {
			st.Fill = lo
			if lo != hi {
				st.Fill = "url(#" + scene.RangeID(lo, hi) + ")"
			}
		} else if a.Kind == "sector" {
			st.Fill = "none" // its parent's fill shows through
		}
	}
	if stroke, w, dash, ok := regionPaint(a); ok {
		if st.Stroke == "" {
			st.Stroke = stroke
		}
		if st.StrokeWidth == 0 {
			st.StrokeWidth = w
		}
		if st.Dash == nil {
			st.Dash = dash
		}
	}
	var d strings.Builder
	for _, ring := range a.Rings {
		for i, p := range ring {
			if i == 0 {
				d.WriteString("M")
			} else {
				d.WriteString(" L")
			}
			d.WriteString(num(p.X) + "," + num(p.Y))
		}
		if len(ring) > 0 {
			d.WriteString(" Z ")
		}
	}
	r.printf(`<path id="%s" d="%s" fill-rule="evenodd"`, id("area-", a.ID), strings.TrimSpace(d.String()))
	r.paint(st, "none", areaFill(a.Kind), 1)
	r.printf("/>\n")
}

func (r *renderer) group(g *scene.Group) {
	st := r.s.GroupStyle(g)
	b := g.Bounds
	rx := ""
	switch g.Kind {
	case "hub":
		rx = fmt.Sprintf(` rx="%s"`, num(math.Min(b.W(), b.H())/2))
	case "box":
		rx = ` rx="6"`
	}
	r.printf(`<rect id="%s" x="%s" y="%s" width="%s" height="%s"%s`, id("group-", g.ID),
		num(b.Min.X), num(b.Min.Y), num(b.W()), num(b.H()), rx)
	r.paint(st, "black", "none", 1)
	r.printf("/>\n")
}

func (r *renderer) edge(e *scene.Edge) {
	path := r.s.EdgePath(e)
	if len(path) < 2 {
		return
	}
	st := r.s.EdgeStyle(e)
	var d strings.Builder
	if len(e.Route) >= 4 && (len(e.Route)-1)%3 == 0 {
		fmt.Fprintf(&d, "M%s,%s", num(e.Route[0].X), num(e.Route[0].Y))
		for i := 1; i+2 < len(e.Route); i += 3 {
			fmt.Fprintf(&d, " C%s,%s %s,%s %s,%s", num(e.Route[i].X), num(e.Route[i].Y),
				num(e.Route[i+1].X), num(e.Route[i+1].Y), num(e.Route[i+2].X), num(e.Route[i+2].Y))
		}
	} else {
		for i, p := range path {
			if i == 0 {
				fmt.Fprintf(&d, "M%s,%s", num(p.X), num(p.Y))
			} else {
				fmt.Fprintf(&d, " L%s,%s", num(p.X), num(p.Y))
			}
		}
	}
	if c := r.s.CasingOf(st); c != "" {
		r.printf(`<path d="%s"`, d.String())
		r.paint(scene.Style{Stroke: c, StrokeWidth: or1(st.StrokeWidth) + 2*scene.CasingWidth}, "black", "none", 1)
		r.printf("/>\n")
	}
	r.printf(`<path id="%s" d="%s"`, id("edge-", e.ID), d.String())
	r.paint(scene.Style{Stroke: st.Stroke, StrokeWidth: st.StrokeWidth, Dash: st.Dash}, "black", "none", 1)
	r.printf("/>\n")
	head := st.Arrow
	if head == "" {
		if r.s.Directed {
			head = "normal"
		} else {
			head = "none"
		}
	}
	color := or(st.Stroke, "black")
	if head != "none" {
		end := path[len(path)-1]
		tip := end
		if e.HeadEnd != nil {
			tip = *e.HeadEnd
		}
		r.arrow(head, path[len(path)-2], end, tip, color)
	}
	if st.ArrowTail != "" && st.ArrowTail != "none" {
		tip := path[0]
		if e.TailEnd != nil {
			tip = *e.TailEnd
		}
		r.arrow(st.ArrowTail, path[1], path[0], tip, color)
	}
}

// arrow draws an arrowhead ending at tip. When tip is beyond end (the
// route stopped short), the head spans end..tip; otherwise it is 10pt
// long, pointing along from→end.
func (r *renderer) arrow(kind string, from, end, tip geom.Point, color string) {
	dir := tip.Sub(end)
	length := dir.Len()
	if length < 1 {
		dir = end.Sub(from)
		length = 10
		if dir.Len() == 0 {
			return
		}
	}
	u := dir.Scale(1 / dir.Len())
	base := tip.Sub(u.Scale(length))
	n := geom.Pt(-u.Y, u.X).Scale(length * 0.35)
	switch kind {
	case "dot":
		c := tip.Sub(u.Scale(length / 2))
		r.printf(`<circle cx="%s" cy="%s" r="%s" fill="%s"/>`+"\n", num(c.X), num(c.Y), num(length/2), esc(color))
	case "open", "vee":
		a, b := base.Add(n), base.Sub(n)
		r.printf(`<polyline points="%s,%s %s,%s %s,%s" fill="none" stroke="%s"/>`+"\n",
			num(a.X), num(a.Y), num(tip.X), num(tip.Y), num(b.X), num(b.Y), esc(color))
	default:
		a, b := base.Add(n), base.Sub(n)
		r.printf(`<polygon points="%s,%s %s,%s %s,%s" fill="%s" stroke="%s"/>`+"\n",
			num(tip.X), num(tip.Y), num(a.X), num(a.Y), num(b.X), num(b.Y), esc(color), esc(color))
	}
}

func (r *renderer) node(n *scene.Node) {
	st := r.s.NodeStyle(n)
	b := n.Bounds()
	c := n.Pos
	nid := id("node-", n.ID)
	if n.Anchor {
		return // a connection's end, not a station
	}
	switch n.Shape {
	case scene.Plain:
		return
	case scene.Ellipse:
		r.printf(`<ellipse id="%s" cx="%s" cy="%s" rx="%s" ry="%s"`, nid, num(c.X), num(c.Y), num(b.W()/2), num(b.H()/2))
		r.paint(st, "black", "none", 1)
	case scene.Circle, scene.DoubleCircle:
		rad := math.Min(b.W(), b.H()) / 2
		if n.Shape == scene.DoubleCircle {
			r.printf(`<circle cx="%s" cy="%s" r="%s"`, num(c.X), num(c.Y), num(rad))
			r.paint(st, "black", "none", 1)
			r.printf("/>\n")
			rad -= 4
		}
		r.printf(`<circle id="%s" cx="%s" cy="%s" r="%s"`, nid, num(c.X), num(c.Y), num(rad))
		r.paint(st, "black", "none", 1)
	case scene.Point:
		r.printf(`<circle id="%s" cx="%s" cy="%s" r="%s"`, nid, num(c.X), num(c.Y), num(math.Min(b.W(), b.H())/2))
		r.paint(st, "black", "black", 1)
	case scene.Tick:
		r.tick(n, nid)
		return
	case scene.Diamond:
		r.printf(`<polygon id="%s" points="%s,%s %s,%s %s,%s %s,%s"`, nid,
			num(c.X), num(b.Min.Y), num(b.Max.X), num(c.Y), num(c.X), num(b.Max.Y), num(b.Min.X), num(c.Y))
		r.paint(st, "black", "none", 1)
	default:
		rx := ""
		switch n.Shape {
		case scene.RoundBox:
			rx = ` rx="6"`
		case scene.Capsule:
			rx = fmt.Sprintf(` rx="%s"`, num(math.Min(b.W(), b.H())/2))
		}
		r.printf(`<rect id="%s" x="%s" y="%s" width="%s" height="%s"%s`, nid,
			num(b.Min.X), num(b.Min.Y), num(b.W()), num(b.H()), rx)
		r.paint(st, "black", "none", 1)
	}
	r.printf("/>\n")
}

// tick draws a tick marker: a bar across the node's line, from its
// centre out to the edge of its box on the side of its name (on the
// left of the line when the name is unplaced), in the line's colour and
// width.
func (r *renderer) tick(n *scene.Node, nid string) {
	var dir geom.Point
	colour, width := "black", 1.0
	for _, e := range r.s.Edges {
		if e.From != n.ID && e.To != n.ID {
			continue
		}
		p := r.s.EdgePath(e)
		if len(p) < 2 {
			continue
		}
		a, b := p[0], p[1]
		if e.To == n.ID {
			a, b = p[len(p)-1], p[len(p)-2]
		}
		if d := b.Sub(a); d.Len() > 0 {
			dir = d.Scale(1 / d.Len())
			st := r.s.EdgeStyle(e)
			colour, width = or(st.Stroke, colour), label.StrokeOf(r.s, e)
			break
		}
	}
	if dir == (geom.Point{}) {
		dir = geom.Pt(1, 0)
	}
	nrm := geom.Pt(dir.Y, -dir.X)
	if l := n.XLabel; l != nil && l.Placed {
		if c := l.Box.Center().Sub(n.Pos); float64(c.X*nrm.X)+float64(c.Y*nrm.Y) < 0 {
			nrm = nrm.Scale(-1)
		}
	}
	end := n.Pos.Add(nrm.Scale(n.Size.X / 2))
	r.printf(`<line id="%s" x1="%s" y1="%s" x2="%s" y2="%s" stroke="%s" stroke-width="%s"/>`+"\n",
		nid, num(n.Pos.X), num(n.Pos.Y), num(end.X), num(end.Y), esc(colour), num(width))
}

// text writes a placed label. Inside labels are centred; outside labels
// are anchored on the side facing their anchor, so a real font that is
// a little wider or narrower than the measurement grows away from it.
func (r *renderer) text(l *scene.Label, st scene.Style, centred bool) {
	if l.Angle != 0 {
		// a name set along its feature: the text upright in its own
		// frame, turned about its centre
		c := l.Box.Center()
		r.printf(`<g transform="rotate(%s %s %s)">`+"\n", num(l.Angle), num(c.X), num(c.Y))
		ll := *l
		ll.Box, ll.Angle = label.Frame(l), 0
		r.text(&ll, st, true)
		r.printf("</g>\n")
		return
	}
	f := label.FontOf(st)
	anchor, x := "middle", l.Box.Center().X
	if !centred {
		switch l.Dir {
		case scene.E, scene.NE, scene.SE:
			anchor, x = "start", l.Box.Min.X
		case scene.W, scene.NW, scene.SW:
			anchor, x = "end", l.Box.Max.X
		}
	}
	// Each line is a <text> of its own: text pulled out of the SVG
	// (search, a screen reader, a check) then reads "Cacilhas" and "ferry
	// · MTS only" as two strings, never "Cacilhasferry · MTS only".
	color := or(st.FontColor, "black")
	for i, line := range l.DrawLines() {
		r.textLine(x, l.Box.Min.Y+l.Ascent+float64(i)*l.LineHeight, line, f, anchor, color)
	}
	if l.Sub != "" {
		sf := label.SubFont(f)
		sf.Size = l.SubSize
		r.textLine(x, l.Box.Min.Y+l.SubTop, l.Sub, sf, anchor, or(st.FontColor, subColour))
	}
	if len(l.Badges) > 0 {
		halo := r.halo
		r.halo = false
		r.badges(l, f, anchor, x)
		r.halo = halo
	}
}

// attribution draws the credits line small at the foot of the canvas
// (label.AttributionBox, which the solver keeps clear).
func (r *renderer) attribution() {
	b := label.AttributionBox(r.s, nil)
	if b.Empty() {
		return
	}
	f := label.AttributionFont(r.s)
	r.textLine(b.Min.X, b.Min.Y+0.77*f.Size, r.s.Attribution, f, "start", "#6b6b6b")
}

// pill draws the rounded box behind a label set on a pill (a
// connection's), in colour c.
func (r *renderer) pill(l *scene.Label, c string) {
	b := l.Box
	r.printf(`<rect x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"/>`+"\n",
		num(b.Min.X), num(b.Min.Y), num(b.W()), num(b.H()), num(b.H()/2), esc(c))
}

// leader draws a label's leader line: thin and grey, with a white
// halo so that it reads across the lines it crosses.
func (r *renderer) leader(pl geom.Polyline) {
	var d strings.Builder
	for i, p := range pl {
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString(" L")
		}
		d.WriteString(num(p.X) + " " + num(p.Y))
	}
	r.printf(`<path d="%s" fill="none" stroke="white" stroke-width="2" stroke-linecap="round"/>`+"\n", d.String())
	r.printf(`<path d="%s" fill="none" stroke="#555555" stroke-width="0.6" stroke-linecap="round"/>`+"\n", d.String())
}

// badges draws a label's badge row: pills in the line colours with the
// names in white, aligned as the text is.
func (r *renderer) badges(l *scene.Label, f text.Font, anchor string, x float64) {
	bf := label.BadgeFont(f)
	bf.Size = l.BadgeSize
	widths := l.BadgeWidths
	if len(widths) != len(l.Badges) {
		widths = label.BadgeWidths(text.Default, l.Badges, f)
	}
	total := 0.0
	for i, w := range widths {
		if i > 0 {
			total += label.BadgeSpace * bf.Size
		}
		total += w
	}
	left := x
	switch anchor {
	case "middle":
		left = x - total/2
	case "end":
		left = x - total
	}
	h := label.BadgeHeight * bf.Size
	top := l.Box.Min.Y + l.BadgeTop
	for i, b := range l.Badges {
		w := widths[i]
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"/>`+"\n",
			num(left), num(top), num(w), num(h), num(h/2), esc(or(b.Colour, "#444")))
		r.textLine(left+w/2, top+h/2+0.35*bf.Size, b.Text, bf, "middle", "white")
		left += w + label.BadgeSpace*bf.Size
	}
}

// subColour is a sublabel's colour when the style names none.
const subColour = "#555"

func (r *renderer) textLine(x, y float64, s string, f text.Font, anchor, color string) {
	r.printf(`<text x="%s" y="%s" font-family="%s" font-size="%s"`, num(x), num(y), esc(f.Family), num(f.Size))
	if f.Bold {
		r.printf(` font-weight="bold"`)
	}
	if f.Italic {
		r.printf(` font-style="italic"`)
	}
	if anchor != "start" {
		r.printf(` text-anchor="%s"`, anchor)
	}
	if r.halo {
		w := r.haloWidth
		if w <= 0 {
			w = 0.28
		}
		r.printf(` stroke="%s" stroke-width="%s" stroke-linejoin="round" paint-order="stroke"`, esc(or(r.haloColour, "white")), num(w*f.Size))
	}
	r.printf(` fill="%s">%s</text>`+"\n", esc(color), esc(s))
}

func (r *renderer) legend() {
	s := r.s
	b := s.Legend.Box
	if b.Empty() {
		return
	}
	f := label.LegendFont(s)
	row := f.Size * 1.2 * 1.15
	r.printf(`<g id="legend">` + "\n")
	ls := s.Legend.Style
	r.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="%s" stroke="%s"/>`+"\n",
		num(b.Min.X), num(b.Min.Y), num(b.W()), num(b.H()), esc(or(ls.Fill, "white")), esc(or(ls.Stroke, "#888")))
	y := b.Min.Y + label.LegendPad
	ascent := 0.77 * f.Size
	if t := s.Legend.Heading; t != "" {
		hf := label.HeadingFont(s)
		r.textLine(b.Min.X+label.LegendPad, y+0.8*hf.Size, t, hf, "start", or(ls.FontColor, "#111"))
		y += hf.Size * 1.25
	}
	if t := s.Legend.Subheading; t != "" {
		sf := label.SubheadingFont(s)
		r.textLine(b.Min.X+label.LegendPad, y+0.85*sf.Size, t, sf, "start", subColour)
		y += sf.Size * 1.35
	}
	entries := s.LegendEntries()
	if !s.Legend.Show {
		entries = nil
	}
	if (s.Legend.Heading != "" || s.Legend.Subheading != "") && len(entries) > 0 {
		y += 0.5 * label.FontOf(s.Default).Size
	}
	if s.Legend.Title != "" && len(entries) > 0 {
		r.printf(`<text x="%s" y="%s" font-family="%s" font-size="%s" font-weight="bold">%s</text>`+"\n",
			num(b.Min.X+label.LegendPad), num(y+ascent+(row-f.Size)/2), esc(f.Family), num(f.Size), esc(s.Legend.Title))
		y += row
	}
	cols := max(s.Legend.Columns, 1)
	rows := (len(entries) + cols - 1) / cols
	y0 := y
	for i, e := range entries {
		x := b.Min.X + label.LegendPad
		if cols > 1 {
			x += float64(i/rows) * (s.Legend.ColumnWidth + label.LegendColumnGap)
			y = y0 + float64(i%rows)*row
		}
		mid := y + row/2
		if e.Kind == "heading" {
			r.printf(`<text x="%s" y="%s" font-family="%s" font-size="%s" font-weight="bold" fill="%s">%s</text>`+"\n",
				num(x), num(y+ascent+(row-f.Size)/2), esc(f.Family), num(f.Size), esc(or(ls.FontColor, "black")), esc(e.Text))
			y += row
			continue
		}
		if e.Kind == "line" {
			if c := r.s.CasingOf(e.Style); c != "" {
				r.printf(`<line x1="%s" y1="%s" x2="%s" y2="%s"`, num(x), num(mid), num(x+label.LegendSwatch), num(mid))
				r.paint(scene.Style{Stroke: c, StrokeWidth: or1(e.Style.StrokeWidth) + 2*scene.CasingWidth}, "black", "none", 1)
				r.printf("/>\n")
			}
			r.printf(`<line x1="%s" y1="%s" x2="%s" y2="%s"`, num(x), num(mid), num(x+label.LegendSwatch), num(mid))
			// The width the map draws the line with (1 when unset, as
			// paint has it), so legend and map match.
			st := e.Style
			r.paint(scene.Style{Stroke: st.Stroke, StrokeWidth: st.StrokeWidth, Dash: st.Dash}, "black", "none", 1)
		} else {
			r.printf(`<rect x="%s" y="%s" width="%s" height="%s"`, num(x), num(mid-row*0.3), num(label.LegendSwatch), num(row*0.6))
			r.paint(e.Style, "black", "#dddddd", 1)
		}
		r.printf("/>\n")
		lines := []string{e.Text}
		if i < len(s.Legend.Wrapped) && len(s.Legend.Wrapped[i]) > 0 {
			lines = s.Legend.Wrapped[i]
		}
		for k, l := range lines {
			dy := float64(k) * label.LegendWrapLine(f.Size)
			r.printf(`<text x="%s" y="%s" font-family="%s" font-size="%s" fill="%s">%s</text>`+"\n",
				num(x+label.LegendSwatch+label.LegendGap), num(y+dy+ascent+(row-f.Size)/2), esc(f.Family), num(f.Size),
				esc(or(e.Style.FontColor, or(ls.FontColor, "black"))), esc(l))
		}
		y += row + float64(len(lines)-1)*label.LegendWrapLine(f.Size)
	}
	if cols > 1 {
		y = y0 + float64(rows)*row
	}
	if notes := s.LegendNotes(); len(notes) > 0 {
		nf := label.NoteFont(s)
		if len(entries) > 0 || s.Legend.Heading != "" || s.Legend.Subheading != "" {
			y += label.NoteGap * nf.Size
		}
		for _, n := range notes {
			r.textLine(b.Min.X+label.LegendPad, y+0.85*nf.Size, n, nf, "start", subColour)
			y += nf.Size * text.LineGap
		}
	}
	r.printf("</g>\n")
}

// or1 is w, or 1 when unset (the width an unstyled line is drawn with).
func or1(w float64) float64 {
	if w <= 0 {
		return 1
	}
	return w
}

// figure writes a figure's panels over and beside its main drawing:
// each in its box, on white, framed, with its caption over it; an
// inset's outline round its place on the main drawing and its leader.
// A panel's ids and references are prefixed with "panel-ID-" so that
// they stay unique in the document.
func (r *renderer) figure(f *scene.Figure, opt Options) {
	for _, p := range f.Panels {
		if !p.Outline.Empty() {
			o := p.Outline
			r.printf(`<rect id="%s" x="%s" y="%s" width="%s" height="%s" rx="2" fill="none" stroke="#333333" stroke-width="0.8" stroke-dasharray="3 2"/>`+"\n",
				id("outline-", p.ID), num(o.Min.X), num(o.Min.Y), num(o.W()), num(o.H()))
		}
		if len(p.Leader) > 1 {
			a, b := p.Leader[0], p.Leader[len(p.Leader)-1]
			r.printf(`<path d="M%s %s L%s %s" fill="none" stroke="white" stroke-width="2.4" stroke-linecap="round"/>`+"\n", num(a.X), num(a.Y), num(b.X), num(b.Y))
			r.printf(`<path d="M%s %s L%s %s" fill="none" stroke="#333333" stroke-width="0.8" stroke-linecap="round"/>`+"\n", num(a.X), num(a.Y), num(b.X), num(b.Y))
		}
	}
	for _, p := range f.Panels {
		pfx := id("panel-", p.ID) + "-"
		b := p.Box
		r.printf(`<g id="%s">`+"\n", id("panel-", p.ID))
		slot := b.Union(p.Caption)
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="white" stroke="none"/>`+"\n",
			num(slot.Min.X), num(slot.Min.Y), num(slot.W()), num(slot.H()))
		if !p.Caption.Empty() {
			cs := r.s.Default
			fnt := label.LegendFont(p.Scene)
			fnt.Bold = true
			c := p.Caption
			r.textLine(c.Min.X+2, c.Max.Y-float64(0.3*fnt.Size), p.Title, fnt, "start", or(cs.FontColor, "#222222"))
		}
		v := p.Scene.View()
		k := p.Scale()
		sub := &renderer{s: p.Scene}
		sub.body(p.Scene, v, opt)
		frag := strings.ReplaceAll(sub.buf.String(), ` id="`, ` id="`+pfx)
		frag = strings.ReplaceAll(frag, `url(#`, `url(#`+pfx)
		r.printf(`<g transform="translate(%s %s) scale(%s)">`+"\n", num(b.Min.X-float64(v.Min.X*k)), num(b.Min.Y-float64(v.Min.Y*k)), strconv.FormatFloat(k, 'f', 4, 64))
		r.buf.WriteString(frag)
		r.printf("</g>\n")
		r.printf(`<rect x="%s" y="%s" width="%s" height="%s" fill="none" stroke="#888888" stroke-width="0.6"/>`+"\n",
			num(b.Min.X), num(b.Min.Y), num(b.W()), num(b.H()))
		r.printf("</g>\n")
	}
}

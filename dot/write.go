// Package dot writes a scene as Graphviz DOT. Reading DOT needs Graphviz
// itself and lives in the gv package, which also lays scenes out; this
// package stays pure Go so the core has no heavy dependencies.
package dot

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Options tune Write.
type Options struct {
	// Positions writes the layout (pos, width, height, bb) in Graphviz's
	// convention: points, y growing upwards. Nodes must be positioned.
	Positions bool
	// Layout writes the scene as input for a Graphviz layout: node sizes
	// fixed to the measured ones (Size), an iw_id attribute on every edge
	// and group so results can be matched back, outside labels left out
	// (the label solver places them) and pinned nodes as pos="x,y!".
	Layout bool
}

// Extra keys this package reads and writes start with this prefix.
const Prefix = "dot:"

// Write writes s as DOT.
func Write(w io.Writer, s *scene.Scene, opt Options) error {
	wr := &writer{s: s, opt: opt}
	wr.write()
	_, err := w.Write(wr.buf.Bytes())
	return err
}

// Bytes is Write into a byte slice.
func Bytes(s *scene.Scene, opt Options) []byte {
	var b bytes.Buffer
	_ = Write(&b, s, opt)
	return b.Bytes()
}

type writer struct {
	s     *scene.Scene
	opt   Options
	buf   bytes.Buffer
	flipY float64 // Graphviz y = flipY - scene y
}

// ID quotes a DOT identifier when it needs quoting.
func ID(s string) string {
	if s != "" && isPlainID(s) {
		return s
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}

func isPlainID(s string) bool {
	switch strings.ToLower(s) {
	case "node", "edge", "graph", "digraph", "subgraph", "strict":
		return false
	}
	if _, err := strconv.ParseFloat(s, 64); err == nil && !strings.ContainsAny(s, "eE+") {
		return true
	}
	for i, c := range s {
		letter := c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
		digit := i > 0 && c >= '0' && c <= '9'
		if !letter && !digit {
			return false
		}
	}
	return true
}

// labelText escapes a label for DOT: newlines become \n, a backslash is
// doubled so Graphviz's own escapes (\N, \l) do not fire.
func labelText(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}

func num(f float64) string {
	f = math.Round(f*1000) / 1000
	if f == 0 {
		return "0"
	}
	return strconv.FormatFloat(f, 'f', -1, 64)
}

type attrs struct {
	keys []string
	vals map[string]string
}

// set sets a value that is already DOT syntax.
func (a *attrs) set(k, v string) {
	if a.vals == nil {
		a.vals = map[string]string{}
	}
	if _, ok := a.vals[k]; !ok {
		a.keys = append(a.keys, k)
	}
	a.vals[k] = v
}

// str sets a value, quoted as needed.
func (a *attrs) str(k, v string) { a.set(k, ID(v)) }

func (a *attrs) extra(p scene.Props, skip map[string]bool) {
	for _, k := range p.Keys() {
		if name, ok := strings.CutPrefix(k, Prefix); ok && !skip[name] {
			if _, set := a.vals[name]; !set {
				a.str(name, p[k])
			}
		}
	}
}

func (a *attrs) String() string {
	if len(a.keys) == 0 {
		return ""
	}
	parts := make([]string, len(a.keys))
	for i, k := range a.keys {
		parts[i] = ID(k) + "=" + a.vals[k]
	}
	return " [" + strings.Join(parts, ", ") + "]"
}

func (w *writer) printf(format string, a ...any) { fmt.Fprintf(&w.buf, format, a...) }

func (w *writer) write() {
	s := w.s
	if w.opt.Positions {
		w.flipY = s.Canvas.Max.Y + s.Canvas.Min.Y
	}
	kw := "graph"
	if s.Directed {
		kw = "digraph"
	}
	if s.Strict {
		kw = "strict " + kw
	}
	w.printf("%s %s {\n", kw, ID(or(s.Name, "G")))
	var ga attrs
	if len(s.Assertions) > 0 {
		src := make([]string, len(s.Assertions))
		for i, a := range s.Assertions {
			src[i] = a.Source
		}
		ga.str("assert", strings.Join(src, "; "))
	}
	if s.Legend.Show {
		ga.str("legend", or(s.Legend.Title, "true"))
		if s.Legend.Corner != "" {
			ga.str("legendpos", string(s.Legend.Corner))
		}
	}
	if s.StyleSheet != "" && !w.opt.Layout {
		ga.str("style", s.StyleSheet)
	}
	if w.opt.Positions && !s.Canvas.Empty() {
		ga.str("bb", fmt.Sprintf("%s,%s,%s,%s", num(s.Canvas.Min.X), num(0), num(s.Canvas.Max.X), num(s.Canvas.H())))
	}
	ga.extra(s.Extra, map[string]bool{"bb": w.opt.Positions || w.opt.Layout})
	for _, k := range ga.keys {
		w.printf("\t%s=%s;\n", ID(k), ga.vals[k])
	}

	// Groups nest: write the top-level ones, each with its children.
	child := map[string]bool{}
	for _, g := range s.Groups {
		for _, c := range g.Groups {
			child[c] = true
		}
	}
	written := map[string]bool{}
	for _, g := range s.Groups {
		if !child[g.ID] {
			w.group(g, "\t", written, 0)
		}
	}
	for _, n := range s.Nodes {
		if !written[n.ID] {
			w.node(n, "\t")
		}
	}
	for i, e := range s.Edges {
		w.edge(i, e, "")
	}
	if !w.opt.Layout {
		// left out of the drawing, kept in the source: read back as left out
		for _, o := range s.Omitted {
			w.edge(-1, o.Edge, o.Reason)
		}
	}
	w.printf("}\n")
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func (w *writer) group(g *scene.Group, indent string, written map[string]bool, depth int) {
	if depth > len(w.s.Groups) {
		return
	}
	name := g.ID
	if g.Kind == "cluster" && !strings.HasPrefix(name, "cluster") {
		name = "cluster_" + name
	}
	w.printf("%ssubgraph %s {\n", indent, ID(name))
	var a attrs
	if g.Label != nil && g.Label.Text != "" {
		a.set("label", labelText(g.Label.Text))
	}
	w.style(&a, g.Style, "group")
	if g.Class != "" {
		a.str("class", g.Class)
	}
	if g.Layer != "" {
		a.str("layer", g.Layer)
	}
	if w.opt.Layout {
		a.str("iw_id", g.ID)
	}
	if w.opt.Positions && !g.Bounds.Empty() {
		a.str("bb", fmt.Sprintf("%s,%s,%s,%s", num(g.Bounds.Min.X), num(w.flipY-g.Bounds.Max.Y), num(g.Bounds.Max.X), num(w.flipY-g.Bounds.Min.Y)))
	}
	a.extra(g.Extra, map[string]bool{"bb": true})
	for _, k := range a.keys {
		w.printf("%s\t%s=%s;\n", indent, ID(k), a.vals[k])
	}
	for _, id := range g.Groups {
		if c := w.s.Group(id); c != nil {
			w.group(c, indent+"\t", written, depth+1)
		}
	}
	for _, m := range g.Members {
		if n := w.s.Node(m); n != nil {
			if written[m] {
				w.printf("%s\t%s;\n", indent, ID(m))
			} else {
				written[m] = true
				w.node(n, indent+"\t")
			}
		}
	}
	w.printf("%s}\n", indent)
}

// shapeName maps a model shape to DOT.
func shapeName(sh scene.Shape) (string, string) {
	switch sh {
	case scene.Box:
		return "box", ""
	case scene.RoundBox, scene.Capsule:
		return "box", "rounded"
	case scene.Ellipse, "":
		return "ellipse", ""
	case scene.Circle:
		return "circle", ""
	case scene.DoubleCircle:
		return "doublecircle", ""
	case scene.Point:
		return "point", ""
	case scene.Diamond:
		return "diamond", ""
	case scene.Plain:
		return "plaintext", ""
	}
	return string(sh), ""
}

func (w *writer) style(a *attrs, st scene.Style, kind string) []string {
	var styles []string
	if st.Stroke != "" {
		a.str("color", st.Stroke)
	}
	if st.Fill != "" && st.Fill != "none" {
		a.str("fillcolor", st.Fill)
		if kind != "edge" {
			styles = append(styles, "filled")
		}
	}
	if st.StrokeWidth != 0 {
		a.set("penwidth", num(st.StrokeWidth))
	}
	if len(st.Dash) > 0 {
		if len(st.Dash) >= 2 && st.Dash[0] <= st.Dash[1] {
			styles = append(styles, "dotted")
		} else {
			styles = append(styles, "dashed")
		}
	}
	if st.FontFamily != "" {
		a.str("fontname", st.FontFamily)
	}
	if st.FontSize != 0 {
		a.set("fontsize", num(st.FontSize))
	}
	if st.FontColor != "" {
		a.str("fontcolor", st.FontColor)
	}
	if kind == "edge" {
		if st.Arrow != "" {
			a.str("arrowhead", arrowName(st.Arrow))
		}
		if st.ArrowTail != "" {
			a.str("arrowtail", arrowName(st.ArrowTail))
			a.str("dir", "both")
		}
	}
	if kind != "node" && len(styles) > 0 {
		a.str("style", strings.Join(styles, ","))
	}
	return styles
}

func arrowName(s string) string {
	if s == "open" {
		return "vee"
	}
	return s
}

func (w *writer) node(n *scene.Node, indent string) {
	var a attrs
	shape, extraStyle := shapeName(n.Shape)
	if orig, ok := n.Extra[Prefix+"shape"]; ok {
		shape = orig
	}
	if n.Label != nil {
		if n.Label.Text != n.ID {
			a.set("label", labelText(n.Label.Text))
		}
	} else if n.Shape != scene.Point {
		a.set("label", `""`)
	}
	if n.XLabel != nil && n.XLabel.Text != "" && !w.opt.Layout {
		a.set("xlabel", labelText(n.XLabel.Text))
		if d := n.XLabel.Hint.Dir; d != "" {
			a.str("labeldir", string(d))
		}
	}
	a.str("shape", shape)
	styles := w.style(&a, n.Style, "node")
	if extraStyle != "" {
		styles = append(styles, extraStyle)
	}
	if len(styles) > 0 {
		a.str("style", strings.Join(styles, ","))
	}
	if n.Class != "" {
		a.str("class", n.Class)
	}
	if n.Layer != "" {
		a.str("layer", n.Layer)
	}
	if (w.opt.Layout || w.opt.Positions) && n.Size.X > 0 && n.Size.Y > 0 {
		a.set("width", num(n.Size.X/72))
		a.set("height", num(n.Size.Y/72))
		if w.opt.Layout {
			a.str("fixedsize", "true")
		}
	} else if n.Size.X > 0 && n.Size.Y > 0 {
		a.set("width", num(n.Size.X/72))
		a.set("height", num(n.Size.Y/72))
	}
	switch {
	case w.opt.Positions && n.Positioned:
		a.str("pos", num(n.Pos.X)+","+num(w.flipY-n.Pos.Y))
	case w.opt.Layout && n.Pinned && n.Positioned:
		a.str("pos", num(n.Pos.X/72)+","+num(-n.Pos.Y/72)+"!")
	}
	skip := map[string]bool{"pos": true, "width": true, "height": true, "fixedsize": w.opt.Layout, "shape": true, "xlabel": w.opt.Layout}
	a.extra(n.Extra, skip)
	w.printf("%s%s%s;\n", indent, ID(n.ID), a.String())
}

// edge writes edge i of the scene; omitted, when not "", is why the
// drawing leaves it out (Scene.Omitted), written as iw_omitted.
func (w *writer) edge(i int, e *scene.Edge, omitted string) {
	op := "--"
	if w.s.Directed {
		op = "->"
	}
	var a attrs
	if e.Label != nil && e.Label.Text != "" {
		a.set("label", labelText(e.Label.Text))
	}
	if !w.opt.Layout {
		if e.HeadLabel != nil && e.HeadLabel.Text != "" {
			a.set("headlabel", labelText(e.HeadLabel.Text))
		}
		if e.TailLabel != nil && e.TailLabel.Text != "" {
			a.set("taillabel", labelText(e.TailLabel.Text))
		}
	}
	w.style(&a, e.Style, "edge")
	if e.Line != "" {
		a.str("line", e.Line)
	}
	if e.Class != "" {
		a.str("class", e.Class)
	}
	if e.Layer != "" {
		a.str("layer", e.Layer)
	}
	if w.opt.Layout {
		a.str("iw_id", strconv.Itoa(i))
	} else if e.ID != "" && e.ID != e.From+op+e.To {
		a.str("id", e.ID)
	}
	if w.opt.Positions && len(e.Route) > 0 {
		var parts []string
		if e.HeadEnd != nil {
			parts = append(parts, "e,"+w.pt(*e.HeadEnd))
		}
		if e.TailEnd != nil {
			parts = append(parts, "s,"+w.pt(*e.TailEnd))
		}
		for _, p := range e.Route {
			parts = append(parts, w.pt(p))
		}
		a.str("pos", strings.Join(parts, " "))
	}
	if omitted != "" {
		a.str("iw_omitted", omitted)
	}
	skip := map[string]bool{"pos": true, "lp": true, "head_lp": true, "tail_lp": true, "id": true}
	a.extra(e.Extra, skip)
	from, to := ID(e.From), ID(e.To)
	if e.FromPort != "" {
		from += ":" + port(e.FromPort)
	}
	if e.ToPort != "" {
		to += ":" + port(e.ToPort)
	}
	w.printf("\t%s %s %s%s;\n", from, op, to, a.String())
}

// port writes "p" or "p:n" with each part quoted as needed.
func port(p string) string {
	parts := strings.SplitN(p, ":", 2)
	for i := range parts {
		parts[i] = ID(parts[i])
	}
	return strings.Join(parts, ":")
}

func (w *writer) pt(p geom.Point) string { return num(p.X) + "," + num(w.flipY-p.Y) }

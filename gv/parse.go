// Package gv reads DOT and lays scenes out with Graphviz, compiled to
// WebAssembly and run in pure Go (github.com/goccy/go-graphviz). It is a
// separate package so the core of InqWire stays light: only programs
// that import gv carry Graphviz.
//
// DOT is parsed by Graphviz itself, so every DOT file Graphviz accepts
// reads the same here. What the scene model has no field for is kept in
// each element's Extra under "dot:name" and written back by package dot.
//
// Beyond Graphviz's own attributes, InqWire reads a few of its own:
//
//	graph:  assert="on:red:Rossio; not-via:blue:Rossio"   assertions
//	        legend=true | legend="Title"   legendpos=se|sw|ne|nw
//	        reflow=false                   inqwire.Draw keeps the layout as written
//	        reduce=true | reduce=false     leave out the edges a longer path implies, always or never
//	edge:   iw_omitted=implied             written back: an edge the drawing left out (Scene.Omitted)
//	node:   labeldir=ne                    preferred side of the xlabel
//	        importance=minor|normal|major|key  whether the xlabel may give way
//	edge:   importance=minor|…             the same for the edge's labels
//	edge:   line=red                       the edge is a piece of line "red"
package gv

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/goccy/go-graphviz"
	"github.com/goccy/go-graphviz/cgraph"

	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Parse reads DOT source into a scene. Nothing is laid out yet; call
// Layout for positions. The context is passed to Graphviz.
//
// Parse holds the package's Graphviz lock (see Layout): it is safe to
// call from several goroutines.
func Parse(ctx context.Context, src []byte) (*scene.Scene, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	if err := ctx.Err(); err != nil { // cancelled while waiting
		return nil, err
	}
	g, err := graphviz.ParseBytes(src)
	if err != nil {
		return nil, fmt.Errorf("dot: %w", err)
	}
	if g == nil {
		return nil, fmt.Errorf("dot: no graph in the input")
	}
	defer func() { _ = g.Close() }()
	name, _ := g.Name()
	s := scene.New(name)
	s.Strict, s.Directed = header(src)
	r := &reader{s: s, g: g}
	if err := r.read(); err != nil {
		return nil, err
	}
	return s, nil
}

// header reads "strict" and "graph"/"digraph" from the start of the
// source (go-graphviz does not expose them).
func header(src []byte) (strict, directed bool) {
	toks := tokens(string(src), 3)
	for _, t := range toks {
		switch strings.ToLower(t) {
		case "strict":
			strict = true
		case "digraph":
			return strict, true
		case "graph":
			return strict, false
		}
	}
	return strict, false
}

// tokens returns the first n words, skipping comments.
func tokens(s string, n int) []string {
	var out []string
	for len(s) > 0 && len(out) < n {
		switch {
		case strings.HasPrefix(s, "//") || strings.HasPrefix(s, "#"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return out
			}
			s = s[i+1:]
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return out
			}
			s = s[i+2:]
		case unicode.IsSpace(rune(s[0])) || s[0] == '\xef' || s[0] == '\xbb' || s[0] == '\xbf':
			s = s[1:]
		default:
			i := strings.IndexFunc(s, func(r rune) bool { return !unicode.IsLetter(r) })
			if i <= 0 {
				return out
			}
			out = append(out, s[:i])
			s = s[i:]
		}
	}
	return out
}

type reader struct {
	s *scene.Scene
	g *cgraph.Graph
	// laid is set when the source is Graphviz output (it has a bb): its
	// positions are then read, in points with y up below top.
	laid bool
	top  float64
}

func (r *reader) flip(x, y float64) geom.Point { return geom.Pt(x, r.top-y) }

// attrNames lists the attributes declared for a kind of object.
func (r *reader) attrNames(kind int) []string {
	var out []string
	sym, err := r.g.NextAttr(kind, nil)
	for sym != nil && err == nil {
		out = append(out, sym.Name())
		sym, err = r.g.NextAttr(kind, sym)
	}
	return out
}

type getter interface{ GetStr(string) string }

// values reads every declared attribute with a non-empty value.
func values(o getter, names []string) map[string]string {
	out := map[string]string{}
	for _, n := range names {
		if v := o.GetStr(n); v != "" {
			out[n] = v
		}
	}
	return out
}

func (r *reader) read() error {
	s := r.s
	gattrs := values(r.g, r.attrNames(int(cgraph.GRAPH)))
	if bb, ok := rect(gattrs["bb"]); ok {
		r.laid, r.top = true, bb.Max.Y
		s.Canvas = geom.R(bb.Min.X, 0, bb.W(), bb.H())
	}
	for k, v := range gattrs {
		switch k {
		case "assert":
			s.Assertions = append(s.Assertions, scene.ParseAssertions(v)...)
		case "legend":
			s.Legend.Show = v != "false" && v != "0"
			if v != "true" && v != "1" && s.Legend.Show {
				s.Legend.Title = v
			}
		case "legendpos":
			s.Legend.Corner, _ = scene.ParseCompass(v)
		case "bb", "lp", "lwidth", "lheight":
			// layout output; recomputed
		case "style":
			if SheetName(v) {
				s.StyleSheet = v // InqWire's style sheet, never Graphviz's
				continue
			}
			s.Extra[dot.Prefix+k] = v
		default:
			s.Extra[dot.Prefix+k] = v
		}
	}
	readRouting(s)
	nodeAttrs := r.attrNames(int(cgraph.NODE))
	edgeAttrs := r.attrNames(int(cgraph.EDGE))
	n, err := r.g.FirstNode()
	for n != nil && err == nil {
		if err := r.node(n, nodeAttrs); err != nil {
			return err
		}
		n, err = r.g.NextNode(n)
	}
	if err != nil {
		return err
	}
	seen := map[string]int{}
	n, err = r.g.FirstNode()
	for n != nil && err == nil {
		e, eerr := r.g.FirstOut(n)
		for e != nil && eerr == nil {
			if err := r.edge(e, edgeAttrs, seen); err != nil {
				return err
			}
			e, eerr = r.g.NextOut(e)
		}
		n, err = r.g.NextNode(n)
	}
	if err != nil {
		return err
	}
	graphAttrs := r.attrNames(int(cgraph.GRAPH))
	_, err = r.subgraphs(r.g, graphAttrs, 0)
	return err
}

// unescape applies Graphviz's label escapes: \n \l \r end a line, \N is
// the object's name, \G the graph's, \T and \H an edge's ends, \E the edge.
func unescape(s string, names map[byte]string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch c := s[i]; c {
		case 'n', 'l', 'r':
			b.WriteByte('\n')
		case 'N', 'G', 'T', 'H', 'E':
			b.WriteString(names[c])
		default:
			b.WriteByte(c)
		}
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// recordLabel turns a record label into plain lines and its port names.
func recordLabel(s string) (string, []string) {
	var ports []string
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			if i+1 < len(s) {
				i++
				b.WriteByte(s[i])
			}
		case '{', '}':
		case '|':
			b.WriteByte('\n')
		case '<':
			j := strings.IndexByte(s[i:], '>')
			if j < 0 {
				b.WriteString(s[i:])
				i = len(s)
				continue
			}
			ports = append(ports, strings.TrimSpace(s[i+1:i+j]))
			i += j
		default:
			b.WriteByte(c)
		}
	}
	lines := strings.Split(b.String(), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return strings.Join(lines, "\n"), ports
}

// graphvizStyles are the words of Graphviz's own style attribute.
var graphvizStyles = map[string]bool{"filled": true, "rounded": true, "dashed": true, "dotted": true, "bold": true, "solid": true,
	"invis": true, "invisible": true, "striped": true, "wedged": true, "radial": true, "diagonals": true, "tapered": true}

// SheetName reports whether a root graph's style attribute names an
// InqWire style sheet ("pocket-guide", "plain.toml") rather than
// Graphviz's style words (filled, rounded, …), which a root graph's
// style sets for its clusters.
func SheetName(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	for w := range styleWords(v) {
		if graphvizStyles[w] || strings.HasPrefix(w, "setlinewidth") {
			return false
		}
	}
	return true
}

func styleWords(v string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
		out[strings.TrimSpace(strings.ToLower(w))] = true
	}
	return out
}

// firstColor takes the first colour of a Graphviz colour list.
func firstColor(v string) string {
	if i := strings.IndexAny(v, ":;"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

// readStyle maps the common Graphviz style attributes; it removes what
// it used from a, so the rest can go to Extra.
func readStyle(a map[string]string, kind string) scene.Style {
	var st scene.Style
	words := styleWords(a["style"])
	if c, ok := a["color"]; ok {
		st.Stroke = firstColor(c)
		delete(a, "color")
	}
	if c, ok := a["pencolor"]; ok && kind == "group" {
		st.Stroke = firstColor(c)
		delete(a, "pencolor")
	}
	if words["filled"] || (kind == "edge" && a["fillcolor"] != "") {
		switch {
		case a["fillcolor"] != "":
			st.Fill = firstColor(a["fillcolor"])
		case st.Stroke != "":
			st.Fill = st.Stroke
		default:
			st.Fill = "lightgrey"
		}
	}
	delete(a, "fillcolor")
	if v, ok := a["penwidth"]; ok {
		st.StrokeWidth, _ = strconv.ParseFloat(v, 64)
		delete(a, "penwidth")
	}
	if words["bold"] && st.StrokeWidth == 0 {
		st.StrokeWidth = 2
	}
	switch {
	case words["dashed"]:
		st.Dash = []float64{5, 2}
	case words["dotted"]:
		st.Dash = []float64{1, 5}
	}
	if words["invis"] {
		st.Stroke, st.Fill, st.FontColor = "none", "none", "none"
	}
	if v, ok := a["fontname"]; ok {
		st.FontFamily = v
		delete(a, "fontname")
	}
	if v, ok := a["fontsize"]; ok {
		st.FontSize, _ = strconv.ParseFloat(v, 64)
		delete(a, "fontsize")
	}
	if v, ok := a["fontcolor"]; ok && st.FontColor == "" {
		st.FontColor = v
	}
	delete(a, "fontcolor")
	if kind == "edge" {
		dir := a["dir"]
		head, tail := a["arrowhead"], a["arrowtail"]
		switch dir {
		case "none":
			st.Arrow = "none"
		case "both":
			st.Arrow, st.ArrowTail = or(head, "normal"), or(tail, "normal")
		case "back":
			st.Arrow, st.ArrowTail = "none", or(tail, "normal")
		default:
			if head != "" {
				st.Arrow = head
			}
		}
		if st.Arrow == "vee" {
			st.Arrow = "open"
		}
		if st.ArrowTail == "vee" {
			st.ArrowTail = "open"
		}
		delete(a, "dir")
		delete(a, "arrowhead")
		delete(a, "arrowtail")
	}
	// What style said beyond the parts mapped here stays for the writer.
	rest := []string{}
	for _, w := range strings.FieldsFunc(a["style"], func(r rune) bool { return r == ',' }) {
		switch strings.TrimSpace(strings.ToLower(w)) {
		case "filled", "dashed", "dotted", "bold", "solid", "rounded":
		default:
			rest = append(rest, strings.TrimSpace(w))
		}
	}
	if len(rest) > 0 {
		a["style"] = strings.Join(rest, ",")
	} else {
		delete(a, "style")
	}
	return st
}

func or(s, def string) string {
	if s == "" {
		return def
	}
	return s
}

func points(v string) (float64, float64, bool) {
	v = strings.TrimSuffix(strings.TrimSpace(v), "!")
	parts := strings.Split(v, ",")
	if len(parts) < 2 {
		return 0, 0, false
	}
	x, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	return x, y, err1 == nil && err2 == nil
}

func (r *reader) node(n *cgraph.Node, names []string) error {
	id, err := n.Name()
	if err != nil {
		return err
	}
	a := values(n, names)
	gname := r.s.Name
	node := &scene.Node{ID: id, Extra: scene.Props{}}
	shape := strings.ToLower(a["shape"])
	words := styleWords(a["style"])
	switch shape {
	case "box", "rect", "rectangle", "square":
		node.Shape = scene.Box
		if words["rounded"] {
			node.Shape = scene.RoundBox
		}
	case "", "ellipse", "oval":
		node.Shape = scene.Ellipse
	case "circle":
		node.Shape = scene.Circle
	case "doublecircle":
		node.Shape = scene.DoubleCircle
	case "point":
		node.Shape = scene.Point
	case "diamond":
		node.Shape = scene.Diamond
	case "plaintext", "plain", "none", "underline":
		node.Shape = scene.Plain
	case "record", "mrecord":
		node.Shape = scene.Box
		if shape == "mrecord" {
			node.Shape = scene.RoundBox
		}
		node.Extra[dot.Prefix+"shape"] = a["shape"]
	default:
		node.Shape = scene.Box
		node.Extra[dot.Prefix+"shape"] = a["shape"]
	}
	if shape != "" {
		node.Extra[scene.GivenShape] = "true" // a style sheet's shape leaves it alone
	}
	delete(a, "shape")
	text := id
	if raw, ok := a["label"]; ok {
		text = unescape(raw, map[byte]string{'N': id, 'G': gname})
	}
	delete(a, "label")
	if shape == "record" || shape == "mrecord" {
		var ports []string
		text, ports = recordLabel(text)
		for _, p := range ports {
			if p != "" {
				node.Ports = append(node.Ports, scene.Port{Name: p})
			}
		}
	}
	xl := a["xlabel"]
	delete(a, "xlabel")
	hint := scene.LabelHint{}
	if d, ok := scene.ParseCompass(a["labeldir"]); ok {
		hint.Dir = d
		delete(a, "labeldir")
	}
	switch {
	case node.Shape == scene.Point:
		// Graphviz draws no label on a point; a label given anyway is
		// taken as a label beside it (useful for map-like graphs).
		if xl == "" && text != id {
			xl = text
		}
	case text != "":
		node.Label = &scene.Label{Text: text}
	}
	imp, err := importanceOf(a)
	if err != nil {
		return fmt.Errorf("node %s: %w", id, err)
	}
	if xl != "" {
		node.XLabel = &scene.Label{Text: unescape(xl, map[byte]string{'N': id, 'G': gname}), Hint: hint, Importance: imp}
	}
	node.Style = readStyle(a, "node")
	if c, ok := a["class"]; ok {
		node.Class = c
		delete(a, "class")
	}
	if l, ok := a["layer"]; ok {
		node.Layer = l
		delete(a, "layer")
	}
	w, _ := strconv.ParseFloat(a["width"], 64)
	h, _ := strconv.ParseFloat(a["height"], 64)
	if w > 0 && h > 0 {
		node.Size = geom.Pt(w*72, h*72)
	} else if w > 0 || h > 0 {
		node.Size = geom.Pt(max(w, h)*72, max(w, h)*72)
		if shape != "circle" && shape != "point" && shape != "doublecircle" {
			node.Size = geom.Pt(w*72, h*72)
		}
	}
	delete(a, "width")
	delete(a, "height")
	if p, ok := a["pos"]; ok && r.laid {
		if x, y, ok := points(p); ok {
			node.Pos, node.Positioned = r.flip(x, y), true
		}
		delete(a, "pos")
	} else if p, ok := a["pos"]; ok {
		if x, y, ok := points(p); ok {
			node.Pinned = strings.HasSuffix(strings.TrimSpace(p), "!")
			// Input positions are in inches, y up (neato's convention).
			node.Pos, node.Positioned = geom.Pt(x*72, -y*72), true
		}
		delete(a, "pos")
	}
	for k, v := range a {
		node.Extra[dot.Prefix+k] = v
	}
	r.s.Nodes = append(r.s.Nodes, node)
	return nil
}

func (r *reader) edge(e *cgraph.Edge, names []string, seen map[string]int) error {
	t, err := e.Tail()
	if err != nil {
		return err
	}
	h, err := e.Head()
	if err != nil {
		return err
	}
	from, _ := t.Name()
	to, _ := h.Name()
	a := values(e, names)
	op := "--"
	if r.s.Directed {
		op = "->"
	}
	edge := &scene.Edge{From: from, To: to, Extra: scene.Props{}}
	edge.ID = a["id"]
	delete(a, "id")
	if edge.ID == "" {
		edge.ID = from + op + to
		seen[edge.ID]++
		if k := seen[edge.ID]; k > 1 {
			edge.ID += "#" + strconv.Itoa(k)
		}
	}
	esc := map[byte]string{'G': r.s.Name, 'T': from, 'H': to, 'E': edge.ID}
	imp, err := importanceOf(a)
	if err != nil {
		return fmt.Errorf("edge %s: %w", edge.ID, err)
	}
	for key, dst := range map[string]**scene.Label{"label": &edge.Label, "headlabel": &edge.HeadLabel, "taillabel": &edge.TailLabel} {
		if v := a[key]; v != "" {
			*dst = &scene.Label{Text: unescape(v, esc), Importance: imp}
		}
		delete(a, key)
	}
	edge.FromPort, edge.ToPort = a["tailport"], a["headport"]
	delete(a, "tailport")
	delete(a, "headport")
	edge.Style = readStyle(a, "edge")
	if l, ok := a["line"]; ok {
		edge.Line = l
		delete(a, "line")
		r.addStop(l, from, to)
	}
	if c, ok := a["class"]; ok {
		edge.Class = c
		delete(a, "class")
	}
	if l, ok := a["layer"]; ok {
		edge.Layer = l
		delete(a, "layer")
	}
	if r.laid {
		edge.Route, edge.HeadEnd, edge.TailEnd = spline(a["pos"], r.flip)
	}
	for _, k := range []string{"pos", "lp", "head_lp", "tail_lp", "xlp"} {
		delete(a, k)
	}
	omitted, isOmitted := a["iw_omitted"]
	delete(a, "iw_omitted")
	for k, v := range a {
		edge.Extra[dot.Prefix+k] = v
	}
	if isOmitted { // written back as left out of the drawing (dot.Options)
		r.s.Omitted = append(r.s.Omitted, scene.Omission{Edge: edge, Reason: omitted})
		return nil
	}
	r.s.Edges = append(r.s.Edges, edge)
	return nil
}

// importanceOf reads and removes InqWire's importance attribute.
func importanceOf(a map[string]string) (scene.Importance, error) {
	v, ok := a["importance"]
	if !ok {
		return scene.Normal, nil
	}
	delete(a, "importance")
	return scene.ParseImportance(v)
}

// addStop records the ends of an edge as stops of its line.
func (r *reader) addStop(line, from, to string) {
	l := r.s.Line(line)
	if l == nil {
		l = &scene.Line{ID: line, Label: line, Extra: scene.Props{}}
		r.s.Lines = append(r.s.Lines, l)
	}
	for _, id := range []string{from, to} {
		found := false
		for _, s := range l.Stops {
			if s == id {
				found = true
				break
			}
		}
		if !found {
			l.Stops = append(l.Stops, id)
		}
	}
}

// subgraphs reads the subgraphs of g as groups and returns their IDs.
func (r *reader) subgraphs(g *cgraph.Graph, names []string, depth int) ([]string, error) {
	var ids []string
	if depth > 64 {
		return nil, nil
	}
	sg, err := g.FirstSubGraph()
	for sg != nil && err == nil {
		name, _ := sg.Name()
		grp := &scene.Group{ID: name, Kind: "subgraph", Extra: scene.Props{}}
		if strings.HasPrefix(name, "cluster") {
			grp.Kind = "cluster"
		}
		r.s.Groups = append(r.s.Groups, grp)
		ids = append(ids, name)
		children, cerr := r.subgraphs(sg, names, depth+1)
		if cerr != nil {
			return nil, cerr
		}
		grp.Groups = children
		inChild := map[string]bool{}
		for _, c := range children {
			if cg := r.s.Group(c); cg != nil {
				for _, m := range r.s.AllMembers(cg) {
					inChild[m] = true
				}
			}
		}
		n, nerr := sg.FirstNode()
		for n != nil && nerr == nil {
			id, _ := n.Name()
			if !inChild[id] {
				grp.Members = append(grp.Members, id)
			}
			n, nerr = sg.NextNode(n)
		}
		a := map[string]string{}
		parent := values(g, names)
		for k, v := range values(sg, names) {
			// Keep what the subgraph sets itself; inherited values
			// equal to the parent's add nothing, except the label of a
			// cluster, which Graphviz draws even when inherited.
			if parent[k] != v || (k == "label" && grp.Kind == "cluster") {
				a[k] = v
			}
		}
		if b, ok := rect(a["bb"]); ok && r.laid && grp.Kind == "cluster" {
			grp.Bounds = geom.Rect{Min: r.flip(b.Min.X, b.Max.Y), Max: r.flip(b.Max.X, b.Min.Y)}
		}
		if v := a["label"]; v != "" && grp.Kind == "cluster" {
			grp.Label = &scene.Label{Text: unescape(v, map[byte]string{'G': name})}
			if a["labelloc"] == "b" {
				grp.Label.Hint.Dir = scene.S
			}
		}
		delete(a, "label")
		if r.s.StyleSheet != "" && a["style"] == r.s.StyleSheet {
			delete(a, "style") // the root's sheet, inherited: not the cluster's
		}
		grp.Style = readStyle(a, "group")
		if c, ok := a["class"]; ok {
			grp.Class = c
			delete(a, "class")
		}
		if l, ok := a["layer"]; ok {
			grp.Layer = l
			delete(a, "layer")
		}
		for _, k := range []string{"bb", "lp", "lwidth", "lheight", "iw_id", "assert", "legend", "legendpos"} {
			delete(a, k)
		}
		for k, v := range a {
			grp.Extra[dot.Prefix+k] = v
		}
		sg, err = sg.NextSubGraph()
	}
	return ids, err
}

// readRouting reads InqWire's routing attributes off the graph:
// router=inqwire|repair|graphviz, bundle=true, and splines=ortho, which
// InqWire's router draws (Graphviz's own orthogonal routes end away from
// their heads in this build); Graphviz then lays the graph out with its
// ordinary splines.
func readRouting(s *scene.Scene) {
	switch v := strings.ToLower(s.Extra[dot.Prefix+"router"]); v {
	case scene.RouterOwn, scene.RouterRepair, scene.RouterEngine:
		s.Routing.Router = v
	}
	if b := strings.ToLower(s.Extra[dot.Prefix+"bundle"]); b == "true" || b == "1" || b == "yes" {
		s.Routing.Bundle = true
		if s.Routing.Router == "" {
			s.Routing.Router = scene.RouterOwn
		}
	}
	switch strings.ToLower(s.Extra[dot.Prefix+"splines"]) {
	case "ortho", "orthogonal":
		if s.Routing.Router == "" || s.Routing.Router == scene.RouterEngine {
			s.Routing.Router = scene.RouterOwn
		}
		s.Routing.Shape = scene.RouteOrthogonal
		delete(s.Extra, dot.Prefix+"splines")
	case "polyline", "line", "false":
		if s.Routing.Router != scene.RouterEngine {
			s.Routing.Shape = scene.RoutePolyline
		}
	}
}

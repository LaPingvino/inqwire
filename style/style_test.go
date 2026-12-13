package style

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

func TestSelectors(t *testing.T) {
	for _, c := range []struct {
		src     string
		typ, id string
		classes string
	}{
		{"*", "", "", ""},
		{"node", "node", "", ""},
		{"station", "", "", "station"},
		{"station.interchange", "", "", "station interchange"},
		{"line.ferry", "line", "", "ferry"},
		{"node#rossio", "node", "rossio", ""},
		{"#rossio", "", "rossio", ""},
		{".hub", "", "", "hub"},
	} {
		s, err := ParseSelector(c.src)
		if err != nil {
			t.Errorf("%s: %v", c.src, err)
			continue
		}
		if s.Type != c.typ || s.ID != c.id || strings.Join(s.Classes, " ") != c.classes {
			t.Errorf("%s: got type %q classes %q id %q", c.src, s.Type, s.Classes, s.ID)
		}
	}
	for _, bad := range []string{"", "line > station", "a,b", "node#", "a..b"} {
		if _, err := ParseSelector(bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
}

func mapScene() *scene.Scene {
	s := scene.New("t")
	s.Default = scene.Style{FontSize: 10}
	s.Styles["station"] = scene.Style{Fill: "white", Stroke: "#222", StrokeWidth: 1.2}
	s.Styles["interchange"] = scene.Style{Bold: true}
	s.Styles["rail"] = scene.Style{StrokeWidth: 4}
	s.Nodes = []*scene.Node{
		{ID: "a", Class: "station", Shape: scene.Circle, Size: geom.Pt(7, 7), XLabel: &scene.Label{Text: "A"}},
		{ID: "b", Class: "station interchange", Shape: scene.Circle, Size: geom.Pt(7, 7), XLabel: &scene.Label{Text: "B"}},
		{ID: "c", Class: "station", Shape: scene.Circle, Size: geom.Pt(7, 7), XLabel: &scene.Label{Text: "C"}, Style: scene.Style{Stroke: "red"}},
	}
	s.Lines = []*scene.Line{{ID: "l1", Mode: "rail", Stops: []string{"a", "b"}}, {ID: "f", Mode: "ferry", Stops: []string{"b", "c"}}}
	s.Edges = []*scene.Edge{{ID: "l1.1", From: "a", To: "b", Line: "l1"}, {ID: "f.1", From: "b", To: "c", Line: "f"}}
	return s
}

func TestCascadeAndPrecedence(t *testing.T) {
	sh, err := Parse([]byte(`
[style]
name = "t"
[rule."*"]
colour = "blue"
[rule.station]
colour = "green"
marker = "tick"
[rule."station.interchange"]
marker = "circle"
bold = false
[rule."#a"]
colour = "black"
[rule.line]
line-width = 2
[rule."line.ferry"]
line-width = 1
dash = [2, 1]
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := mapScene()
	sh.Apply(s, PhaseLayout, Context{})
	a, b, c := s.Nodes[0], s.Nodes[1], s.Nodes[2]
	if a.Shape != scene.Tick || b.Shape != scene.Circle {
		t.Errorf("markers: a %s, b %s", a.Shape, b.Shape)
	}
	// Layout phase: no paint yet.
	if got := s.NodeStyle(a).Stroke; got != "#222" {
		t.Errorf("layout phase set paint: a's stroke %q", got)
	}
	if s.NodeStyle(b).Bold {
		t.Error("bold = false did not turn off the built-in bold")
	}
	if w := s.EdgeStyle(s.Edges[0]).StrokeWidth; w != 2 {
		t.Errorf("rail line width %v, want the sheet's 2 over the built-in 4", w)
	}
	if w := s.EdgeStyle(s.Edges[1]).StrokeWidth; w != 1 {
		t.Errorf("ferry width %v, want 1 (line.ferry is more specific)", w)
	}
	sh.Apply(s, PhasePaint, Context{})
	for _, x := range []struct {
		n    *scene.Node
		want string
	}{{a, "black"}, {b, "green"}, {c, "red"}} {
		if got := s.NodeStyle(x.n).Stroke; got != x.want {
			t.Errorf("%s: stroke %q, want %q", x.n.ID, got, x.want)
		}
	}
	if d := s.EdgeStyle(s.Edges[1]).Dash; len(d) != 2 {
		t.Errorf("ferry dash %v", d)
	}
}

// The source's own styles win over the sheet; the sheet wins over the
// built-in defaults.
func TestSourceStylesWin(t *testing.T) {
	sh, err := Parse([]byte("[rule.line]\nline-width = 2\ncolour = \"blue\"\n[rule.\"*\"]\nfont-family = \"Jost\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := mapScene()
	s.Given = map[string]bool{"rail": true}
	s.GivenDefault = scene.Style{FontFamily: "Noto Sans"}
	s.Default.FontFamily = "Noto Sans"
	s.Lines[0].Style = scene.Style{Stroke: "#c00"}
	sh.Apply(s, PhasePaint, Context{})
	st := s.EdgeStyle(s.Edges[0])
	if st.StrokeWidth != 4 || st.Stroke != "#c00" {
		t.Errorf("source's rail width and colour lost: %+v", st)
	}
	if s.EdgeStyle(s.Edges[1]).Stroke != "blue" {
		t.Error("sheet colour not set where the source sets none")
	}
	if f := s.NodeStyle(s.Nodes[0]).FontFamily; f != "Noto Sans" {
		t.Errorf("source's font family lost: %q", f)
	}
}

func TestLengthsAndKnobs(t *testing.T) {
	sh, err := Parse([]byte(`
[style.fit]
min-type = 6
shrink = "80%"
give = ["detail", "type"]
aspect = "keep"
[rule."*"]
"label.leader-cost" = 40
label.reach = 2
grid = "2em"
corner-radius = 3
`), nil)
	if err != nil {
		t.Fatal(err)
	}
	s := mapScene()
	sh.Prepare(s)
	if s.Knob(scene.KnobLeaderCost) != 40 || s.Knob(scene.KnobMinType) != 6 || s.Knob(scene.KnobShrink) != 0.8 || !s.KnobOn(scene.KnobAspect) {
		t.Errorf("knobs: %v", s.SheetKnobs)
	}
	if s.KnobOn(scene.KnobReflow) {
		t.Error("aspect = keep should keep a diagram as written")
	}
	if s.Knob(scene.KnobReach) != 2 {
		t.Errorf("an unquoted dotted knob (label.reach = 2) should set it: %v", s.SheetKnobs)
	}
	if g := s.Give(); len(g) != 2 || g[0] != scene.GiveDetail {
		t.Errorf("the sheet's give should beat the default: %v", g)
	}
	s.GiveOrder = []scene.GiveStep{scene.GiveType}
	if g := s.Give(); len(g) != 1 {
		t.Errorf("the source's or host's give should beat the sheet's: %v", g)
	}
	s.Knobs = map[string]float64{scene.KnobLeaderCost: 50}
	if s.Knob(scene.KnobLeaderCost) != 50 {
		t.Error("source/host knob should win over the sheet's")
	}
	d := sh.DrawingProps(s, Context{PtScale: 0.5})
	if *d.Grid != 20 || *d.CornerRadius != 1.5 {
		t.Errorf("grid %v (2em of 10 pt), corner %v (3 pt at half scale)", *d.Grid, *d.CornerRadius)
	}
}

func TestErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"[rule.station]\ncolur = \"red\"\n", "unknown property"},
		{"[rule.station]\ncolour = \"redd\"\n", "no colour"},
		{"[rule.station]\nangles = \"octilinear\"\n", "drawing only"},
		{"[rule.node]\nline-width = 2\n", "applies to"},
		{"[rule.\"*\"]\nangles = \"curved\"\n", "not built"},
		{"[style]\nextends = \"nope\"\n", "unknown style sheet"},
		{"[style.fit]\nmin-type = \"1em\"\n", "type size"},
		{"[style.fit]\ngive = [\"colours\"]\n", "give"},
		{"[lines]\n", "unknown table"},
	} {
		_, err := Parse([]byte(c.src), nil)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.src, err, c.want)
		}
	}
}

func TestExtendsAndLookup(t *testing.T) {
	fsys := fstest.MapFS{
		"mine.toml": {Data: []byte("[style]\nname = \"mine\"\nextends = \"schematic\"\n[rule.line]\nline-width = 3\n")},
		"loop.toml": {Data: []byte("[style]\nextends = \"loop.toml\"\n")},
	}
	sh, err := Resolve("mine.toml", FSLookup(fsys))
	if err != nil {
		t.Fatal(err)
	}
	base, _ := Resolve("schematic", nil)
	if len(sh.Rules) != len(base.Rules)+1 || len(sh.Asserts) != len(base.Asserts) {
		t.Errorf("extends: %d rules, %d asserts", len(sh.Rules), len(sh.Asserts))
	}
	if _, err := Resolve("loop.toml", FSLookup(fsys)); err == nil || !strings.Contains(err.Error(), "extends itself") {
		t.Errorf("loop: %v", err)
	}
	if _, err := Resolve("mine.toml", nil); !errors.Is(err, ErrUnknown) {
		t.Errorf("a file without a lookup: %v", err)
	}
}

// Shipped sheets parse, carry InqWire's own names, and name only fonts
// InqWire has metrics for: never a real house's name or typeface.
func TestShippedSheets(t *testing.T) {
	want := []string{"base", "dependencies", "flowline", "gridline", "mainline", "pocket-guide", "schematic", "technical"}
	if got := strings.Join(Names(), " "); got != strings.Join(want, " ") {
		t.Errorf("shipped %s", got)
	}
	deny := []string{"johnston", "gill sans", "frutiger", "helvetica", "transport", "vignelli", "beck", "tfl", "london",
		"underground", "new york", "mta", "nederlandse", "spoorwegen", "metropolitano", "metro de lisboa", "wien", "bvg", "ratp", "parisine"}
	fonts := map[string]bool{"jost": true, "dejavu sans": true, "noto sans": true, "liberation sans": true, "sans-serif": true, "serif": true}
	for _, n := range Names() {
		src, _ := Source(n)
		low := strings.ToLower(string(src))
		for _, d := range deny {
			if strings.Contains(low, d) {
				t.Errorf("%s names %q", n, d)
			}
		}
		sh, err := Resolve(n, nil)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if sh.Name != n {
			t.Errorf("%s: name %q", n, sh.Name)
		}
		for _, r := range sh.Rules {
			if v, ok := r.Props["font-family"]; ok {
				for _, f := range strings.Split(v.Str, ",") {
					if !fonts[strings.ToLower(strings.TrimSpace(f))] {
						t.Errorf("%s: font %q has no metrics in InqWire", n, f)
					}
				}
			}
		}
	}
}

// Every paint property is paint and every layout-shaping one is not:
// the table is the contract, and the docs list both.
func TestKinds(t *testing.T) {
	paint := map[string]bool{}
	for _, n := range PaintProps() {
		paint[n] = true
	}
	for _, n := range []string{"colour", "fill", "text-colour", "dash", "casing", "outline-width", "halo", "halo-width", "background"} {
		if !paint[n] {
			t.Errorf("%s should be paint", n)
		}
	}
	for _, n := range []string{"line-width", "font-size", "font-family", "bold", "marker", "marker-size", "angles", "label-side"} {
		if paint[n] {
			t.Errorf("%s moves things: it is layout-shaping", n)
		}
	}
}

func TestRoutingProps(t *testing.T) {
	s := scene.New("t")
	for _, c := range []struct {
		src  string
		want scene.Routing
		dot  string
	}{
		{"edge-router = \"inqwire\"\nedge-routing = \"polyline\"\n", scene.Routing{Router: scene.RouterOwn, Shape: scene.RoutePolyline}, ""},
		{"edge-routing = \"orthogonal\"\n", scene.Routing{Router: scene.RouterOwn, Shape: scene.RouteOrthogonal}, ""},
		{"edge-bundle = true\n", scene.Routing{Router: scene.RouterOwn, Bundle: true}, ""},
		{"edge-router = \"graphviz\"\n", scene.Routing{Router: scene.RouterEngine}, ""},
		// the engine routes; what a repair reroutes takes its shape
		{"edge-routing = \"polyline\"\n", scene.Routing{Shape: scene.RoutePolyline}, "polyline"},
	} {
		sh, err := Parse([]byte("[rule.\"*\"]\n"+c.src), nil)
		if err != nil {
			t.Fatal(err)
		}
		d := sh.DrawingProps(s, Context{})
		if d.Routing != c.want || !d.RoutingSet || d.DOT["splines"] != c.dot {
			t.Errorf("%q: routing %+v splines %q; want %+v %q", c.src, d.Routing, d.DOT["splines"], c.want, c.dot)
		}
	}
}

// A sheet file's extends is found in its own folder first, then from
// the top (as before), and "/name" from the top only; a cycle is told
// by the files' paths.
func TestExtendsRelative(t *testing.T) {
	fsys := fstest.MapFS{
		"styles/guide.toml": {Data: []byte("[style]\nname = \"guide\"\nextends = \"house.toml\"\n")},
		"styles/house.toml": {Data: []byte("[style]\nname = \"house\"\nextends = \"schematic\"\n[rule.line]\nline-width = 3\n")},
		"house.toml":        {Data: []byte("[style]\nname = \"top house\"\n")},
		"styles/old.toml":   {Data: []byte("[style]\nextends = \"common.toml\"\n")},
		"common.toml":       {Data: []byte("[style]\nname = \"common\"\n[rule.line]\nline-width = 2\n")},
		"styles/top.toml":   {Data: []byte("[style]\nextends = \"/house.toml\"\n")},
		"a/loop.toml":       {Data: []byte("[style]\nextends = \"../b/loop.toml\"\n")},
		"b/loop.toml":       {Data: []byte("[style]\nextends = \"../a/loop.toml\"\n")},
	}
	lookup := FSLookup(fsys)
	sh, err := Resolve("styles/guide.toml", lookup)
	if err != nil {
		t.Fatal(err)
	}
	schematic, _ := Resolve("schematic", nil)
	if len(sh.Rules) != len(schematic.Rules)+1 {
		t.Errorf("styles/guide.toml did not extend styles/house.toml: %d rules", len(sh.Rules))
	}
	if sh, err := Resolve("styles/old.toml", lookup); err != nil || len(sh.Rules) != 1 {
		t.Errorf("fallback to the top: %v, %+v", err, sh)
	}
	if sh, err := Resolve("styles/top.toml", lookup); err != nil || len(sh.Rules) != 0 {
		t.Errorf("/house.toml: %v, %+v", err, sh)
	}
	if sh, err := ParseFile(fsys["styles/guide.toml"].Data, "styles/guide.toml", lookup); err != nil || len(sh.Rules) != len(schematic.Rules)+1 {
		t.Errorf("ParseFile: %v", err)
	}
	if _, err := Resolve("a/loop.toml", lookup); err == nil || !strings.Contains(err.Error(), "extends itself (a/loop.toml → b/loop.toml → a/loop.toml)") {
		t.Errorf("loop: %v", err)
	}
	if _, err := Resolve("styles/none.toml", lookup); err == nil {
		t.Error("a missing file resolved")
	}
}

// A sheet that does not read says where: the line and column of TOML
// that does not parse, and of the key a rule rejects.
func TestErrorPlaces(t *testing.T) {
	for _, c := range []struct {
		src             string
		line, col       int
		where, inString string
	}{
		{"[style]\nname = \"x\"\n[rule.station\ncolour = \"#000\"\n", 3, 14, "", "line 3, column 14"},
		{"[style]\nname = \"x\"\n\n[rule.station]\n  colour = \"#000\"\n  nonsense = 1\n", 6, 3, "rule.station.nonsense", "line 6, column 3: rule.station.nonsense"},
		{"[style]\n[style.fit]\nfit = \"sideways\"\n", 3, 1, "style.fit.fit", "line 3, column 1"},
	} {
		_, err := Parse([]byte(c.src), nil)
		var se *Error
		if !errors.As(err, &se) {
			t.Errorf("%q: not a style.Error: %v", c.src, err)
			continue
		}
		if se.Line != c.line || se.Col != c.col || se.Where != c.where || !strings.Contains(se.Error(), c.inString) {
			t.Errorf("%q: %+v (%v)", c.src, se, err)
		}
	}
}

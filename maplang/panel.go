package maplang

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// Panels. A [panel.ID] table makes the map a figure: the main drawing
// and, beside it or in a free part of it, smaller drawings of parts of
// the same map (scene.Figure). A panel is the map again, restricted to
// what it shows (areas, groups or sectors, and the stations in their
// box or in an extent), drawn in a box of its own, in the same sheet,
// size class and type: the figure is fitted as one, its type the
// smallest any of its drawings needs. An inset (of = AREA) enlarges an
// area or group, its sectors drawn in it instead of on the main map,
// and is linked to its place there by an outline and a leader.

// Panel is a [panel.ID] table.
type Panel struct {
	ID    string
	Title string // the caption ("" none)
	// Areas are what it shows: areas, groups (their members) or
	// sectors, by ID or name; with Of and no Areas, Of.
	Areas []string
	// Extent is a box [[west, south], [east, north]] the panel shows
	// the stations and water of; nil: the box of its areas.
	Extent *[2]scene.GeoPos
	// Of is the area or group it enlarges (an inset), "" none.
	Of string
	// Place is where it goes: PlaceAuto (a free part of the main
	// drawing, else beside it), or beside it: right, left, above,
	// below.
	Place string
	// Size is its share of the figure's width (right, left) or height
	// (above, below); 0 for PanelSize.
	Size float64
	// Link says how an inset is linked to its place: "outline" (an
	// outline round it and a leader to the panel) or "none".
	Link string
	// NoCaption draws no caption (caption = false); the box is still
	// reported for a host's own.
	NoCaption bool
	// Assert are the panel's own assertions; the main map's area-labels,
	// borders-source and sectors-tile on what it shows apply too.
	Assert []string
	// Legend draws the panel's own legend (legend = true).
	Legend bool
}

// Where a panel goes.
const (
	PlaceAuto  = "auto"
	PlaceRight = "right"
	PlaceLeft  = "left"
	PlaceAbove = "above"
	PlaceBelow = "below"
)

// PanelSize is a panel's share of the figure when it gives none, and
// PanelGap the room between the main drawing and a panel beside it, in
// points.
const (
	PanelSize = 1.0 / 3
	PanelGap  = 8.0
)

// InsetMin is the least an inset in a free part of the main drawing
// must enlarge what it shows (its box over the outline's, the larger
// side): smaller, it goes beside the main drawing.
const InsetMin = 1.5

// figureSource is what a map with panels was read from: the tables
// without the panels, to read the main drawing and each panel afresh.
type figureSource struct {
	raw    map[string]any
	md     toml.MetaData
	lookup Lookup
}

// readPanel reads [panel.ID].
func (r *reader) readPanel(id string, v any) error {
	where := "panel." + id
	t, err := newTable(where, v)
	if err != nil {
		return err
	}
	p := &Panel{ID: id}
	if p.Title, err = t.str("title", "caption-text"); err != nil {
		return err
	}
	if p.Areas, err = t.strs("areas", "show"); err != nil {
		return err
	}
	if p.Of, err = t.str("of"); err != nil {
		return err
	}
	if p.Place, err = t.str("place"); err != nil {
		return err
	}
	switch p.Place {
	case "":
		p.Place = PlaceAuto
	case PlaceAuto, PlaceRight, PlaceLeft, PlaceAbove, PlaceBelow:
	default:
		return &Error{Where: t.at("place"), Msg: `wants "auto", "right", "left", "above" or "below"`}
	}
	if sz, ok, err := t.num("size"); err != nil {
		return err
	} else if ok {
		if sz <= 0 || sz >= 0.8 {
			return &Error{Where: t.at("size"), Msg: "wants a share of the figure, above 0 and under 0.8"}
		}
		p.Size = sz
	}
	if p.Link, err = t.str("link"); err != nil {
		return err
	}
	switch p.Link {
	case "":
		p.Link = "outline"
	case "outline", "none":
	default:
		return &Error{Where: t.at("link"), Msg: `wants "outline" or "none"`}
	}
	if b, ok, err := t.boolean("caption"); err != nil {
		return err
	} else if ok {
		p.NoCaption = !b
	}
	if b, ok, err := t.boolean("legend"); err != nil {
		return err
	} else if ok {
		p.Legend = b
	}
	if p.Assert, err = t.strs("assert"); err != nil {
		return err
	}
	if v, k, ok := t.get("extent"); ok {
		arr, ok := v.([]any)
		if !ok || len(arr) != 2 {
			return &Error{Where: t.at(k), Msg: "wants [[west, south], [east, north]]"}
		}
		var e [2]scene.GeoPos
		for i, x := range arr {
			g, err := geoOf(fmt.Sprintf("%s[%d]", t.at(k), i), x)
			if err != nil {
				return err
			}
			e[i] = *g
		}
		if e[0].Lon >= e[1].Lon || e[0].Lat >= e[1].Lat {
			return &Error{Where: t.at(k), Msg: "wants [[west, south], [east, north]], west of east and south of north"}
		}
		p.Extent = &e
	}
	if err := t.done(); err != nil {
		return err
	}
	if p.Of == "" && len(p.Areas) == 0 && p.Extent == nil {
		return &Error{Where: where, Msg: "a panel shows something: areas, an extent, or of (the area it enlarges)"}
	}
	r.m.Panels = append(r.m.Panels, p)
	return nil
}

// checkPanels resolves what each panel names, once the map is read.
func (r *reader) checkPanels() error {
	s := r.m.Scene
	for _, p := range r.m.Panels {
		where := "panel." + p.ID
		if p.Of != "" {
			a := s.Area(p.Of)
			if a == nil || len(a.GeoRings) == 0 && len(a.Members) == 0 {
				return &Error{Where: where + ".of", Msg: "no area or group " + p.Of}
			}
			p.Of = a.ID
		}
		for i, ref := range p.Areas {
			a := s.Area(ref)
			if a == nil {
				return &Error{Where: fmt.Sprintf("%s.areas[%d]", where, i), Msg: "no area, group or sector " + ref}
			}
			p.Areas[i] = a.ID
		}
	}
	return nil
}

// writePanels writes the panels back as [panel] tables.
func (w *writer) panels() {
	for _, p := range w.m.Panels {
		w.p("\n[panel.%s]\n", key(p.ID))
		if p.Title != "" {
			w.p("title = %s\n", quote(p.Title))
		}
		if p.Of != "" {
			w.p("of = %s\n", quote(p.Of))
		}
		if len(p.Areas) > 0 {
			q := make([]string, len(p.Areas))
			for i, a := range p.Areas {
				q[i] = quote(a)
			}
			w.p("areas = [%s]\n", strings.Join(q, ", "))
		}
		if p.Extent != nil {
			w.p("extent = [%s, %s]\n", geoPair(p.Extent[0]), geoPair(p.Extent[1]))
		}
		if p.Place != PlaceAuto {
			w.p("place = %s\n", quote(p.Place))
		}
		if p.Size > 0 {
			w.p("size = %s\n", num(p.Size))
		}
		if p.Link != "outline" {
			w.p("link = %s\n", quote(p.Link))
		}
		if p.NoCaption {
			w.p("caption = false\n")
		}
		if p.Legend {
			w.p("legend = true\n")
		}
		if len(p.Assert) > 0 {
			q := make([]string, len(p.Assert))
			for i, a := range p.Assert {
				q[i] = quote(a)
			}
			w.p("assert = [%s]\n", strings.Join(q, ", "))
		}
	}
}

// readFigure reads the map again from its source without its panels.
func (m *Map) readFigure() (*Map, error) {
	f := m.figure
	r := &reader{md: f.md, m: &Map{Scene: scene.New("")}, lookup: f.lookup}
	if err := r.read(f.raw); err != nil {
		return nil, err
	}
	mm := r.m
	// what the caller set on m since it was read
	mm.Scene.Knobs, mm.Scene.GiveOrder, mm.Scene.StyleSheet = m.Scene.Knobs, m.Scene.GiveOrder, m.Scene.StyleSheet
	mm.Target = m.Target
	if e := m.Layout.Expand; e == nil && mm.Layout.Expand != nil {
		mm.Layout.Expand = nil
	}
	return mm, nil
}

// mainMap is the figure's main drawing: the map without its panels,
// and without the sectors an inset draws instead (and their
// sectors-tile assertions, which the inset holds).
func (m *Map) mainMap() (*Map, error) {
	mm, err := m.readFigure()
	if err != nil {
		return nil, err
	}
	moved := map[string]bool{}
	for _, p := range m.Panels {
		if p.Of != "" {
			moved[p.Of] = true
		}
	}
	s := mm.Scene
	areas := s.Areas[:0]
	for _, a := range s.Areas {
		if !moved[a.SectorOf] {
			areas = append(areas, a)
		}
	}
	s.Areas = areas
	as := s.Assertions[:0]
	for _, a := range s.Assertions {
		if a.Kind == "sectors-tile" && len(a.Args) == 1 && moved[a.Args[0]] {
			continue
		}
		as = append(as, a)
	}
	s.Assertions = as
	return mm, nil
}

// panelMap is panel p's drawing: the map restricted to what p shows,
// with no title and no legend of its own (unless legend = true), its
// scale the main map's (so a value has one colour on the sheet).
func (m *Map) panelMap(p *Panel) (*Map, error) {
	full, err := m.readFigure()
	if err != nil {
		return nil, err
	}
	s := full.Scene
	keep := map[string]bool{}
	var add func(id string)
	add = func(id string) {
		a := s.Area(id)
		if a == nil || keep[a.ID] {
			return
		}
		keep[a.ID] = true
		for _, mem := range a.Members {
			add(mem)
		}
	}
	shown := p.Areas
	if len(shown) == 0 && p.Of != "" {
		shown = []string{p.Of}
	}
	for _, id := range shown {
		add(id)
	}
	for _, a := range s.Areas { // the sectors of what it shows
		if a.SectorOf != "" && keep[a.SectorOf] {
			keep[a.ID] = true
		}
	}
	// the box it shows: its extent, else its areas'
	var box geom.Rect
	if p.Extent != nil {
		box = geom.Rect{Min: geom.Pt(p.Extent[0].Lon, p.Extent[0].Lat), Max: geom.Pt(p.Extent[1].Lon, p.Extent[1].Lat)}
	} else {
		for _, a := range s.Areas {
			if keep[a.ID] {
				for _, ring := range a.GeoRings {
					for _, g := range ring {
						box = box.Union(geom.Rect{Min: geom.Pt(g.Lon, g.Lat), Max: geom.Pt(g.Lon, g.Lat)})
					}
				}
			}
		}
	}
	if p.Extent != nil && len(shown) == 0 {
		for _, a := range s.Areas { // areas meeting the extent
			if a.SectorOf != "" || a.Kind == "note" {
				continue
			}
			if b := geoBox(a.GeoRings); !b.Intersect(box).Empty() {
				keep[a.ID] = true
			}
		}
		for _, a := range s.Areas {
			if a.SectorOf != "" && keep[a.SectorOf] {
				keep[a.ID] = true
			}
		}
	}
	inBox := func(g *scene.GeoPos) bool {
		return g != nil && !box.Empty() && g.Lon >= box.Min.X && g.Lon <= box.Max.X && g.Lat >= box.Min.Y && g.Lat <= box.Max.Y
	}
	// water and land under it (not regions: those it shows by name)
	for _, a := range s.Areas {
		if !a.Region && a.SectorOf == "" && len(a.Members) == 0 && a.Kind != "note" && len(a.GeoRings) > 0 {
			if b := geoBox(a.GeoRings); !b.Intersect(box).Empty() {
				keep[a.ID] = true
			}
		}
	}
	// stations in the box; connections between what it keeps
	nodes := map[string]bool{}
	for _, n := range s.Nodes {
		if !n.Anchor && inBox(n.Geo) {
			nodes[n.ID] = true
		}
	}
	for _, n := range s.Nodes {
		if n.Anchor && keep[n.Extra["map:anchor"]] {
			nodes[n.ID] = true
		}
	}
	var lines []*scene.Line
	var edges []*scene.Edge
	for _, l := range s.Lines {
		if l.Mode == ModeConnection {
			if len(l.Stops) == 2 && nodes[l.Stops[0]] && nodes[l.Stops[1]] {
				lines = append(lines, l)
				for _, e := range s.Edges {
					if e.Line == l.ID {
						edges = append(edges, e)
					}
				}
			}
			continue
		}
		// the longest run of stops it keeps
		b0, b1, i0 := 0, -1, -1
		for i := 0; i <= len(l.Stops); i++ {
			if i < len(l.Stops) && nodes[l.Stops[i]] {
				if i0 < 0 {
					i0 = i
				}
				continue
			}
			if i0 >= 0 && i-1-i0 > b1-b0 {
				b0, b1 = i0, i-1
			}
			i0 = -1
		}
		if b1-b0 < 1 {
			continue
		}
		byID := map[string]*scene.Edge{}
		for _, e := range s.Edges {
			if e.Line == l.ID {
				byID[e.ID] = e
			}
		}
		for i := b0 + 1; i <= b1; i++ {
			if e := byID[fmt.Sprintf("%s.%d", l.ID, i)]; e != nil {
				e.ID = fmt.Sprintf("%s.%d", l.ID, i-b0)
				edges = append(edges, e)
			}
		}
		l.Stops = l.Stops[b0 : b1+1]
		lines = append(lines, l)
	}
	used := map[string]bool{}
	for _, l := range lines {
		for _, st := range l.Stops {
			used[st] = true
		}
	}
	var ns []*scene.Node
	for _, n := range s.Nodes {
		if nodes[n.ID] && (!n.Anchor || used[n.ID]) {
			ns = append(ns, n)
		}
	}
	s.Nodes, s.Lines, s.Edges = ns, lines, edges
	var gs []*scene.Group
	for _, g := range s.Groups {
		var mem []string
		for _, id := range g.Members {
			if nodes[id] {
				mem = append(mem, id)
			}
		}
		if len(mem) > 0 {
			g.Members = mem
			gs = append(gs, g)
		}
	}
	s.Groups = gs
	var as []*scene.Area
	for _, a := range s.Areas {
		if keep[a.ID] {
			as = append(as, a)
		}
	}
	s.Areas = as
	var im []Implicit
	for _, x := range full.Implicit {
		if nodes[x.Station] {
			im = append(im, x)
		}
	}
	full.Implicit = im
	// its assertions: the main map's on areas it shows, and its own
	want := map[string]bool{"area-labels": true, "borders-source": true}
	var asserts []scene.Assertion
	for _, a := range s.Assertions {
		if want[a.Kind] && len(a.Args) == 0 || a.Kind == "sectors-tile" && len(a.Args) == 1 && keep[a.Args[0]] {
			asserts = append(asserts, a)
		}
	}
	s.Assertions = asserts
	s.Legend.Show = p.Legend
	s.Legend.Heading, s.Legend.Subheading, s.Legend.Notes, s.Legend.Title = "", "", nil, ""
	s.Name = ""
	full.Layout.Expand = nil
	full.NoExpand = true
	full.Panels = nil
	src := Write(full)
	pm, err := Read(src)
	if err != nil {
		return nil, fmt.Errorf("panel %s: %w", p.ID, err)
	}
	for _, a := range p.Assert {
		pm.Scene.Assertions = append(pm.Scene.Assertions, scene.ParseAssertion(a))
	}
	if s.ValueScale != nil {
		sc := *s.ValueScale
		sc.Steps = append([]float64(nil), sc.Steps...)
		pm.Scene.ValueScale = &sc
	}
	pm.Scene.Attribution = "" // the main drawing's
	pm.Scene.Knobs, pm.Scene.GiveOrder, pm.Scene.StyleSheet = m.Scene.Knobs, m.Scene.GiveOrder, m.Scene.StyleSheet
	return pm, nil
}

// geoBox is the box of rings in degrees.
func geoBox(rings [][]scene.GeoPos) geom.Rect {
	var b geom.Rect
	first := true
	for _, ring := range rings {
		for _, g := range ring {
			p := geom.Rect{Min: geom.Pt(g.Lon, g.Lat), Max: geom.Pt(g.Lon, g.Lat)}
			if first {
				b, first = p, false
			} else {
				b = b.Union(p)
			}
		}
	}
	return b
}

// aspect is the width over the height of what a map shows, as its
// projection draws it (a degree of longitude as long as on the ground,
// or plane units); 1 when it shows nothing.
func (m *Map) aspect() float64 {
	var b geom.Rect
	first := true
	take := func(g scene.GeoPos) {
		p := geom.Rect{Min: geom.Pt(g.Lon, g.Lat), Max: geom.Pt(g.Lon, g.Lat)}
		if first {
			b, first = p, false
		} else {
			b = b.Union(p)
		}
	}
	for _, a := range m.Scene.Areas {
		if a.Region && len(a.Members) == 0 && a.SectorOf == "" {
			for _, ring := range a.GeoRings {
				for _, g := range ring {
					take(g)
				}
			}
		}
	}
	for _, n := range m.Scene.Nodes {
		if n.Geo != nil && !n.Anchor {
			take(*n.Geo)
		}
	}
	if first || b.H() <= 0 || b.W() <= 0 {
		return 1
	}
	k := 1.0
	if !m.Layout.Plane {
		k = math.Cos(float64((b.Min.Y+b.Max.Y)/2) * math.Pi / 180)
	}
	return float64(b.W()*k) / b.H()
}

// A frame is where one drawing of a figure goes, in figure points.
type frame struct {
	box     geom.Rect // the drawing
	caption geom.Rect // its caption over it (empty: none)
}

// drawFigure draws a map with panels (DrawMap): the main drawing and
// every panel, each in its frame of the figure, at one type, and
// composes them into the main drawing's scene (scene.Figure).
//
// The figure's frame is the map's target (or its canvas as written).
// Panels beside the main drawing take their share of that frame from
// it, on their side, stacked along it; the main drawing is drawn in
// what is left, and panels on its right or left as tall as it prints.
// A panel placed auto goes into the largest free part of the main
// drawing's canvas in its proportions (label.FreeBox: no land, line,
// station or credits under it), nearest what it enlarges, the main
// drawing then drawn again keeping its names and legend clear of it;
// where that part is too small (an inset must enlarge InsetMin times),
// it goes beside, on the right of a wide frame, else below.
//
// One type: every drawing is fitted on its own first, and those whose
// type came out larger than the smallest are drawn again with fit.
// max-type at it, so the figure prints one type size and the floor
// (min-type) holds for all of it.
func drawFigure(m *Map, opt Options) (*Drawing, error) {
	t := opt.Target
	if t.IsZero() {
		t = m.Target
	}
	fitted := !t.IsZero()
	var W, H float64
	if fitted {
		rt, _ := m.Scene.ResolveTarget(t)
		t = rt
		W, H = t.Width, t.Height
	} else {
		W, H = m.Scene.Canvas.W(), m.Scene.Canvas.H()
	}
	pms := make([]*Map, len(m.Panels))
	for i, p := range m.Panels {
		pm, err := m.panelMap(p)
		if err != nil {
			return nil, err
		}
		pms[i] = pm
	}
	place := make([]string, len(m.Panels))
	for i, p := range m.Panels {
		place[i] = p.Place
	}
	knobs := func(extra map[string]float64) map[string]float64 {
		k := map[string]float64{}
		for n, v := range opt.Knobs {
			k[n] = v
		}
		for n, v := range extra {
			k[n] = v
		}
		return k
	}
	// drawIn draws mm into a box of w × h (h 0: its height free) at
	// type at most maxType (0 the class's), keeping its names clear of
	// keep.
	drawIn := func(mm *Map, w, h, maxType float64, keep []geom.Rect) (*Drawing, error) {
		o := opt
		o.keepOut = keep
		if maxType > 0 {
			o.Knobs = knobs(map[string]float64{scene.KnobMaxType: maxType})
		}
		if fitted {
			o.Target = scene.Target{Width: w, Height: h, Class: t.Class}
		} else {
			if h <= 0 {
				h = float64(w*mm.Scene.Canvas.H()) / math.Max(mm.Scene.Canvas.W(), 1)
			}
			mm.Scene.Canvas = geom.R(0, 0, w, h)
			mm.Target = scene.Target{}
			o.Target = scene.Target{}
		}
		return DrawMap(mm, o)
	}
	share := func(side string) float64 {
		s := 0.0
		for i, p := range m.Panels {
			if place[i] == side {
				s = math.Max(s, sizeOr(p.Size))
			}
		}
		return s
	}
	var (
		main   *Drawing
		frames []frame
		draws  []*Drawing
		inside []bool
	)
	capH := func(f float64) float64 { return f * 1.3 } // a caption line
	captionSize := func(d *Drawing) float64 { return label.LegendFont(d.Scene).Size }
	layout := func(maxType float64) error {
		// the main drawing's frame: the figure less the strips beside it
		r, l, a, b := share(PlaceRight), share(PlaceLeft), share(PlaceAbove), share(PlaceBelow)
		mw := W
		if r > 0 {
			mw -= float64(W*r) + PanelGap
		}
		if l > 0 {
			mw -= float64(W*l) + PanelGap
		}
		mh := 0.0
		if H > 0 && (fitted && t.Height > 0 || !fitted) {
			mh = H
			if a > 0 {
				mh -= float64(H*a) + PanelGap
			}
			if b > 0 {
				mh -= float64(H*b) + PanelGap
			}
		}
		mm, err := m.mainMap()
		if err != nil {
			return err
		}
		if main, err = drawIn(mm, mw, mh, maxType, nil); err != nil {
			return err
		}
		mv := main.Scene.View()
		cs := captionSize(main)
		frames = make([]frame, len(m.Panels))
		inside = make([]bool, len(m.Panels))
		// beside: stacked along their side
		for _, side := range []string{PlaceRight, PlaceLeft, PlaceAbove, PlaceBelow} {
			var idx []int
			for i := range m.Panels {
				if place[i] == side {
					idx = append(idx, i)
				}
			}
			if len(idx) == 0 {
				continue
			}
			var slot geom.Rect
			switch side {
			case PlaceRight:
				slot = geom.R(mv.Max.X+PanelGap, mv.Min.Y, float64(W*share(side)), mv.H())
			case PlaceLeft:
				w := float64(W * share(side))
				slot = geom.R(mv.Min.X-PanelGap-w, mv.Min.Y, w, mv.H())
			case PlaceAbove, PlaceBelow:
				h := float64(H * share(side))
				if mh == 0 {
					h = float64(mv.H()*share(side)) / (1 - share(side))
				}
				y := mv.Max.Y + PanelGap
				if side == PlaceAbove {
					y = mv.Min.Y - PanelGap - h
				}
				slot = geom.R(mv.Min.X, y, mv.W(), h)
			}
			n := float64(len(idx))
			for k, i := range idx {
				var cell geom.Rect
				if side == PlaceRight || side == PlaceLeft {
					ch := (slot.H() - float64((n-1)*PanelGap)) / n
					cell = geom.R(slot.Min.X, slot.Min.Y+float64(float64(k)*(ch+PanelGap)), slot.W(), ch)
				} else {
					cw := (slot.W() - float64((n-1)*PanelGap)) / n
					cell = geom.R(slot.Min.X+float64(float64(k)*(cw+PanelGap)), slot.Min.Y, cw, slot.H())
				}
				frames[i] = captioned(cell, !m.Panels[i].NoCaption && m.Panels[i].Title != "", capH(cs))
			}
		}
		// auto: in a free part of the main canvas
		var keep []geom.Rect
		for i, p := range m.Panels {
			if place[i] != PlaceAuto {
				continue
			}
			ch := 0.0
			if !p.NoCaption && p.Title != "" {
				ch = capH(cs)
			}
			var near *geom.Point
			var outline geom.Rect
			if p.Of != "" {
				outline = areaBox(main.Scene, p.Of)
				if !outline.Empty() {
					c := outline.Center()
					near = &c
				}
			}
			sc := main.Scene
			saved := sc.KeepOut
			sc.KeepOut = append(append([]geom.Rect(nil), keep...), label.AttributionBox(sc, opt.Measurer))
			if !outline.Empty() {
				sc.KeepOut = append(sc.KeepOut, outline)
			}
			asp := pms[i].aspect()
			// the box with its caption has the content's proportions
			// under the caption
			b, ok := label.FreeBox(sc, captionAspect(asp, ch), sc.Knob(scene.KnobMargin)/2, near)
			sc.KeepOut = saved
			big := ok && b.H()-ch > 6*cs
			if ok && !outline.Empty() {
				big = big && math.Max((b.H()-ch)/outline.H(), b.W()/outline.W()) >= InsetMin
			}
			if !big {
				if W >= H || H <= 0 {
					place[i] = PlaceRight
				} else {
					place[i] = PlaceBelow
				}
				return errReplace
			}
			inside[i] = true
			frames[i] = captioned(b, ch > 0, ch)
			keep = append(keep, b)
		}
		draws = make([]*Drawing, len(m.Panels))
		for i := range m.Panels {
			f := frames[i].box
			h := f.H()
			if !fitted {
				h = f.H()
			}
			d, err := drawIn(pms[i], f.W(), h, maxType, nil)
			if err != nil {
				return err
			}
			draws[i] = d
			if pms[i], err = m.panelMap(m.Panels[i]); err != nil { // afresh for a redraw
				return err
			}
		}
		if len(keep) > 0 {
			// the main drawing again, its names and legend clear of the
			// panels drawn over it (the layout is the same)
			mm, err := m.mainMap()
			if err != nil {
				return err
			}
			if main, err = drawIn(mm, mw, mh, maxType, keep); err != nil {
				return err
			}
		}
		return nil
	}
	var err error
	for range len(m.Panels) + 1 {
		if err = layout(0); err != errReplace {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	// one type: the smallest any drawing printed
	if fitted {
		font := fontOf(main)
		for _, d := range draws {
			font = math.Min(font, fontOf(d))
		}
		redo := fontOf(main) > font+1e-6
		for _, d := range draws {
			redo = redo || fontOf(d) > font+1e-6
		}
		if redo {
			if err := layout(font); err != nil && err != errReplace {
				return nil, err
			} else if err == errReplace {
				// at the smaller type a free part shrank under its
				// least: laid out again with it beside
				if err := layout(font); err != nil {
					return nil, err
				}
			}
		}
	}
	return composeFigure(m, main, draws, frames, inside), nil
}

// errReplace says a panel placed auto found no room and goes beside:
// the figure is laid out again.
var errReplace = fmt.Errorf("maplang: a panel goes beside")

// sizeOr is a panel's share, PanelSize when it gives none.
func sizeOr(s float64) float64 {
	if s > 0 {
		return s
	}
	return PanelSize
}

// captioned splits a panel's cell into its caption (h tall, when
// caption) and the box under it.
func captioned(cell geom.Rect, caption bool, h float64) frame {
	if !caption || h >= cell.H() {
		return frame{box: cell}
	}
	return frame{caption: geom.R(cell.Min.X, cell.Min.Y, cell.W(), h), box: geom.R(cell.Min.X, cell.Min.Y+h, cell.W(), cell.H()-h)}
}

// captionAspect is the proportions of a box whose part under a caption
// of height ch has proportions asp: approximately (the caption is
// added at the box's own scale by FreeBox's halving), so a box found
// is a little wider than asp under its caption.
func captionAspect(asp, ch float64) float64 {
	if ch <= 0 {
		return asp
	}
	// for a box h tall: (h-ch)·asp wide; taken at h = 12·ch, a typical
	// inset, so the answer is near for the boxes FreeBox finds
	h := 12 * ch
	return float64((h-ch)*asp) / h
}

// fontOf is a drawing's printed type size (0 when not fitted).
func fontOf(d *Drawing) float64 {
	if d.Scene.FitReport == nil {
		return 0
	}
	return d.Scene.FitReport.Font
}

// areaBox is the box an area, a group or a sector takes on a drawing,
// empty when it is not drawn.
func areaBox(s *scene.Scene, id string) geom.Rect {
	a := s.Area(id)
	if a == nil {
		return geom.Rect{}
	}
	return a.Bounds()
}

// composeFigure makes the main drawing a figure holding the panels'
// drawings in their frames: the panels' problems join its own (their
// subjects prefixed "PANEL: "), as do the names they left out or
// without a place, and its fit report speaks for the figure.
func composeFigure(m *Map, main *Drawing, draws []*Drawing, frames []frame, inside []bool) *Drawing {
	s := main.Scene
	fig := &scene.Figure{Canvas: s.View()}
	for i, p := range m.Panels {
		d := draws[i]
		f := frames[i]
		sp := &scene.Panel{ID: p.ID, Title: p.Title, Box: f.box, Caption: f.caption, Scene: d.Scene, Inside: inside[i], Of: p.Of}
		// fit the drawing's view into its box, kept in proportion and
		// centred
		v := d.Scene.View()
		if k := sp.Scale(); v.W() > 0 && v.H() > 0 {
			w, h := float64(v.W()*k), float64(v.H()*k)
			sp.Box = geom.R(f.box.Min.X+(f.box.W()-w)/2, f.box.Min.Y+(f.box.H()-h)/2, w, h)
			if !f.caption.Empty() {
				sp.Caption = geom.R(sp.Box.Min.X, f.caption.Min.Y+(sp.Box.Min.Y-f.box.Min.Y), sp.Box.W(), f.caption.H())
			}
		}
		if p.Of != "" && p.Link == "outline" {
			if o := areaBox(s, p.Of); !o.Empty() {
				sp.Outline = o.Inset(-2)
				sp.Leader = linkLine(sp.Outline, sp.Box.Union(sp.Caption))
			}
		}
		fig.Panels = append(fig.Panels, sp)
		fig.Canvas = fig.Canvas.Union(sp.Box).Union(sp.Caption)
		prefix := p.ID + ": "
		for _, pr := range d.Problems {
			pr.Subject = prefix + pr.Subject
			main.Problems = append(main.Problems, pr)
		}
		for _, u := range d.Solve.Unplaced {
			u.Owner = "panel " + p.ID + " " + u.Owner
			main.Solve.Unplaced = append(main.Solve.Unplaced, u)
		}
		for _, u := range d.Solve.Dropped {
			u.Owner = "panel " + p.ID + " " + u.Owner
			main.Solve.Dropped = append(main.Solve.Dropped, u)
		}
		if r, pr := s.FitReport, d.Scene.FitReport; r != nil && pr != nil {
			r.Font = math.Min(r.Font, pr.Font)
			if pr.Smallest > 0 && (r.Smallest == 0 || pr.Smallest < r.Smallest) {
				r.Smallest = pr.Smallest
			}
			r.Fits = r.Fits && pr.Fits
			for _, n := range pr.Unplaced {
				r.Unplaced = append(r.Unplaced, prefix+n)
			}
			for _, n := range pr.Dropped {
				r.Dropped = append(r.Dropped, prefix+n)
			}
		}
		if inside[i] {
			for _, pr := range coveredBy(s, sp.Box.Union(sp.Caption)) {
				main.Problems = append(main.Problems, check.Problem{Severity: check.Warning, Code: check.CodePanelCovers, Subject: p.ID,
					Message: "the panel is drawn over " + pr})
			}
		}
	}
	s.Figure = fig
	if r := s.FitReport; r != nil {
		w, h := s.PrintSize()
		r.PrintWidth, r.PrintHeight = w, h
	}
	check.Sort(main.Problems)
	return main
}

// coveredBy lists what a panel drawn over the main drawing at b covers
// of it: stations and names (the free part it was given was free of
// them when it was found; a redraw at a smaller type may move them).
func coveredBy(s *scene.Scene, b geom.Rect) []string {
	var out []string
	for _, n := range s.Nodes {
		if n.Positioned && !n.Anchor && n.Bounds().Overlap(b) > 0 {
			out = append(out, "station "+n.ID)
		}
	}
	for _, l := range s.Labels() {
		if l.Label.Placed && l.Label.Box.Overlap(b) > 0 {
			out = append(out, "name "+l.Name())
		}
	}
	sort.Strings(out)
	return out
}

// linkLine is the leader from an inset's outline o to its panel's box
// b: between the nearest points of their borders, along the line
// joining their centres where that leaves one and enters the other.
func linkLine(o, b geom.Rect) geom.Polyline {
	if o.Intersect(b).Area() > 0 {
		return nil
	}
	c1, c2 := o.Center(), b.Center()
	p := exitPoint(o, c1, c2)
	q := exitPoint(b, c2, c1)
	if p.Dist(q) < 1 {
		return nil
	}
	return geom.Polyline{p, q}
}

// exitPoint is where the segment from c (inside r) towards d leaves r.
func exitPoint(r geom.Rect, c, d geom.Point) geom.Point {
	dx, dy := d.X-c.X, d.Y-c.Y
	t := 1.0
	if dx > 0 {
		t = math.Min(t, (r.Max.X-c.X)/dx)
	} else if dx < 0 {
		t = math.Min(t, (r.Min.X-c.X)/dx)
	}
	if dy > 0 {
		t = math.Min(t, (r.Max.Y-c.Y)/dy)
	} else if dy < 0 {
		t = math.Min(t, (r.Min.Y-c.Y)/dy)
	}
	return geom.Pt(c.X+float64(t*dx), c.Y+float64(t*dy))
}

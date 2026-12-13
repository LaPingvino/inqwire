package inqwire

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
	"github.com/LaPingvino/inqwire/text"
)

// Format is the language of a spec.
type Format string

// Formats Draw reads.
const (
	Map Format = "map" // the map language (TOML), docs/MAPS.md
	DOT Format = "dot" // Graphviz DOT, through a DOTEngine
)

// DOTEngine reads and lays out DOT for Draw. Package gv provides one
// (gv.Engine) that runs Graphviz compiled to WebAssembly; it is an
// interface so that a host that wants no Graphviz links none: Draw then
// reads maps only.
type DOTEngine interface {
	// Parse reads DOT source into a scene, not laid out.
	Parse(ctx context.Context, src []byte) (*scene.Scene, error)
	// Layout positions the scene's nodes, edges and groups, measuring
	// labels with m.
	Layout(ctx context.Context, s *scene.Scene, m text.Measurer) error
}

// Options tune Draw. The zero value draws a map as its source says.
type Options struct {
	// Format of the source; "" is Map, unless the source starts like a
	// DOT graph ("digraph", "graph" or "strict", after comments).
	Format Format
	// Family is the house font: the CSS family list text prints in
	// when the source names no font of its own (a map's [map] font
	// family, a DOT fontname); "" for InqWire's (label.DefaultFamily).
	// It is set before layout, so nodes are sized and names measured in
	// it: a host's Measurer is asked for it by name.
	Family string
	// Measurer measures text; nil for InqWire's own font metrics
	// (text.Default). A host that prints with its own fonts passes a
	// Measurer over them, so that labels measure as they print. It
	// must be safe for concurrent use: Ask draws several widths at once
	// (AskOptions.Workers = 1 draws one at a time).
	Measurer text.Measurer
	// Target is the frame the drawing must fit: width and height in
	// points and a size class. A map is laid out at that size with the
	// class's type size, and names that find no room may give way (they
	// are reported); a DOT diagram is laid out by Graphviz and scaled
	// into it (Result.Size.Scale), with a warning when its text then
	// prints too small. Zero: the size the source says.
	Target scene.Target
	// DOT reads DOT sources; nil: DOT is an error.
	DOT DOTEngine
	// Solve tunes the label solver.
	Solve label.Options
	// Knobs set style properties (scene.Properties: size classes, the
	// label ladder's costs, legend columns, ...) by name; one not set
	// keeps its default. The house-style layer to come sets the same
	// properties.
	Knobs map[string]float64
	// Give is the order in which things give way to fit Target
	// (scene.Fit, docs/STYLES.md); nil for the source's or the default
	// (minor-labels, detail, spacing, type), empty for nothing.
	Give []scene.GiveStep
	// Assert are extra assertions (the assertion language of docs/
	// MAPS.md) checked on the drawing as if the source had them: a
	// host's own tests. Their outcomes follow the source's in
	// Result.Assertions; their failures are in Result.Problems.
	Assert []string
	// Style is the style sheet the drawing is drawn in (docs/
	// STYLES.md): style.Resolve for a shipped one by name, style.Parse
	// for a sheet's bytes. It replaces the one the source names ([map]
	// style, a DOT graph's style); nil: the source's, else
	// DefaultStyle, else none. A sheet sets what the source leaves
	// unset; Knobs and Family win over it.
	Style *style.Sheet
	// DefaultStyle is the host's house sheet: the drawing is drawn in it
	// only when Style is nil and the source names no sheet of its own
	// (docs/STYLES.md, "Which sheet"). A source that names a sheet keeps
	// it, so a host need not read the source to choose.
	DefaultStyle *style.Sheet
	// NoStyle draws in no sheet at all: not Style, not the one the
	// source names, not DefaultStyle (SheetUse.From is SheetNone). A
	// host says so when the sheet a reader named cannot be used, rather
	// than let another be used unsaid.
	NoStyle bool
	// Fit is how the drawing takes Target, the host's choice: FitFrame
	// (the box as given), FitWidth (the width binds, its height its
	// own; Target.Height, when given, is the most it may take: a map
	// that prints taller is drawn narrower, keeping its proportions and
	// its legend band, FitReport.MaxHeight), FitContent (the drawing at
	// its own size, for the host to fit afterwards, Result.ShrinkTo;
	// Target.Class, when given, is the size class it is judged in and,
	// for a map, its type's). It wins over the sheet's [style.fit] fit;
	// "" takes the sheet's, else the target as given.
	Fit string
	// Ask tunes Ask's search; Draw does not read it.
	Ask AskOptions
	// Lookup finds the files a source names beside it: sheets (a [map]
	// style or an extends ending in .toml) and a map's data files (an
	// [areas] geojson): style.FSLookup(os.DirFS(dir)) for the folder of
	// the document. Nil: shipped sheets only, and no data files.
	Lookup style.Lookup

	// settled: the sheet is chosen (useSheet), Style is it (nil none)
	settled bool
}

// The fits a host or sheet chooses (Options.Fit, [style.fit] fit).
const (
	FitFrame   = "frame"
	FitWidth   = "width"
	FitContent = "content"
)

// Where a drawing's sheet comes from (SheetUse.From).
const (
	SheetHost    = "host"    // Options.Style
	SheetSpec    = "spec"    // the one the source names
	SheetDefault = "default" // Options.DefaultStyle, the source naming none
	SheetNone    = "none"    // Options.NoStyle: no sheet, by the host's word
)

// SheetUse is the style sheet a drawing is drawn in, where it comes
// from and the fit it takes its target by: what Draw chose, said
// before drawing by SheetFor and after in Result.Sheet.
type SheetUse struct {
	// Sheet is the sheet; nil for none.
	Sheet *style.Sheet
	// From is SheetHost, SheetSpec or SheetDefault; SheetNone when
	// the host said no sheet (Options.NoStyle); "" for none.
	From string
	// Named is the sheet the source names ([map] style, a DOT graph's
	// style), "" none; named but not used when the host's replaced it.
	Named string
	// Err says why the sheet the source names could not be used (a
	// name InqWire does not ship, a file the Lookup lacks, a sheet that
	// does not read): the drawing is then drawn in none, with the
	// problem style_unresolved. Nil otherwise.
	Err error
	// Fit is the fit the target is taken by: Options.Fit, else the
	// sheet's, else "" (the target as given).
	Fit string
}

// useSheet chooses the sheet for a source that names named: the
// host's, else the source's, else the default; and the fit.
func (opt Options) useSheet(named string) SheetUse {
	u := SheetUse{Named: named}
	switch {
	case opt.settled:
		u.Sheet = opt.Style
	case opt.NoStyle:
		u.From = SheetNone
	case opt.Style != nil:
		u.Sheet, u.From = opt.Style, SheetHost
	case named != "":
		sh, err := style.Resolve(named, opt.Lookup)
		if err != nil {
			u.Err = fmt.Errorf("inqwire: %w", err)
		} else {
			u.Sheet, u.From = sh, SheetSpec
		}
	case opt.DefaultStyle != nil:
		u.Sheet, u.From = opt.DefaultStyle, SheetDefault
	}
	u.Fit = opt.Fit
	if u.Fit == "" && u.Sheet != nil {
		u.Fit = u.Sheet.Fit.Fit
	}
	return u
}

// settle is opt with the sheet chosen: every later step draws in u's
// sheet, whatever the source names.
func (opt Options) settle(u SheetUse) Options {
	opt.Style, opt.settled = u.Sheet, true
	return opt
}

// sheet is the style sheet a scene is drawn in (useSheet; the error is
// the source's sheet's when it cannot be used).
func (opt Options) sheet(name string) (*style.Sheet, error) {
	u := opt.useSheet(name)
	return u.Sheet, u.Err
}

// SheetFor says, without drawing, which sheet Draw would draw src in
// and by which fit (SheetUse): it reads the source for the sheet it
// names (a map as maplang.Read does; a DOT source for its root graph's
// style alone, dot.NamedSheet, without Graphviz: Options.DOT is not
// needed). The error is for a source that cannot be read (a DOT source
// that is not a graph at all; other faults show when it is drawn).
func SheetFor(ctx context.Context, src []byte, opt Options) (SheetUse, error) {
	named, err := namedSheet(ctx, src, opt)
	if err != nil {
		return SheetUse{}, err
	}
	return opt.useSheet(named), nil
}

// namedSheet is the sheet the source names, "" none; it reads the
// source only when the host's sheet does not settle it.
func namedSheet(ctx context.Context, src []byte, opt Options) (string, error) {
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	switch f {
	case Map:
		m, err := maplang.ReadWith(src, opt.Lookup)
		if err != nil {
			return "", err
		}
		return m.Scene.StyleSheet, nil
	case DOT:
		// read for its root's style alone, without Graphviz
		// (dot.NamedSheet): a host lists the files it needs cheaply
		return dot.NamedSheet(src)
	}
	return "", fmt.Errorf("inqwire: unknown format %q (map or dot)", f)
}

// checkFit reports an Options.Fit that is not a fit.
func checkFit(fit string) error {
	switch fit {
	case "", FitFrame, FitWidth, FitContent:
		return nil
	}
	return fmt.Errorf("inqwire: unknown fit %q (frame, width or content)", fit)
}

// fitOf applies a fit to a target: width frees the height, the
// target's height the most it may take (the cap, 0 none); content
// draws the drawing at its own size (the target is the host's to fit
// it in afterwards, Result.ScaleBy), its size class kept.
func fitOf(fit string, t scene.Target) (scene.Target, float64) {
	switch fit {
	case FitWidth:
		h := t.Height
		t.Height = 0
		return t, h
	case FitContent:
		return scene.Target{Class: t.Class}, 0
	}
	return t, 0
}

// ownTarget is the target a map is drawn for at its own size in a size
// class (a content fit with a class): its [map] size, else its canvas
// as written.
func ownTarget(m *maplang.Map, class scene.SizeClass) scene.Target {
	t := m.Target
	if t.Width <= 0 {
		t.Width, t.Height = m.Scene.Canvas.W(), m.Scene.Canvas.H()
		if t.Width <= 0 || t.Height <= 0 {
			t.Width, t.Height = maplang.DefaultWidth, maplang.DefaultHeight
		}
	}
	t.Class = class
	return t
}

// unresolved is the problem for a sheet the source names that could
// not be used.
func unresolved(u SheetUse) []check.Problem {
	if u.Err == nil {
		return nil
	}
	return []check.Problem{{Severity: check.Error, Code: check.CodeStyleUnresolved, Subject: u.Named,
		Message: "the style sheet the source names is not used: " + strings.TrimPrefix(u.Err.Error(), "inqwire: ")}}
}

// ErrNoDOT is returned for a DOT source when Options.DOT is nil.
var ErrNoDOT = errors.New("inqwire: DOT needs a DOTEngine (gv.Engine) in Options.DOT")

// Draw reads a spec and runs the whole pipeline: read, lay out, place
// labels, check. It reads no files and writes none: fonts come through
// the Measurer, the source as bytes. The error is for a source that
// cannot be read at all (bad TOML, an unknown key, DOT that does not
// parse); everything else is a problem in the result.
func Draw(ctx context.Context, src []byte, opt Options) (*Result, error) {
	if err := scene.CheckKnobs(opt.Knobs); err != nil {
		return nil, fmt.Errorf("inqwire: %w", err)
	}
	if err := checkFit(opt.Fit); err != nil {
		return nil, err
	}
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	key := keyOf(f, src, opt)
	var (
		s       *scene.Scene
		res     label.Result
		ps      []check.Problem
		co      check.Options
		use     SheetUse
		v       layoutVariant
		height  float64 // the target's height as drawn for
		cap     float64 // a width fit's height cap, 0 none
		samples *Samples
		asked   = opt
	)
	switch f {
	case Map:
		m, err := maplang.ReadWith(src, opt.Lookup)
		if err != nil {
			return nil, err
		}
		use = opt.useSheet(m.Scene.StyleSheet)
		noSheet := use.Err != nil || use.From == SheetNone
		if noSheet {
			m.Scene.StyleSheet = "" // drawn in none (style_unresolved, NoStyle)
		}
		opt = opt.settle(use)
		opt.Target, cap = fitOf(use.Fit, opt.Target)
		if use.Fit == FitContent && opt.Target.Class != "" {
			opt.Target = ownTarget(m, opt.Target.Class)
		}
		height = opt.Target.Height
		if opt.Target.IsZero() {
			height = m.Target.Height
		}
		width := opt.Target.Width
		free := map[float64]freeSample{}
		d, err := drawMap(ctx, src, m, noSheet, opt, opt.Give, cap, func(w float64, d *maplang.Drawing) { free[w] = freeOf(d) })
		if err != nil {
			return nil, err
		}
		if r := d.Scene.FitReport; r != nil && use.Fit != FitContent {
			aspect := 0.0
			if cap == 0 && height > 0 {
				aspect = height / r.Width
			}
			if cap == 0 {
				free[r.Width] = freeOf(d) // drawn for its target, free of a cap
			}
			samples = &Samples{key: keyOfSamples(src, asked, r.Class, aspect), at: free}
		}
		s, res, ps = d.Scene, d.Solve, append(d.Problems, unresolved(use)...)
		if use.Err != nil {
			check.Sort(ps)
		}
		if s.Scale == 0 {
			s.Scale = 1
		}
		if cap > 0 && s.FitReport != nil {
			s.FitReport.MaxHeight = cap
			if t, _ := s.ResolveTarget(scene.Target{Width: width, Class: s.Target.Class}); s.Target.Width < t.Width-1e-9 {
				s.FitReport.Narrowed = t.Width
			}
		}
	case DOT:
		if opt.DOT == nil {
			return nil, ErrNoDOT
		}
		named, err := namedSheet(ctx, src, opt)
		if err != nil {
			return nil, err
		}
		// the sheet the graph names decides the fit too
		use = opt.useSheet(named)
		opt = opt.settle(use)
		class := opt.Target.Class
		opt.Target, cap = fitOf(use.Fit, opt.Target)
		// a DOT diagram is scaled into its target: a cap is its box's
		// height, its own height when shorter
		opt.Target.Height = math.Max(opt.Target.Height, cap)
		if use.Fit == FitContent {
			opt.Target = scene.Target{} // its own size; the class judges it below
		}
		if s, res, v, err = drawDOT(ctx, src, opt); err != nil {
			return nil, err
		}
		if use.Fit == FitContent && class != "" {
			ownReport(s, class, len(res.Unplaced))
		}
		if cap > 0 && s.FitReport != nil {
			s.FitReport.MaxHeight = cap
			s.FitReport.Height = s.FitReport.PrintHeight
			s.FitReport.FreeHeight = capBound(s)
		}
		ps = append(ps, unresolved(use)...)
		opt.Style.Apply(s, style.PhasePaint, style.Context{})
		if reflow := reflowOf(s); reflow != "" {
			var why []string
			if v.rankdir != "" || v.stagger > 1 {
				why = append(why, "its type prints larger so")
			}
			if v.polyline {
				why = append(why, "straight edges drew with no more problems than curves (fit.polyline = 0 keeps curves)")
			}
			if v.reduce && reduceMode(s) == scene.ReduceNeeded {
				why = append(why, "with the edges a longer path implies left out its type prints larger, and every other way under the size class's (edges_omitted)")
			}
			ps = append(ps, check.Problem{Severity: check.Info, Code: check.CodeReflow, Subject: "layout",
				Message: fmt.Sprintf("laid out again for its target (%s): %s; fit.reflow = 0, or reflow=false on the graph, keeps it as written", reflow, strings.Join(why, "; "))})
		}
	default:
		return nil, fmt.Errorf("inqwire: unknown format %q (map or dot)", f)
	}
	co = check.Options{Unplaced: res.Unplaced, Moved: res.Moved, Displaced: res.Displaced, Dropped: res.Dropped}
	var outcomes []check.Outcome
	if f == DOT {
		var more []check.Problem
		more, outcomes = check.Evaluate(s, co)
		ps = append(more, ps...)
		ps = append(ps, check.FitProblems(s.FitReport, len(res.Unplaced))...)
		check.Sort(ps)
	} else {
		// maplang.Draw has checked; its problems include the reader's.
		outcomes = check.AssertList(s, co, s.Assertions)
	}
	r := build(f, s, res, ps, outcomes)
	r.check = co
	r.Sheet = use
	r.drawn = &drawnFor{key: key, size: r.Size, height: height, cap: cap, shrunk: 1, samples: samples}
	if s.FitReport != nil {
		fr := *s.FitReport
		fr.Gave = append([]scene.GiveStep(nil), fr.Gave...)
		r.drawn.fit = &fr
	}
	if f == DOT {
		r.drawn.scene, r.drawn.variant = s, v
	}
	if cap > 0 && r.Size.PrintHeight > cap+capSlack {
		// narrowed as far as it goes and still too tall: shrunk to the
		// cap, as a host would (the floor then speaks of it as printed)
		r.drawn.shrunk = r.ShrinkTo(0, cap)
		r.drawn.size = r.Size // as printed, as Ask says it
	}
	if len(opt.Assert) > 0 {
		extra := r.Assert(opt.Assert...)
		r.Assertions = append(r.Assertions, extra...)
		for _, o := range extra {
			r.Problems = append(r.Problems, o.Problems...)
		}
	}
	return r, nil
}

// The search for a capped width fit's width (drawMap).
const (
	capSlack = 0.01 // points a drawing may print over its cap
	capTries = 4    // drawings after the first
	capMin   = 0.25 // the narrowest tried, as a share of the target's width
)

// drawMap draws a map, read as m from src, for opt's target (its sheet
// settled; noSheet: the source's sheet is not drawn in), giving way in
// the order give. Under a height cap (a width fit's Target.Height,
// Options.Fit) a map that prints taller is drawn again narrower, its
// height still free, so that it keeps its proportions and its legend
// band: the widest width found at which it prints no taller than the
// cap.
//
// A map prints as tall as its canvas, a share of its width, plus what
// does not scale with it (the legend's band, the margin), so the first
// width tried is where that line meets the cap, and each next one
// where the line through the narrowest drawing too tall and the widest
// that fits does (each rounded down to 1/100 pt); it stops within 2 pt
// or 1% of the cap, or after capTries drawings. A drawing narrower than
// the width at which the map without its band meets the cap, that fits
// only because its band was refused (the legend wider than the canvas)
// and its legend lies on the map over what it covers, is not kept: it
// prints under the cap by the band's height and more, which is how a
// map once collapsed far under its cap; the search goes wider instead.
//
// When no narrower width is kept, the map is drawn as a frame of the
// target's width and the cap, where the legend has the room beside the
// map, instead of being shrunk under its type; when the widest that
// fits has errors, or its legend on the map over the stations or lines
// (no band, no free place), the frame is drawn too and the better of
// the two is kept (betterFramed: a legend clear of the map first, then
// the fit's own judgement), the narrowed on a tie. FitReport.Framed
// says so. Each drawing is fitted afresh (its give order, its type),
// at the target's size class. FitReport.FreeHeight is the height at
// the target's width.
func drawMap(ctx context.Context, src []byte, m *maplang.Map, noSheet bool, opt Options, give []scene.GiveStep, cap float64, seen func(float64, *maplang.Drawing)) (*maplang.Drawing, error) {
	if cap <= 0 || opt.Target.IsZero() {
		return maplang.DrawMapContext(ctx, m, opt.mapOptions(give))
	}
	t, _ := m.Scene.ResolveTarget(opt.Target)
	opt.Target.Class = t.Class // a narrower drawing is read at the class asked
	fresh := func() (*maplang.Map, error) {
		mm := m
		if mm == nil {
			var err error
			if mm, err = maplang.ReadWith(src, opt.Lookup); err != nil {
				return nil, err
			}
			if noSheet {
				mm.Scene.StyleSheet = ""
			}
		}
		m = nil
		return mm, nil
	}
	draw := func(w float64) (*maplang.Drawing, float64, error) {
		mm, err := fresh()
		if err != nil {
			return nil, 0, err
		}
		o := opt
		o.Target.Width = w
		d, err := maplang.DrawMapContext(ctx, mm, o.mapOptions(give))
		if err != nil {
			return nil, 0, err
		}
		if seen != nil {
			seen(w, d) // drawn free at w
		}
		_, ph := d.Scene.PrintSize()
		return d, ph, nil
	}
	d, ph, err := draw(t.Width)
	if err != nil || ph <= cap+capSlack {
		return d, err
	}
	free := ph
	// meet: where the map without its band meets the cap. Narrower, a
	// drawing that fits only because its band was refused (the legend
	// wider than the canvas, and on the map over what it covers) is
	// not one: it is under the cap by the band's height and more, the
	// cliff the first user found. Such widths bound the search below
	// (lo).
	meet := t.Width
	if plain := ph - printedBand(d); plain > cap {
		meet = math.Floor(float64(t.Width*cap)/plain*100) / 100
	}
	type try struct{ w, h float64 }
	over := try{t.Width, ph} // the narrowest drawn too tall
	var fit try              // the widest drawn that fits (w 0: none)
	var best *maplang.Drawing
	narrowest := d
	near := math.Max(2, float64(cap*0.01))
	lo := math.Ceil(float64(t.Width*capMin*100))/100 - 0.01
	for range capTries {
		var w float64
		if best == nil {
			// the line through the narrowest too tall, with the band
			// it drew (or not)
			k := (over.h - printedBand(narrowest)) / over.w
			w = (cap - printedBand(narrowest)) / k
			if w >= over.w-0.5 {
				w = float64(over.w*cap) / over.h
			}
		} else {
			w = fit.w + float64((cap-fit.h)*(over.w-fit.w))/(over.h-fit.h)
		}
		w = math.Floor(float64(w*100)) / 100
		if w <= lo+0.5 {
			w = math.Floor(float64((lo+over.w)*50)) / 100 // halfway to what is too tall
		}
		if w >= over.w-0.5 || w <= lo+0.5 || (best != nil && w <= fit.w+0.5) {
			break
		}
		dd, hh, err := draw(w)
		if err != nil {
			return nil, err
		}
		switch {
		case hh > cap+capSlack:
			over, narrowest = try{w, hh}, dd
		case w < meet && dd.Solve.Band == 0 && !legendClear(dd):
			lo = w // fits by losing its band: not a width to keep
		default:
			best, fit = dd, try{w, hh}
		}
		if best != nil && cap-fit.h <= near {
			break
		}
	}
	if best == nil || best.Solve.LegendCovers || maplang.Errors(best.Problems) > 0 {
		mm, err := fresh()
		if err != nil {
			return nil, err
		}
		o := opt
		o.Target.Height = cap
		fd, err := maplang.DrawMapContext(ctx, mm, o.mapOptions(give))
		if err != nil {
			return nil, err
		}
		if fd.Scene.FitReport != nil && (best == nil || betterFramed(fd, best)) {
			fd.Scene.FitReport.Framed = true
			best = fd
		}
	}
	if best == nil {
		best = narrowest // (Draw shrinks it to the cap)
	}
	if best.Scene.FitReport != nil {
		best.Scene.FitReport.FreeHeight = free
	}
	return best, nil
}

// capBound is the height a DOT diagram scaled into its target (a
// width and a cap) would print at with its height free, its layout
// kept, when the cap held its scale below that; 0 when the cap did not
// bind.
func capBound(s *scene.Scene) float64 {
	t, _ := s.ResolveTarget(s.Target)
	b := s.Bounds().Union(s.Canvas)
	m := s.Knob(scene.KnobMargin)
	if b.W() <= 0 || s.Scale <= 0 {
		return 0
	}
	ordinary, _ := label.TypeSizes(s)
	k, _ := heldScale(s, math.Max(float64(t.Width-2*m)/b.W(), 1e-3), ordinary)
	if k <= s.Scale*(1+1e-9) {
		return 0
	}
	return float64(b.H()*k) + 2*m
}

// betterFramed reports whether the frame fd is better than the
// narrowed drawing n: a legend clear of the map first (no station, hub,
// line or name under it), then the fit's own judgement (maplang.
// Better). A legend over the stations is what the narrowing is for, so
// a frame does not win by it however few its errors. But a narrowed
// drawing that loses names the frame places does not win by its clear
// legend: a name gone is worse than a legend over a line, so then the
// two are compared by their errors, the unplaced names among them
// (porto in a 306 × 300 pt cap: a 136 pt wide drawing losing eight
// names against a frame with none).
func betterFramed(fd, n *maplang.Drawing) bool {
	if fc, nc := legendClear(fd), legendClear(n); fc != nc && !losesNames(n, fd) {
		return fc
	}
	return maplang.Better(fd, n)
}

// losesNames reports whether d leaves a label unplaced that than
// places.
func losesNames(d, than *maplang.Drawing) bool {
	lost := map[string]bool{}
	for _, u := range than.Solve.Unplaced {
		lost[u.Owner] = true
	}
	for _, u := range d.Solve.Unplaced {
		if !lost[u.Owner] {
			return true
		}
	}
	return false
}

// legendClear reports whether a drawing's legend covers nothing: not
// on the map over a station, hub or line, and over no name.
func legendClear(d *maplang.Drawing) bool {
	if d.Solve.LegendCovers {
		return false
	}
	for _, p := range d.Problems {
		if p.Code == check.CodeLegendOverlap {
			return false
		}
	}
	return true
}

// printedBand is the printed height of a drawing's legend band (0
// none).
func printedBand(d *maplang.Drawing) float64 {
	if d.Solve.Band <= 0 {
		return 0
	}
	v := d.Scene.View()
	_, ph := d.Scene.PrintSize()
	if v.H() <= 0 {
		return 0
	}
	return float64(d.Solve.Band*ph) / v.H()
}

// ownReport sets a DOT diagram drawn at its own size (a content fit)
// in a size class: scaled so its ordinary type prints at the class's
// size, as a map in a content fit is typeset in its class, its
// proportions as laid out; and its fit report, its type against the
// class's floor, its target its printed width.
func ownReport(s *scene.Scene, class scene.SizeClass, unplaced int) {
	_, spec := s.ResolveTarget(scene.Target{Class: class})
	ordinary, smallest := label.TypeSizes(s)
	k := 1.0
	if ordinary > 0 && spec.Font > 0 {
		k = spec.Font / ordinary
	}
	s.Scale = k
	pw, ph := s.PrintSize()
	t, spec := s.ResolveTarget(scene.Target{Width: pw, Class: class})
	s.Target = scene.Target{Width: pw, Class: t.Class}
	r := &scene.FitReport{Class: t.Class, Width: pw, Height: ph, PrintWidth: pw, PrintHeight: ph, Scale: k,
		Font: float64(ordinary * k), Smallest: float64(smallest * k), MinType: s.MinType(spec)}
	r.Fits = unplaced == 0 && r.Font >= r.MinType-1e-9
	s.FitReport = r
}

// scaleInto scales a laid-out, labelled diagram into its target: the
// largest scale at which it and its printed margin fit the target (a
// target with no height leaves the height free), held by fit.grow and
// fit.max-type. It sets Scene.Scale and
// returns the report of sizes (what gave, and whether it fits, are the
// caller's).
func scaleInto(s *scene.Scene) *scene.FitReport {
	t, spec := s.ResolveTarget(s.Target)
	t.Height = s.Target.Height
	b := s.Bounds().Union(s.Canvas)
	ordinary, smallest := label.TypeSizes(s)
	scale, held := heldScale(s, fillScale(s, b.W(), b.H(), false), ordinary)
	s.Scale = scale
	r := &scene.FitReport{Class: t.Class, Width: t.Width, Height: t.Height, Scale: scale,
		Font: float64(ordinary * scale), Smallest: float64(smallest * scale), MinType: s.MinType(spec), Held: held}
	r.PrintWidth, r.PrintHeight = s.PrintSize()
	if r.Height <= 0 {
		r.Height = r.PrintHeight
	}
	return r
}

// reflowOf is how a DOT diagram was reflowed, "" not.
func reflowOf(s *scene.Scene) string {
	if s.FitReport == nil {
		return ""
	}
	return s.FitReport.Reflow
}

// drawnFor is what Ask may reuse of a drawing (AskOptions.Prior): what
// it was drawn of and for, and its outcome as drawn, before any
// ScaleBy.
type drawnFor struct {
	key    drawKey
	fit    *scene.FitReport // a copy; nil drawn without a target
	size   Size
	height float64 // the target's height drawn for, the fit applied
	cap    float64 // a width fit's height cap, 0 none
	shrunk float64 // the scale ShrinkTo brought it to its cap by, 1 none
	// samples are a map's drawings free of a cap (its own, the cap
	// search's), for Ask
	samples *Samples
	// a DOT diagram's laid-out scene and layout
	scene   *scene.Scene
	variant layoutVariant
}

// drawKey is what a drawing depends on, of its source and Options.
type drawKey struct {
	format      Format
	sum         [sha256.Size]byte
	target      scene.Target
	give, knobs string
	family, fit string
	style, def  [sha256.Size]byte // the host's sheets, by content
	noStyle     bool
	solve       label.Options
}

// sheetSum is a sheet's content as a key (zero for none): two sheets
// resolved apart from the same files are the same.
func sheetSum(sh *style.Sheet) [sha256.Size]byte {
	if sh == nil {
		return [sha256.Size]byte{}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%q %q %q\n", sh.Name, sh.Extends, sh.Asserts)
	f := sh.Fit
	fmt.Fprintf(&b, "%q %v %v %v %v %q %q", f.Fit, f.Shrink, f.Grow, f.MinType, f.MaxType, f.Aspect, f.Give)
	if f.Reflow != nil {
		fmt.Fprintf(&b, " reflow=%v", *f.Reflow)
	}
	for _, r := range sh.Rules {
		fmt.Fprintf(&b, "\n%q:", r.Selector.Source)
		names := make([]string, 0, len(r.Props))
		for n := range r.Props {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Fprintf(&b, " %s=%#v", n, r.Props[n])
		}
	}
	return sha256.Sum256([]byte(b.String()))
}

func keyOf(f Format, src []byte, opt Options) drawKey {
	k := drawKey{format: f, sum: sha256.Sum256(src), target: opt.Target, family: opt.Family, fit: opt.Fit,
		style: sheetSum(opt.Style), def: sheetSum(opt.DefaultStyle), noStyle: opt.NoStyle, solve: opt.Solve}
	if opt.Give == nil {
		k.give = "\x00"
	}
	for _, g := range opt.Give {
		k.give += string(g) + ","
	}
	names := make([]string, 0, len(opt.Knobs))
	for n := range opt.Knobs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		k.knobs += n + "=" + strconv.FormatFloat(opt.Knobs[n], 'g', -1, 64) + ","
	}
	return k
}

// sameAs reports whether the drawing is the one Draw makes under a
// width fit's height cap of cap: drawn with that cap, or with a cap
// that did not bind (not narrowed, framed, scaled or shrunk to it:
// FitReport.FreeHeight 0) and printing within
// this one, which is the same drawing as one drawn free.
func (d *drawnFor) sameAs(cap float64) bool {
	if d.cap == cap {
		return true
	}
	free := d.shrunk == 1 && (d.fit == nil || d.fit.FreeHeight == 0)
	return free && (cap == 0 || d.size.PrintHeight <= cap+capSlack)
}

// drawnLikeCapped reports whether r was drawn by Draw of src with opt
// but for its width fit's height cap, and is the drawing that cap
// gives (sameAs): a host that drew a map for a room of one height may
// ask with a room of another.
func (r *Result) drawnLikeCapped(src []byte, opt Options, cap float64) bool {
	if r == nil || r.drawn == nil || !r.drawn.sameAs(cap) {
		return false
	}
	k := r.drawn.key
	k.target.Height = opt.Target.Height
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	return k == keyOf(f, src, opt)
}

// drawnLike reports whether r was drawn by Draw of src with opt (nil:
// not).
func (r *Result) drawnLike(src []byte, opt Options) bool {
	if r == nil || r.drawn == nil {
		return false
	}
	f := opt.Format
	if f == "" {
		f = sniff(src)
	}
	return r.drawn.key == keyOf(f, src, opt)
}

// mapOptions are maplang's options for opt (its sheet settled), with
// the give order give.
func (opt Options) mapOptions(give []scene.GiveStep) maplang.Options {
	return maplang.Options{Measurer: opt.Measurer, Solve: opt.Solve, Target: opt.Target, Knobs: opt.Knobs, Give: give,
		Family: opt.Family, Style: opt.Style, Lookup: opt.Lookup}
}

// sniff tells DOT from a map by the first word after comments.
func sniff(src []byte) Format {
	for _, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
			continue
		}
		w := strings.ToLower(strings.Fields(t)[0])
		if w == "digraph" || w == "graph" || w == "strict" || strings.HasPrefix(w, "digraph{") || strings.HasPrefix(w, "graph{") {
			return DOT
		}
		return Map
	}
	return Map
}

// Result is a drawing and everything a host may want to know or test
// about it, in the scene model's general terms: nodes, edges, groups,
// lines, areas, labels, the legend. A map's stations are nodes, its
// lines lines, its water and land areas, its hubs and boxes groups.
// The types are plain data, stable for tests: IDs are the source's,
// names the drawn text, positions and boxes in canvas points (y down).
type Result struct {
	Format Format
	// Scene is the laid-out, labelled scene, for a renderer: package
	// svg draws it, a host may walk it to draw it itself.
	Scene *scene.Scene
	// Problems are every check's findings with stable codes
	// (check.Codes), sorted by code, subject, message.
	Problems []check.Problem
	// Assertions are the outcomes of the source's assertions and its
	// sheet's, then of Options.Assert, in order; each says its Origin
	// (scene.OriginSpec, OriginSheet, OriginHost).
	Assertions []check.Outcome
	// Sheet is the style sheet it was drawn in, where that came from,
	// and the fit (SheetUse).
	Sheet SheetUse
	Size  Size
	// Fit is how the drawing was fitted to Options.Target, success
	// included: size class, scale, type size, the give steps taken and
	// every name left out; nil without a target.
	Fit    *scene.FitReport
	Nodes  []Node
	Edges  []Edge
	Groups []Group
	Lines  []Line
	Areas  []Area
	// Labels are every label: names beside nodes and hubs, text inside
	// nodes, edge labels, area names, group titles.
	Labels []Label
	Legend []LegendEntry
	// Panels are the figure's panels ([panel] tables), in the order
	// written; nil for a drawing without. Nodes, Labels and the rest
	// are the main drawing's, in its canvas points; a panel's own are
	// in Panel.Scene.
	Panels []Panel

	check check.Options
	// drawn is what Ask may reuse of the drawing (Options.Ask.Prior)
	drawn *drawnFor
}

// Panel is a panel of a figure as printed: where a host finds it on
// the image, for a caption of its own or a reference to it.
type Panel struct {
	ID    string
	Title string // its caption's text ("" none)
	// Box is the panel's drawing and Caption its caption over it (empty
	// when it draws none), in printed points from the image's top-left
	// corner: as the SVG's width and height measure it, after any
	// ScaleBy or ShrinkTo.
	Box, Caption geom.Rect
	// Inside says it is drawn over the main drawing, in a free part of
	// it; else beside it.
	Inside bool
	// Of is the area or group it enlarges (an inset), "" none.
	Of string
	// Scene is the panel's drawing, in its own canvas points.
	Scene *scene.Scene
}

// panelsOf lists a scene's panels as printed.
func panelsOf(s *scene.Scene) []Panel {
	if s.Figure == nil {
		return nil
	}
	v := s.View()
	k := s.Scale
	if k <= 0 {
		k = 1
	}
	at := func(b geom.Rect) geom.Rect {
		if b.Empty() {
			return geom.Rect{}
		}
		return geom.Rect{Min: b.Min.Sub(v.Min).Scale(k), Max: b.Max.Sub(v.Min).Scale(k)}
	}
	var out []Panel
	for _, p := range s.Figure.Panels {
		out = append(out, Panel{ID: p.ID, Title: p.Title, Box: at(p.Box), Caption: at(p.Caption), Inside: p.Inside, Of: p.Of, Scene: p.Scene})
	}
	return out
}

// Size is the size the drawing was made at.
type Size struct {
	// Class is the size class drawn for; "" when no target was given.
	Class scene.SizeClass
	// Width and Height are the canvas in points.
	Width, Height float64
	// Scale is how much the canvas is scaled to print: 1 for a map
	// drawn at its target size, less for a diagram fitted into one.
	Scale float64
	// Font is the ordinary label size as printed, in points: the size
	// most of the drawing's text is set in (label.TypeSizes).
	Font float64
	// PrintWidth and PrintHeight are the drawing as printed, in points,
	// its margin (style property fit.margin) included: the size of the
	// SVG package svg writes, and what a host reserves on its page.
	PrintWidth, PrintHeight float64
}

// Node is a node of the scene: a station, a box, a state.
type Node struct {
	ID    string
	Name  string // the text beside it or in it
	Class string // its classes ("station interchange", a DOT class)
	Shape string
	Pos   geom.Point
	Box   geom.Rect
	// Lines are the IDs of the lines that stop at it, in scene order.
	Lines []string
	// Groups are the IDs of the groups it is a member of.
	Groups []string
	// Label is its name beside it (a station's, a DOT xlabel), else the
	// text inside it; nil for none.
	Label *Label
}

// Edge is an edge of the scene: a link of a line, an arrow.
type Edge struct {
	ID, From, To string
	Line         string // the line it is a piece of, "" none
	Label        *Label
}

// Group is a container: a cluster, a hub capsule, a box.
type Group struct {
	ID      string
	Kind    string // "cluster", "hub", "box", …
	Title   string
	Members []string // node IDs, nested groups' included
	Items   []string // a box's item lines
	Box     geom.Rect
}

// Line is a line: a metro line, a DOT line= chain.
type Line struct {
	ID, Name, Mode string
	Colour         string
	// Stops are the node IDs in drawn order.
	Stops []string
	// Listed says the legend shows it (alone or with lines drawn alike).
	Listed bool
}

// Area is a filled region or a named feature: water, land, a park.
type Area struct {
	ID, Name, Kind string
	Part           string // the area it is a named part of
	// Contains are the IDs of the nodes drawn inside it.
	Contains []string
	Label    *Label
}

// Label is one label as placed.
type Label struct {
	Text string
	// Owner is what it belongs to: "node X", "edge X", "group X",
	// "area X".
	Owner      string
	Kind       string // "beside", "inside", "edge", "area", "title", "body"
	Importance string // "minor", "normal", "major", "key"
	Placed     bool
	// Dropped says it was left out for want of room.
	Dropped bool
	Box     geom.Rect
	Side    string // the compass side of its anchor it sits on
	// Leader says it is set off with a leader line.
	Leader bool
	// DisplacedBy names what took its own best place, when it is not
	// there ("label Seixal", "edge red.3").
	DisplacedBy []string
	// Font is its size in canvas points.
	Font float64
}

// LegendEntry is a row of the legend.
type LegendEntry struct {
	Text   string
	Kind   string // "line" or "box"
	Colour string
	Lines  []string // the lines it stands for
}

// Assert checks more assertions against the drawing as it is, without
// a new layout and without changing it: the same language as the
// source's (docs/MAPS.md, "Assertions").
func (r *Result) Assert(assertions ...string) []check.Outcome {
	return check.Assert(r.Scene, r.check, assertions...)
}

// ScaleBy records that the host prints the drawing k times the size
// InqWire made it (k < 1: shrunk into its room after all): the scene's
// Scale, Size, the fit report (HostScale, Scale, type sizes, print
// size, Fits) and the problems fit, fit_floor and text_too_small then
// speak of the drawing as printed. The margin (fit.margin) stays the
// same in print. k <= 0 or 1 changes nothing. ScaleBy may be called
// more than once; the scales multiply. A drawing made without a target
// (Fit nil) gets a fit report here, its floor the size class's its
// printed width falls in.
func (r *Result) ScaleBy(k float64) {
	if k <= 0 || (k == 1 && r.Fit != nil) {
		return
	}
	s := r.Scene
	if s.Scale <= 0 {
		s.Scale = 1
	}
	s.Scale = float64(s.Scale * k)
	r.Size = sizeOf(s)
	r.Panels = panelsOf(s)
	if r.Fit == nil {
		// drawn without a target (at its own size): judged from now on
		// at the size class its printed width falls in
		t, spec := s.ResolveTarget(scene.Target{Width: r.Size.PrintWidth})
		s.Target = scene.Target{Width: r.Size.PrintWidth, Class: t.Class}
		ordinary, smallest := label.TypeSizes(s)
		r.Fit = &scene.FitReport{Class: t.Class, Width: r.Size.PrintWidth, Height: r.Size.PrintHeight, Scale: s.Scale / k,
			Font: float64(ordinary * s.Scale / k), Smallest: float64(smallest * s.Scale / k), MinType: s.MinType(spec), HostScale: 1}
		s.FitReport = r.Fit
		r.Size.Class = t.Class
	}
	if f := r.Fit; f != nil {
		if f.HostScale <= 0 {
			f.HostScale = 1
		}
		f.HostScale = float64(f.HostScale * k)
		f.Scale = s.Scale
		f.Font, f.Smallest = float64(f.Font*k), float64(f.Smallest*k)
		f.PrintWidth, f.PrintHeight = r.Size.PrintWidth, r.Size.PrintHeight
		f.Fits = len(r.check.Unplaced) == 0 && f.Font >= f.MinType-1e-9
	}
	ps := r.Problems[:0:0]
	for _, p := range r.Problems {
		switch p.Code {
		case check.CodeFit, check.CodeFitFloor, check.CodeTextTooSmall:
		default:
			ps = append(ps, p)
		}
	}
	ps = append(ps, check.TextSize(s)...)
	ps = append(ps, check.FitProblems(r.Fit, len(r.check.Unplaced))...)
	check.Sort(ps)
	r.Problems = ps
}

// ShrinkTo shrinks the drawing, when it prints larger than w × h
// points (its margin included), to the largest scale at which it fits
// (ScaleBy); 0 for w or h leaves that side free. It returns the scale
// applied, 1 when the drawing already fits.
func (r *Result) ShrinkTo(w, h float64) float64 {
	s := r.Scene
	m := 0.0
	if !s.CanvasFixed {
		m = s.Knob(scene.KnobMargin)
	}
	pw, ph := s.PrintSize()
	k := 1.0
	if w > 0 && pw > w+1e-9 {
		k = math.Min(k, float64(w-2*m)/float64(pw-2*m))
	}
	if h > 0 && ph > h+1e-9 {
		k = math.Min(k, float64(h-2*m)/float64(ph-2*m))
	}
	if k >= 1 || k <= 0 {
		if r.Fit == nil {
			r.ScaleBy(1) // a drawing without a target still gets its report
		}
		return 1
	}
	r.ScaleBy(k)
	return k
}

// Node is the node with that ID, nil for none.
func (r *Result) Node(id string) *Node {
	for i := range r.Nodes {
		if r.Nodes[i].ID == id {
			return &r.Nodes[i]
		}
	}
	return nil
}

// Label is the first label with that text, nil for none.
func (r *Result) Label(text string) *Label {
	for i := range r.Labels {
		if r.Labels[i].Text == text {
			return &r.Labels[i]
		}
	}
	return nil
}

// Line is the line with that ID, nil for none.
func (r *Result) Line(id string) *Line {
	for i := range r.Lines {
		if r.Lines[i].ID == id {
			return &r.Lines[i]
		}
	}
	return nil
}

// sizeOf is the size a scene prints at.
func sizeOf(s *scene.Scene) Size {
	z := Size{Class: s.Target.Class, Width: s.Canvas.W(), Height: s.Canvas.H(), Scale: s.Scale}
	if z.Scale <= 0 {
		z.Scale = 1
	}
	ordinary, _ := label.TypeSizes(s)
	z.Font = float64(ordinary * z.Scale)
	z.PrintWidth, z.PrintHeight = s.PrintSize()
	return z
}

func build(f Format, s *scene.Scene, res label.Result, ps []check.Problem, outcomes []check.Outcome) *Result {
	r := &Result{Format: f, Scene: s, Problems: ps, Assertions: outcomes, Fit: s.FitReport}
	r.Size = sizeOf(s)
	r.Panels = panelsOf(s)
	displaced := map[string][]string{}
	for _, d := range res.Displaced {
		displaced[d.Owner+"\x00"+d.Name] = d.By
	}
	labelOf := map[*scene.Label]*Label{}
	for _, l := range s.Labels() {
		kind := map[scene.LabelKind]string{
			scene.NodeInside: "inside", scene.NodeOutside: "beside", scene.EdgeMiddle: "edge", scene.EdgeHead: "edge",
			scene.EdgeTail: "edge", scene.GroupTitle: "title", scene.AreaName: "area", scene.GroupOutside: "beside", scene.GroupBody: "body",
		}[l.Kind]
		x := Label{Text: l.Label.Text, Owner: l.Owner(), Kind: kind, Importance: l.Label.Importance.String(),
			Placed: l.Label.Placed, Dropped: l.Label.Dropped, Box: l.Label.Box, Side: string(l.Label.Dir),
			Leader: len(l.Label.Leader) > 1, DisplacedBy: displaced[l.Owner()+"\x00"+l.Name()], Font: label.FontOf(l.Style).Size}
		r.Labels = append(r.Labels, x)
	}
	for i, l := range s.Labels() {
		labelOf[l.Label] = &r.Labels[i]
	}
	linesAt := map[string][]string{}
	for _, l := range s.Lines {
		seen := map[string]bool{}
		for _, st := range l.Stops {
			if !seen[st] {
				seen[st] = true
				linesAt[st] = append(linesAt[st], l.ID)
			}
		}
	}
	groupsOf := map[string][]string{}
	for _, g := range s.Groups {
		members := s.AllMembers(g)
		for _, m := range members {
			groupsOf[m] = append(groupsOf[m], g.ID)
		}
		x := Group{ID: g.ID, Kind: g.Kind, Members: members, Items: g.Items, Box: g.Bounds}
		if g.Label != nil {
			x.Title = g.Label.Text
		}
		r.Groups = append(r.Groups, x)
	}
	for _, n := range s.Nodes {
		x := Node{ID: n.ID, Class: n.Class, Shape: string(n.Shape), Pos: n.Pos, Box: n.Bounds(), Lines: linesAt[n.ID], Groups: groupsOf[n.ID]}
		switch {
		case n.XLabel != nil && n.XLabel.Text != "":
			x.Name, x.Label = n.XLabel.Text, labelOf[n.XLabel]
		case n.Label != nil && n.Label.Text != "":
			x.Name, x.Label = n.Label.Text, labelOf[n.Label]
		}
		r.Nodes = append(r.Nodes, x)
	}
	for _, e := range s.Edges {
		x := Edge{ID: e.ID, From: e.From, To: e.To, Line: e.Line}
		if e.Label != nil {
			x.Label = labelOf[e.Label]
		}
		r.Edges = append(r.Edges, x)
	}
	listed := map[string]bool{}
	for _, e := range s.LegendEntries() {
		x := LegendEntry{Text: e.Text, Kind: e.Kind, Colour: e.Style.Stroke, Lines: e.Lines}
		if e.Kind == "box" {
			x.Colour = e.Style.Fill
		}
		for _, id := range e.Lines {
			listed[id] = true
		}
		r.Legend = append(r.Legend, x)
	}
	for _, l := range s.Lines {
		r.Lines = append(r.Lines, Line{ID: l.ID, Name: l.Label, Mode: l.Mode, Colour: s.LineStyle(l).Stroke,
			Stops: append([]string(nil), l.Stops...), Listed: listed[l.ID] && s.Legend.Show})
	}
	for _, a := range s.Areas {
		x := Area{ID: a.ID, Name: a.Name, Kind: a.Kind, Part: a.Part}
		if a.Label != nil {
			x.Label = labelOf[a.Label]
		}
		if len(a.Rings) > 0 {
			for _, n := range s.Nodes {
				if n.Positioned && a.Contains(n.Pos) {
					x.Contains = append(x.Contains, n.ID)
				}
			}
		}
		r.Areas = append(r.Areas, x)
	}
	return r
}

package maplang

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
	"github.com/LaPingvino/inqwire/text"
)

// Options tune Draw.
type Options struct {
	Measurer text.Measurer // nil: text.Default
	Solve    label.Options
	Check    check.Options
	// Target is the frame the map is drawn for, as a host page gives
	// it; it overrides the map's own [map] size. Zero: the map's size,
	// or else its canvas as written (docs/MAPS.md, "Size").
	Target scene.Target
	// Knobs set style properties (scene.Properties) on the map's scene,
	// over its own.
	Knobs map[string]float64
	// Give, when not nil, is the order in which things give way to fit
	// the target, over the map's own [map] give.
	Give []scene.GiveStep
	// Family is the house font: the family list text prints in when the
	// map names none ([map] font family); "" for InqWire's. It is the
	// host's, so a style sheet's family does not replace it.
	Family string
	// Style is the style sheet the map is drawn in; nil for the one its
	// [map] style names (resolved through Lookup), or none.
	Style *style.Sheet
	// Lookup finds a sheet file a map's [map] style names (a name ending
	// in .toml); nil: shipped sheets only.
	Lookup style.Lookup
	// probe draws a map with a target with nothing given (fitPass's
	// first try only): enough to compare enlargements, which are then
	// fitted once, the winner only.
	probe bool
	// ctx stops the work (DrawContext); nil never.
	ctx context.Context
	// keepOut are boxes the names and the legend keep clear of (panels
	// drawn over the canvas: scene.KeepOut), set before labelling.
	keepOut []geom.Rect
}

// stopped is the context's error, nil when the work goes on.
func (opt Options) stopped() error {
	if opt.ctx == nil {
		return nil
	}
	return opt.ctx.Err()
}

// done is the context's Done channel, nil for none.
func (opt Options) done() <-chan struct{} {
	if opt.ctx == nil {
		return nil
	}
	return opt.ctx.Done()
}

// Drawing is a map read, laid out, labelled and checked.
type Drawing struct {
	Map      *Map
	Scene    *scene.Scene
	Layout   metro.Result
	Solve    label.Result
	Problems []check.Problem
}

// Draw reads a map file and runs the pipeline: layout, labels, checks.
func Draw(src []byte, opt Options) (*Drawing, error) {
	return DrawContext(context.Background(), src, opt)
}

// DrawContext is Draw, stopped when ctx is done: the layout and the
// label search end early and the error is ctx's (no drawing is
// returned unfinished).
func DrawContext(ctx context.Context, src []byte, opt Options) (*Drawing, error) {
	m, err := Read(src)
	if err != nil {
		return nil, err
	}
	return DrawMapContext(ctx, m, opt)
}

// DrawMapContext is DrawMap, stopped when ctx is done (DrawContext).
func DrawMapContext(ctx context.Context, m *Map, opt Options) (*Drawing, error) {
	opt.ctx = ctx
	return DrawMap(m, opt)
}

// GrowFactors are the expansion factors tried, as multiples of the one
// given, when a map's centre is enlarged and not fixed (expand.grow):
// each is scored (choiceScore: an error ten warnings, notes nothing, a
// name left out one, a crossing of lines ten); the factor as written
// is kept unless another is better by more than the choice margin, and
// then the best (steadyChoice), so a map that draws cleanly as written
// is drawn as written.
var GrowFactors = []float64{1, 1.25, 1.5, 1.8}

// DrawMap lays out, labels and checks a map already read. When the map
// enlarges its centre and does not fix the factor, and it draws with
// problems, the factor may grow (GrowFactors); the problems then
// include expand_grown, a note with the factor used, and the drawing's
// Map and Scene are a copy of m, laid out (m itself is not).
func DrawMap(m *Map, opt Options) (*Drawing, error) {
	if len(m.Panels) > 0 && m.figure != nil {
		return drawFigure(m, opt)
	}
	if opt.Style == nil && m.Scene.StyleSheet != "" {
		sh, err := style.Resolve(m.Scene.StyleSheet, opt.Lookup)
		if err != nil {
			return nil, &Error{Where: "map.style", Msg: err.Error()}
		}
		opt.Style = sh
	}
	opt.Style.Prepare(m.Scene)
	setKnobs(m.Scene, opt.Knobs)
	e := m.Layout.Expand
	if e == nil && m.Layout.Schematic && !m.NoExpand && m.Scene.KnobOn(scene.KnobExpandAuto) {
		if c, r, ok := autoCentre(m); ok {
			return drawAuto(m, opt, c, r)
		}
	}
	if e == nil || e.Fixed || len(GrowFactors) < 2 {
		return drawOnce(m, opt)
	}
	src := Write(m)
	given := e.Factor
	full := opt
	opt.probe = hasTarget(m, opt)
	var tried []*Drawing
	var scores []float64
	for i, g := range GrowFactors {
		try := m
		if i > 0 {
			var err error
			if try, err = Read(src); err != nil {
				return nil, err
			}
			try.Layout.Expand.Factor = given * g
		}
		d, err := drawOnce(try, opt)
		if err != nil {
			return nil, err
		}
		sc := choiceScore(d)
		tried, scores = append(tried, d), append(scores, sc)
		if sc == 0 {
			break // nothing left to gain
		}
	}
	best, k, err := fittedChoice(tried, scores, opt.probe, func(k int) (*Drawing, error) {
		try, err := Read(src)
		if err != nil {
			return nil, err
		}
		try.Scene.Knobs, try.Scene.GiveOrder = m.Scene.Knobs, m.Scene.GiveOrder
		try.Layout.Expand.Factor = given * GrowFactors[k]
		return drawOnce(try, full)
	})
	if err != nil {
		return nil, err
	}
	bestG := GrowFactors[k]
	if bestG != 1 {
		// The drawing is of a copy of m; the copy says what m says.
		best.Map.Layout.Expand.Factor = given
		best.Problems = append(best.Problems, check.Problem{Severity: check.Info, Code: check.CodeExpandGrown, Subject: "expand",
			Message: fmt.Sprintf("the centre is enlarged %s times, not %s: that leaves fewer problems (expand.grow = false keeps %s)",
				strconv.FormatFloat(given*bestG, 'f', -1, 64), strconv.FormatFloat(given, 'f', -1, 64), strconv.FormatFloat(given, 'f', -1, 64))})
		sortProblems(best.Problems)
	}
	return best, nil
}

// setKnobs sets style properties on s.
func setKnobs(s *scene.Scene, k map[string]float64) {
	if len(k) == 0 {
		return
	}
	if s.Knobs == nil {
		s.Knobs = map[string]float64{}
	}
	for n, v := range k {
		s.Knobs[n] = v
	}
}

// AutoFactors are the enlargements tried for a crowded centre the map
// does not enlarge itself (autoCentre); chosen as GrowFactors are, the
// plain map first, then the smaller factor.
var AutoFactors = []float64{1.6, 2.2, 3}

// Auto centre: a schematic map without expand whose stations crowd
// round one place is drawn with that place enlarged as well, when that
// leaves fewer problems. The place is the station with the most others
// within expand.auto-radius of the stations' extent, when they are at
// least expand.auto-share of all and lie at least expand.auto-density
// times as close as the map's average (style properties, see
// scene.Properties).

// autoCentre finds a crowded centre: its position and the radius in
// kilometres; ok is false for a map whose stations are spread evenly.
func autoCentre(m *Map) (scene.GeoPos, float64, bool) {
	var geo []scene.GeoPos
	for _, n := range m.Scene.Nodes {
		if n.Geo != nil && !n.Pinned {
			geo = append(geo, *n.Geo)
		}
	}
	if len(geo) < 20 {
		return scene.GeoPos{}, 0, false
	}
	lats := make([]float64, len(geo))
	for i, g := range geo {
		lats[i] = g.Lat
	}
	cos := math.Cos(median(lats) * math.Pi / 180)
	km := func(g scene.GeoPos) (float64, float64) {
		return g.Lon * cos * math.Pi / 180 * 6371, -g.Lat * math.Pi / 180 * 6371
	}
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	xs, ys := make([]float64, len(geo)), make([]float64, len(geo))
	for i, g := range geo {
		xs[i], ys[i] = km(g)
		minX, maxX = math.Min(minX, xs[i]), math.Max(maxX, xs[i])
		minY, maxY = math.Min(minY, ys[i]), math.Max(maxY, ys[i])
	}
	w, h := maxX-minX, maxY-minY
	r := math.Max(w, h) * m.Scene.Knob(scene.KnobExpandAutoRadius)
	if r <= 0 || w*h <= 0 {
		return scene.GeoPos{}, 0, false
	}
	best, bestN := -1, 0
	for i := range geo {
		k := 0
		for j := range geo {
			if geom.Pt(xs[i]-xs[j], ys[i]-ys[j]).Len() <= r {
				k++
			}
		}
		if k > bestN {
			best, bestN = i, k
		}
	}
	n := float64(len(geo))
	if best < 0 || float64(bestN) < m.Scene.Knob(scene.KnobExpandAutoShare)*n {
		return scene.GeoPos{}, 0, false
	}
	local := float64(bestN) / (math.Pi * r * r)
	if local < m.Scene.Knob(scene.KnobExpandAutoDensity)*n/(w*h) {
		return scene.GeoPos{}, 0, false
	}
	return geo[best], r, true
}

// drawAuto draws the map plain and with its crowded centre at c
// enlarged by each of AutoFactors within radius r km, and keeps the
// drawing with the fewest problems; the note expand_auto says what was
// chosen.
func drawAuto(m *Map, opt Options, c scene.GeoPos, r float64) (*Drawing, error) {
	src := Write(m)
	full := opt
	opt.probe = hasTarget(m, opt)
	plain, err := drawOnce(m, opt)
	if err != nil {
		return nil, err
	}
	tried, scores, factors := []*Drawing{plain}, []float64{choiceScore(plain)}, []float64{1}
	for _, f := range AutoFactors {
		if scores[len(scores)-1] == 0 {
			break // nothing left to gain
		}
		try, err := Read(src)
		if err != nil {
			return nil, err
		}
		at := c
		try.Layout.Expand = &metro.Expand{At: &at, Factor: f, Radius: r, Fixed: true}
		d, err := drawOnce(try, opt)
		if err != nil {
			return nil, err
		}
		tried, scores, factors = append(tried, d), append(scores, choiceScore(d)), append(factors, f)
	}
	best, k, err := fittedChoice(tried, scores, opt.probe, func(k int) (*Drawing, error) {
		try, err := Read(src)
		if err != nil {
			return nil, err
		}
		try.Scene.Knobs, try.Scene.GiveOrder = m.Scene.Knobs, m.Scene.GiveOrder
		if factors[k] != 1 {
			at := c
			try.Layout.Expand = &metro.Expand{At: &at, Factor: factors[k], Radius: r, Fixed: true}
		}
		return drawOnce(try, full)
	})
	if err != nil {
		return nil, err
	}
	bestF := factors[k]
	if bestF != 1 {
		best.Map.Layout.Expand = nil // the drawing's copy says what m says
		best.Problems = append(best.Problems, check.Problem{Severity: check.Info, Code: check.CodeExpandAuto, Subject: "expand",
			Message: fmt.Sprintf("the stations crowd round [%s, %s]: that centre is enlarged %s times within %s km, which leaves fewer problems (expand in [map] sets it, expand = false keeps the map plain)",
				strconv.FormatFloat(c.Lon, 'f', 4, 64), strconv.FormatFloat(c.Lat, 'f', 4, 64), strconv.FormatFloat(bestF, 'f', -1, 64), strconv.FormatFloat(r, 'f', 1, 64))})
		sortProblems(best.Problems)
	}
	return best, nil
}

// Choosing an enlargement steadily. The candidates are compared on
// probe drawings, whose problem counts move with any small change to
// the solver's costs or to one name: Berlin at 300 pt flipped between
// 2.2 and 3 (crossings 20 against 66) on a cost change elsewhere.
// So the choice is made once every candidate is scored, by one rule:
// the map as written (or plain) stays unless another candidate is
// better by more than the margin, and then the best wins, the smaller
// factor on a tie; and the score counts crossings of the lines too, as
// errors, which the layout alone decides and which set the factors far
// apart where the noise is large (Berlin).

// The choice margin is how much worse than the best score the map as
// written (or plain) may be and still be kept: ChoiceSlack, or
// ChoiceShare of the best score when that is more.
const (
	ChoiceSlack = 3
	ChoiceShare = 0.04
)

// choiceScore weighs a candidate drawing: problems (an error ten
// warnings), names left out, and crossings of lines, each as an error.
// The candidates share the crossings the lines make anyway; what one
// adds is a knot the layout made, and the layout alone decides it, so
// no change to the solver's costs or to a name moves it.
func choiceScore(d *Drawing) float64 {
	return score(d.Problems) + float64(len(d.Solve.Dropped)) + 10*float64(check.Crossings(d.Scene))
}

// steadyChoice is the index of the candidate chosen from their scores:
// the first (the map as written or plain) unless another is better by
// more than the margin, or draws with nothing to fix while it does not,
// else the best of the others, the earlier on a tie.
func steadyChoice(scores []float64) int {
	low, best := math.Inf(1), 0
	for i, s := range scores {
		if s < low {
			low, best = s, i
		}
	}
	// (a candidate with nothing left to fix is clearly better, by any
	// margin)
	if (low > 0 || scores[0] == 0) && scores[0] <= low+math.Max(ChoiceSlack, math.Floor(low*ChoiceShare)) {
		return 0
	}
	return best
}

// ChoiceClose is how near the runner-up's probe score may be to the
// chosen one's (a share of it, or ChoiceSlack when that is more) for
// the choice to be a close call, settled on the fitted drawings.
const ChoiceClose = 0.25

// fittedChoice picks among the probe drawings tried (scored by scores)
// and, when the drawing is fitted to a target (fit), draws the winner
// fitted with fitted(k). The probes are drawn with nothing given, at
// the class's type; the fitted drawing gives way, and what it gives
// differs between factors, so a probe's lead of a few percent does not
// carry over (norway-rail at 252 pt in flowline: probes 1169 for the
// factor 3 against 1209 for 2.2, fitted 6 errors against 4). So a
// close call (the runner-up within ChoiceClose) is settled on both
// fitted drawings: the runner-up wins only when its fitted drawing has
// fewer errors and scores no worse. Its index is returned with the
// drawing.
func fittedChoice(tried []*Drawing, scores []float64, fit bool, fitted func(int) (*Drawing, error)) (*Drawing, int, error) {
	k := steadyChoice(scores)
	if !fit {
		return tried[k], k, nil
	}
	best, err := fitted(k)
	if err != nil {
		return nil, 0, err
	}
	r := -1
	for i, s := range scores {
		if i != k && (r < 0 || s < scores[r]) {
			r = i
		}
	}
	if r < 0 || scores[r] > scores[k]+math.Max(ChoiceSlack, math.Floor(scores[k]*ChoiceClose)) {
		return best, k, nil
	}
	other, err := fitted(r)
	if err != nil {
		return nil, 0, err
	}
	// The runner-up must draw with fewer errors, and no worse in all:
	// warnings alone move with the solver's weights (a few percent on
	// a cost flips them), errors are what the fit could not mend.
	if Errors(other.Problems) < Errors(best.Problems) && choiceScore(other) <= choiceScore(best) {
		return other, r, nil
	}
	return best, k, nil
}

// score weighs a drawing's problems for GrowFactors.
func score(ps []check.Problem) float64 {
	s := 0.0
	for _, p := range ps {
		switch p.Severity {
		case check.Error:
			s += 10
		case check.Warning:
			s++
		}
	}
	return s
}

func drawOnce(m *Map, opt Options) (*Drawing, error) {
	opt.Style.Prepare(m.Scene)
	setKnobs(m.Scene, opt.Knobs)
	if opt.Give != nil {
		m.Scene.GiveOrder = opt.Give
	}
	t := opt.Target
	if t.IsZero() {
		t = m.Target
	}
	if !t.IsZero() && m.Scene.Target.IsZero() {
		return fitPass(m, opt, t) // once: a map drawn again is fitted already
	}
	return drawPlain(m, opt)
}

// fitPass draws m fitted to target t, giving way in the scene's give
// order until every name has a place (scene.Fit): each step drawn
// afresh from m's source, the type shrinking one fit.type-step at a
// time down to the floor. The drawing carries the FitReport and the
// note fit, with fit_floor when even the floor leaves names without a
// place.
func fitPass(m *Map, opt Options, t scene.Target) (*Drawing, error) {
	src := Write(m)
	knobs, give := m.Scene.Knobs, m.Scene.Give()
	t, spec := m.Scene.ResolveTarget(t)
	floor := m.Scene.MinType(spec)
	raised := floor > spec.Font
	if raised {
		// a hard floor above the class's type: laid out at the floor
		// from the start, giving way from there (type cannot give)
		spec.Font = floor
	}
	first := true
	try := func(st scene.Fit) (*Drawing, error) {
		mm := m
		if !first {
			var err error
			if mm, err = Read(src); err != nil {
				return nil, err
			}
			mm.Scene.Knobs, mm.Scene.GiveOrder = knobs, give
			opt.Style.Prepare(mm.Scene)
		}
		first = false
		mm.fit(t, st)
		return drawPlain(mm, opt)
	}
	var st scene.Fit
	if raised {
		st.Font = floor
	}
	d, err := try(st)
	if err != nil || opt.probe {
		return d, err
	}
	fits := func(d *Drawing) bool { return len(d.Solve.Unplaced) == 0 }
	var gave []scene.GiveStep
	// The best attempt: the fewest errors (names without a place, names
	// clipped or overlapping, the legend over the map, failed
	// assertions), then the fewest names without a place, the earlier
	// on a tie, so steps that buy nothing are not kept (a map that
	// cannot fit does not end with its type at the floor for nothing)
	// and a name left out and reported beats one drawn unreadable.
	best, bestSt, bestGave := d, st, []scene.GiveStep(nil)
	keep := func() {
		if Better(d, best) {
			best, bestSt, bestGave = d, st, append([]scene.GiveStep(nil), gave...)
		}
	}
	for _, g := range give {
		if fits(d) {
			break
		}
		switch g {
		case scene.GiveMinorLabels:
			if st.Labels || !hasLabels(m.Scene, m.Scene.Knob(scene.KnobLabelsImportance), false) {
				continue
			}
			st.Labels = true
		case scene.GiveDetail:
			if st.Detail || !hasLabels(m.Scene, m.Scene.Knob(scene.KnobDetailImportance), true) {
				continue
			}
			st.Detail = true
		case scene.GiveSpacing:
			if st.Spacing {
				continue
			}
			st.Spacing = true
		case scene.GiveType:
			f := spec.Font
			if st.Font > 0 {
				f = st.Font
			}
			step := math.Max(m.Scene.Knob(scene.KnobTypeStep), 0.1)
			if f-step < floor-1e-9 {
				continue
			}
			gave = append(gave, g)
			for f-step >= floor-1e-9 && !fits(d) {
				f -= step
				st.Font = f
				if d, err = try(st); err != nil {
					return nil, err
				}
				keep()
			}
			continue
		}
		gave = append(gave, g)
		if d, err = try(st); err != nil {
			return nil, err
		}
		keep()
	}
	tried := gave[len(bestGave):]
	d, st, gave = best, bestSt, bestGave
	font := spec.Font
	if st.Font > 0 {
		font = st.Font
	}
	_, smallest := label.TypeSizes(d.Scene)
	r := &scene.FitReport{Class: t.Class, Width: t.Width, Height: t.Height, Scale: 1,
		Font: font, Smallest: smallest, MinType: floor, Gave: gave, Undone: tried, Fits: fits(d)}
	r.PrintWidth, r.PrintHeight = d.Scene.PrintSize()
	if r.Height <= 0 {
		r.Height = r.PrintHeight
	}
	for _, u := range d.Solve.Dropped {
		r.Dropped = append(r.Dropped, u.Name)
	}
	for _, u := range d.Solve.Unplaced {
		r.Unplaced = append(r.Unplaced, u.Name)
	}
	d.Scene.FitReport = r
	d.Problems = append(d.Problems, check.FitProblems(r, len(d.Solve.Unplaced))...)
	sortProblems(d.Problems)
	return d, nil
}

// Better reports whether drawing d is a better fit than b (fitPass):
// fewer errors, then fewer names without a place. Names left out by
// giving way are not counted: they are reported, not drawn wrong.
func Better(d, b *Drawing) bool {
	de, be := Errors(d.Problems), Errors(b.Problems)
	if de != be {
		return de < be
	}
	return len(d.Solve.Unplaced) < len(b.Solve.Unplaced)
}

// Errors counts the errors among ps.
func Errors(ps []check.Problem) int {
	n := 0
	for _, p := range ps {
		if p.Severity == check.Error {
			n++
		}
	}
	return n
}

// hasTarget reports whether m is drawn for a target, and so fitted.
func hasTarget(m *Map, opt Options) bool {
	return !opt.Target.IsZero() || !m.Target.IsZero()
}

// hasLabels reports whether s has a movable label of importance up to
// imp below Major (station names only, when stops).
func hasLabels(s *scene.Scene, imp float64, stops bool) bool {
	for _, r := range s.Labels() {
		if r.Kind.Movable() && r.Label.Importance < scene.Major && float64(r.Label.Importance) <= imp &&
			(!stops || r.Kind == scene.NodeOutside) {
			return true
		}
	}
	return false
}

// drawPlain lays out, labels and checks m as it is, in its style
// sheet: the layout-shaping properties before layout, the paint once
// every position and name is placed, before the checks.
func drawPlain(m *Map, opt Options) (*Drawing, error) {
	if err := opt.stopped(); err != nil {
		return nil, err
	}
	d := &Drawing{Map: m, Scene: m.Scene}
	if opt.Family != "" && m.Scene.Default.FontFamily == "" {
		m.Scene.Default.FontFamily = opt.Family
		m.Scene.GivenDefault.FontFamily = opt.Family // the host's: over the sheet
	}
	lo := m.styleLayout(opt.Style)
	lo.Done = opt.done()
	res, err := metro.Layout(m.Scene, lo)
	if err != nil {
		return nil, err
	}
	if err := opt.stopped(); err != nil {
		return nil, err
	}
	if len(m.Boxes) > 0 {
		label.Measure(m.Scene, opt.Measurer)
		placeBoxes(m, opt.Measurer)
	}
	d.Layout = res
	m.Scene.Core = m.Core()
	m.Scene.KeepOut = opt.keepOut
	so := opt.Solve
	so.Done = opt.done()
	d.Solve = label.Solve(m.Scene, opt.Measurer, so)
	if err := opt.stopped(); err != nil {
		return nil, err
	}
	opt.Style.Apply(m.Scene, style.PhasePaint, style.Context{PtScale: m.scale()})
	co := opt.Check
	co.Unplaced = d.Solve.Unplaced
	co.Moved = d.Solve.Moved
	co.Displaced = d.Solve.Displaced
	co.Dropped = d.Solve.Dropped
	co.Extra = append(co.Extra, validate(m)...)
	for _, im := range m.Implicit {
		co.Extra = append(co.Extra, check.Problem{Severity: check.Warning, Code: check.CodeStationUndefined,
			Subject: im.Name, Message: "line " + im.Line + " names it, but it has no [station] table; it was placed between its neighbours"})
	}
	for _, u := range res.Untangled {
		co.Extra = append(co.Extra, check.Problem{Severity: check.Warning, Code: check.CodeUntangled, Subject: u.Line,
			Message: fmt.Sprintf("turns back %.0f° at %s (%s → %s → %s) in the given positions; the schematic moved %s %.0f pt on along the line (check its position or the stop order)",
				u.Turn, u.Stops[1], u.Stops[0], u.Stops[1], u.Stops[2], u.Stops[1], u.Distance)})
	}
	d.Problems = check.Run(m.Scene, co)
	return d, nil
}

// Core is the map's crowded centre, for the centre metrics
// (check.CentreOf): its enlarged centre, else the crowded place the
// automatic enlargement would enlarge; nil for neither.
func (m *Map) Core() *scene.Core {
	if e := m.Layout.Expand; e != nil && e.Radius > 0 {
		if at, ok := m.expandAt(e); ok {
			return &scene.Core{At: at, Radius: e.Radius, Factor: e.Factor}
		}
	}
	if c, r, ok := autoCentre(m); ok {
		return &scene.Core{At: c, Radius: r, Factor: 1}
	}
	return nil
}

// expandAt is the geographic middle of an enlarged centre: its
// position, its station's, or its hub's members' mean.
func (m *Map) expandAt(e *metro.Expand) (scene.GeoPos, bool) {
	if e.At != nil {
		return *e.At, true
	}
	for _, n := range m.Scene.Nodes {
		if n.Geo != nil && (n.ID == e.Centre || (n.XLabel != nil && n.XLabel.Lines()[0] == e.Centre)) {
			return *n.Geo, true
		}
	}
	for _, g := range m.Scene.Groups {
		if g.ID != e.Centre && (g.Label == nil || g.Label.Lines()[0] != e.Centre) {
			continue
		}
		var sum scene.GeoPos
		k := 0
		for _, id := range g.Members {
			if n := m.Scene.Node(id); n != nil && n.Geo != nil {
				sum.Lat, sum.Lon = sum.Lat+n.Geo.Lat, sum.Lon+n.Geo.Lon
				k++
			}
		}
		if k > 0 {
			return scene.GeoPos{Lat: sum.Lat / float64(k), Lon: sum.Lon / float64(k)}, true
		}
	}
	return scene.GeoPos{}, false
}

// scale is the map's type scale (1 unless fitted).
func (m *Map) scale() float64 {
	if m.typeScale > 0 {
		return m.typeScale
	}
	return 1
}

// styleLayout applies the style sheet's layout-shaping properties to
// the map (once: a map drawn again keeps them) and gives the layout
// options with the sheet's angles, grid, margin and routes where the
// source sets none. A sheet's type size as written scales the map as
// [map] font size would, unless it is fitted to a size class (whose
// type then holds) or names its own.
func (m *Map) styleLayout(sh *style.Sheet) metro.Options {
	lo := m.Layout
	if sh == nil {
		return lo
	}
	s := m.Scene
	if !m.styled {
		dp := sh.DrawingProps(s, style.Context{PtScale: m.scale()})
		if dp.FontSize != nil && *dp.FontSize > 0 && s.Fit == nil && s.GivenDefault.FontSize == 0 && s.Default.FontSize > 0 {
			m.retype(*dp.FontSize / s.Default.FontSize)
		}
		sh.Apply(s, style.PhaseLayout, style.Context{PtScale: m.scale()})
		for _, a := range sh.Asserts {
			x := scene.ParseAssertion(a)
			x.Origin = scene.OriginSheet
			s.Assertions = append(s.Assertions, x)
		}
		m.styled = true
	}
	dp := sh.DrawingProps(s, style.Context{PtScale: m.scale()})
	if set, ok := map[string]float64{"octilinear": metro.Octilinear, "orthogonal": metro.Orthogonal, "hexalinear": metro.Hexalinear}[dp.Angles]; dp.Angles != "" {
		switch {
		case !m.LayoutGiven:
			lo.Schematic, lo.Angles = ok, set
		case lo.Schematic && !m.AnglesGiven && ok:
			lo.Angles = set // the source said schematic; the sheet says which
		}
	}
	if dp.Grid != nil && lo.Grid == 0 {
		lo.Grid = *dp.Grid
	}
	if dp.Margin != nil && !m.marginSet {
		lo.Margin = *dp.Margin
		if s.Fit != nil && s.Fit.Spacing {
			lo.Margin = math.Max(lo.Margin*s.Knob(scene.KnobSpacing), s.Default.FontSize/2)
		}
	}
	if dp.CornerRadius != nil {
		lo.CornerRadius = dp.CornerRadius
	}
	if dp.LineGap != nil {
		lo.LineGap = dp.LineGap
	}
	lo.Smooth = dp.RouteShape == "smooth"
	return lo
}

// sortProblems keeps check.Run's order: by code, subject, message.
func sortProblems(ps []check.Problem) {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.Subject != b.Subject {
			return a.Subject < b.Subject
		}
		return a.Message < b.Message
	})
}

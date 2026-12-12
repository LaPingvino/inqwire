package maplang

import (
	"fmt"
	"math"
	"sort"
	"strconv"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Options tune Draw.
type Options struct {
	Measurer text.Measurer // nil: text.Default
	Solve    label.Options
	Check    check.Options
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
	m, err := Read(src)
	if err != nil {
		return nil, err
	}
	return DrawMap(m, opt)
}

// GrowFactors are the expansion factors tried, as multiples of the one
// given, when a map's centre is enlarged and not fixed (expand.grow):
// the one leaving the fewest problems is kept (an error counts as ten
// warnings; notes do not count), the smaller on a tie, so a map that
// draws cleanly as written is drawn as written.
var GrowFactors = []float64{1, 1.25, 1.5, 1.8}

// DrawMap lays out, labels and checks a map already read. When the map
// enlarges its centre and does not fix the factor, and it draws with
// problems, the factor may grow (GrowFactors); the problems then
// include expand_grown, a note with the factor used, and the drawing's
// Map and Scene are a copy of m, laid out (m itself is not).
func DrawMap(m *Map, opt Options) (*Drawing, error) {
	e := m.Layout.Expand
	if e == nil || e.Fixed || len(GrowFactors) < 2 {
		return drawOnce(m, opt)
	}
	src := Write(m)
	given := e.Factor
	var best *Drawing
	bestG, bestScore := 1.0, math.Inf(1)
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
		if sc := score(d.Problems); sc < bestScore-1e-9 {
			best, bestG, bestScore = d, g, sc
		}
		if bestScore == 0 {
			break // nothing left to gain
		}
	}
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
	d := &Drawing{Map: m, Scene: m.Scene}
	res, err := metro.Layout(m.Scene, m.Layout)
	if err != nil {
		return nil, err
	}
	if len(m.Boxes) > 0 {
		label.Measure(m.Scene, opt.Measurer)
		placeBoxes(m)
	}
	d.Layout = res
	d.Solve = label.Solve(m.Scene, opt.Measurer, opt.Solve)
	co := opt.Check
	co.Unplaced = d.Solve.Unplaced
	co.Moved = d.Solve.Moved
	co.Displaced = d.Solve.Displaced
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

package maplang

import (
	"fmt"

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

// DrawMap lays out, labels and checks a map already read.
func DrawMap(m *Map, opt Options) (*Drawing, error) {
	d := &Drawing{Map: m, Scene: m.Scene}
	res, err := metro.Layout(m.Scene, m.Layout)
	if err != nil {
		return nil, err
	}
	d.Layout = res
	d.Solve = label.Solve(m.Scene, opt.Measurer, opt.Solve)
	co := opt.Check
	co.Unplaced = d.Solve.Unplaced
	co.Moved = d.Solve.Moved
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

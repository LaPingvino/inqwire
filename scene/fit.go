package scene

import (
	"fmt"
	"strings"
)

// Fitting. A drawing with a target (Scene.Target) is fitted to it in
// one pass: it is drawn with nothing given up, and while it does not fit
// (a name finds no place) things give way in the order the style
// property fit.give names, stopping as soon as it fits. Leaving names
// out is one kind of giving way, not a separate level of detail; the
// importance of each label (Label.Importance) only says what may go
// first. The steps and their names are those of docs/STYLES.md's give:
//
//   - minor-labels: names up to fit.labels-importance may be left out
//     where they find no room, the least important first (the solver
//     weighs leaving one out against its other costs);
//   - detail: the names of stops up to fit.detail-importance go
//     wholesale (the stops stay drawn);
//   - spacing: the room kept around names and the drawing's margin
//     shrink by fit.spacing;
//   - type: the type shrinks by fit.type-step, never below min-type,
//     a hard floor: what still does not fit there is reported.
//
// The outcome, success included, is the FitReport.
type GiveStep string

// The steps of fit.give.
const (
	GiveMinorLabels GiveStep = "minor-labels"
	GiveDetail      GiveStep = "detail"
	GiveSpacing     GiveStep = "spacing"
	GiveType        GiveStep = "type"
)

// GiveSteps are the steps in their default order.
var GiveSteps = []GiveStep{GiveMinorLabels, GiveDetail, GiveSpacing, GiveType}

// ParseGive reads a give list: step names separated by commas or
// spaces. Unknown names are an error that lists the steps.
func ParseGive(s string) ([]GiveStep, error) {
	var out []GiveStep
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		ok := false
		for _, g := range GiveSteps {
			if string(g) == f {
				out, ok = append(out, g), true
			}
		}
		if !ok {
			return nil, fmt.Errorf("unknown give step %q (minor-labels, detail, spacing, type)", f)
		}
	}
	return out, nil
}

// Fit is how far a fitting pass has gone: what has given way so far.
// The zero value (no Scene.Fit) gives nothing: no name is left out.
type Fit struct {
	Labels  bool    // minor-labels has given
	Detail  bool    // detail has given
	Spacing bool    // spacing has given
	Font    float64 // the type size; 0 for the size class's
}

// Give is the scene's give order (style property fit.give).
func (s *Scene) Give() []GiveStep {
	if s != nil && s.GiveOrder != nil {
		return s.GiveOrder
	}
	return GiveSteps
}

// MinType is the type size floor for size class spec: style property
// fit.min-type, or the class's MinFont when that is 0.
func (s *Scene) MinType(spec ClassSpec) float64 {
	if v := s.Knob(KnobMinType); v > 0 {
		return v
	}
	return spec.MinFont
}

// MayDrop reports whether a label of importance imp may be left out
// under the scene's fit; forced is true when it must be (detail).
func (s *Scene) MayDrop(imp Importance, stop bool) (may, forced bool) {
	f := s.Fit
	if f == nil {
		return false, false
	}
	if f.Detail && stop && float64(imp) <= s.Knob(KnobDetailImportance) {
		return true, true
	}
	return f.Labels && float64(imp) <= s.Knob(KnobLabelsImportance), false
}

// FitReport is a fitting pass's outcome, reported always, success
// included (the note fit): the size class, scale and type size used,
// the steps that gave way, and every name left out.
type FitReport struct {
	Class         SizeClass
	Width, Height float64 // the target box, points
	Scale         float64 // canvas to print
	Font          float64 // printed type size of ordinary labels
	MinType       float64 // the floor
	Gave          []GiveStep
	// Undone are the steps tried after the last that helped: they left
	// no fewer names without a place, so the drawing is the one before
	// them (a map that cannot fit does not end at the floor for nothing).
	Undone  []GiveStep
	Dropped []string // names left out, in drawing order
	Fits    bool     // false: even at the floor some name has no place
}

// String says the outcome in one line.
func (r FitReport) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %s × %s pt, scale %s, type %s pt", r.Class, num(r.Width), num(r.Height), num(r.Scale), num(r.Font))
	steps := func(gs []GiveStep) string {
		out := make([]string, len(gs))
		for i, g := range gs {
			out[i] = string(g)
		}
		return strings.Join(out, ", ")
	}
	switch {
	case len(r.Gave) == 0 && len(r.Undone) == 0:
		b.WriteString(": nothing had to give")
	case len(r.Gave) == 0:
		b.WriteString(": nothing given")
	default:
		b.WriteString("; gave " + steps(r.Gave))
	}
	if len(r.Undone) > 0 {
		b.WriteString("; " + steps(r.Undone) + " tried and undone (no better)")
	}
	if len(r.Dropped) > 0 {
		fmt.Fprintf(&b, "; %d left out: %s", len(r.Dropped), strings.Join(r.Dropped, ", "))
	}
	if !r.Fits && r.Font < r.MinType-1e-9 {
		fmt.Fprintf(&b, "; type under the %s pt floor", num(r.MinType))
	} else if !r.Fits {
		b.WriteString("; still does not fit")
	}
	return b.String()
}

func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

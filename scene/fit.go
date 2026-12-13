package scene

import (
	"fmt"
	"math"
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
	if s != nil && s.SheetGive != nil {
		return s.SheetGive
	}
	return GiveSteps
}

// MinType is the type size floor for size class spec: style property
// fit.min-type, or the class's MinFont when that is 0; and no less than
// fit.shrink of the class's type when that is set.
func (s *Scene) MinType(spec ClassSpec) float64 {
	f := spec.MinFont
	if v := s.Knob(KnobMinType); v > 0 {
		f = v
	}
	if k := s.Knob(KnobShrink); k > 0 {
		f = math.Max(f, float64(k*spec.Font))
	}
	return f
}

// TypeFloor is the size no text of a map fitted to its target may
// print under: the hard floor of min-type (MinType: fit.min-type or
// fit.shrink, by the source, a style sheet or the host, else the size
// class's min-font), held by every text, a station's second line, a
// badge and the legend's rows included. 0 for none: a drawing that is
// not fitted, or a diagram that is scaled (its printed type is judged
// after scaling).
func (s *Scene) TypeFloor() float64 {
	if s == nil || s.Fit == nil || !s.CanvasFixed || s.Target.IsZero() {
		return 0
	}
	_, spec := s.ResolveTarget(s.Target)
	return s.MinType(spec)
}

// AtFloor is size f held at the type floor (TypeFloor).
func (s *Scene) AtFloor(f float64) float64 {
	if fl := s.TypeFloor(); f < fl {
		return fl
	}
	return f
}

// MaxType is the type size ceiling for size class spec: style
// property fit.max-type, or the class's MaxFont when that is 0; 0 is
// no ceiling.
func (s *Scene) MaxType(spec ClassSpec) float64 {
	if v := s.Knob(KnobMaxType); v > 0 {
		return v
	}
	return spec.MaxFont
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
	Class SizeClass
	// Width and Height are the target box in points; Height is the
	// printed height when the target gives none.
	Width, Height float64
	// PrintWidth and PrintHeight are the drawing as printed, its margin
	// (fit.margin) included: what a host reserves on the page. They are
	// at most the target's, unless the drawing could not shrink to it.
	PrintWidth, PrintHeight float64
	Scale                   float64 // canvas to print, HostScale included
	Font                    float64 // printed type size of ordinary labels
	// Smallest is the printed size of the smallest text drawn (an edge
	// label, a sublabel). The floor decides Fits by Font; smaller text
	// under it is the warning text_too_small.
	Smallest float64
	MinType  float64 // the floor
	// Held says the drawing was scaled less than its target allows,
	// and by which limit: "grow" (fit.grow) or "max-type"
	// (fit.max-type); "" not held.
	Held string
	// HostScale is a scale the host applied after the fit (Result.
	// ScaleBy), shrinking the drawing into its room: Scale, Font,
	// Smallest, the print size and Fits are as printed with it. 0 or 1:
	// none.
	HostScale float64
	// MaxHeight is a width fit's height cap (the target's height under
	// fit width): the most the drawing may print, 0 none. Height is
	// then the printed height.
	MaxHeight float64
	// Narrowed is the target's width when the cap made a map narrower
	// than it (Width is then the width drawn at), 0 not narrowed.
	Narrowed float64
	// FreeHeight is the height the drawing prints at the target's
	// width with its height free, when the cap bound it (it was
	// narrowed, framed, or a diagram scaled down to the cap); 0 when
	// the cap did not bind.
	FreeHeight float64
	// Framed says no narrower width under the cap kept the legend off
	// the map, and the drawing is a frame of the target's width and the
	// cap, which drew better (the legend beside the map).
	Framed bool
	// Reflow says how a diagram was laid out again for its target (a
	// rank direction, staggered ranks, tighter spacing); "" as written.
	Reflow string
	Gave   []GiveStep
	// Undone are the steps tried after the last that helped: they left
	// no fewer names without a place, so the drawing is the one before
	// them (a map that cannot fit does not end at the floor for nothing).
	Undone  []GiveStep
	// Dropped are the names left out by giving way (minor-labels,
	// detail), in drawing order: drawn without them on purpose.
	Dropped []string
	// Unplaced are the names that found no place even after every step
	// given (drawn where they collide; label_unplaced names each).
	Unplaced []string
	Fits     bool // false: even at the floor some name has no place
}

// String says the outcome in one line.
func (r FitReport) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s, %s × %s pt, scale %s, type %s pt", r.Class, num(r.Width), num(r.Height), num(r.Scale), num(r.Font))
	if r.Smallest > 0 && r.Smallest < r.Font-0.005 {
		fmt.Fprintf(&b, " (smallest %s pt)", num(r.Smallest))
	}
	if r.PrintWidth > 0 {
		fmt.Fprintf(&b, ", prints %s × %s pt", num(r.PrintWidth), num(r.PrintHeight))
	}
	if r.MaxHeight > 0 {
		fmt.Fprintf(&b, ", at most %s pt tall", num(r.MaxHeight))
		switch {
		case r.Narrowed > 0 && r.FreeHeight > 0:
			fmt.Fprintf(&b, " (narrowed: %s pt tall at %s pt wide)", num(r.FreeHeight), num(r.Narrowed))
		case r.Narrowed > 0:
			fmt.Fprintf(&b, " (narrowed from %s pt)", num(r.Narrowed))
		case r.Framed:
			fmt.Fprintf(&b, " (framed: %s pt tall at its width; as a frame of that height it drew better than narrowed)", num(r.FreeHeight))
		case r.FreeHeight > 0:
			fmt.Fprintf(&b, " (the cap bound it: %s pt tall at its width)", num(r.FreeHeight))
		}
	}
	switch r.Held {
	case "grow":
		b.WriteString(", held at its grow limit")
	case "max-type":
		b.WriteString(", held at its max-type")
	}
	under := !r.Fits && r.Font < r.MinType-1e-9
	hostUnder := under && r.HostScale > 0 && r.HostScale < 1
	if r.HostScale > 0 && r.HostScale != 1 && !hostUnder {
		fmt.Fprintf(&b, ", scaled %s by the host", num(r.HostScale))
	}
	if r.Reflow != "" {
		b.WriteString("; reflowed: " + r.Reflow)
	}
	steps := func(gs []GiveStep) string {
		out := make([]string, len(gs))
		for i, g := range gs {
			out[i] = string(g)
		}
		return strings.Join(out, ", ")
	}
	switch {
	case len(r.Gave) == 0 && len(r.Undone) == 0 && hostUnder:
		b.WriteString(": nothing had to give at the size it was fitted to")
	case len(r.Gave) == 0 && len(r.Undone) == 0 && !under:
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
		fmt.Fprintf(&b, "; %d left out by giving way: %s", len(r.Dropped), strings.Join(r.Dropped, ", "))
	}
	if len(r.Unplaced) > 0 {
		fmt.Fprintf(&b, "; %d still without a place: %s", len(r.Unplaced), strings.Join(r.Unplaced, ", "))
	}
	if hostUnder {
		fmt.Fprintf(&b, "; the host scaled it by %s: type %s pt, under the %s pt floor", num(r.HostScale), num(r.Font), num(r.MinType))
	} else if under {
		fmt.Fprintf(&b, "; type under the %s pt floor", num(r.MinType))
	} else if !r.Fits && len(r.Unplaced) == 0 {
		b.WriteString("; still does not fit")
	}
	return b.String()
}

func num(v float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", v), "0"), ".")
}

// Plural is one for a count of 1, else many: the word (or words) a
// message prints after a count, so that it reads "1 name finds" and
// "2 names find".
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

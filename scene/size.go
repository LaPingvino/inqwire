package scene

import (
	"fmt"
	"math"
)

// SizeClass is how large a drawing is printed: it decides how big its
// type and lines must be to read, and so how much detail fits.
type SizeClass string

// Size classes.
const (
	// Pocket: a leaflet, a phone screen, a map in a guide's margin;
	// about 300 points wide.
	Pocket SizeClass = "pocket"
	// Page: a full page of a book or a report; about 450 to 800 points.
	Page SizeClass = "page"
	// Poster: a wall map or a slide seen from afar.
	Poster SizeClass = "poster"
)

// ClassSpec is what a size class asks of a drawing, in printed points.
type ClassSpec struct {
	// Font is the size of ordinary labels (station names, node text).
	Font float64
	// MinFont is the smallest text that still reads; smaller printed
	// text is the warning text_too_small.
	MinFont float64
	// MaxFont is the largest the ordinary type grows to when a drawing
	// is scaled into a target larger than it needs (0: no limit).
	MaxFont float64
	// MaxWidth is the widest target that still counts as this class
	// when a target gives no class (0: no limit).
	MaxWidth float64
}

// Classes are the size classes, from small to large. Pocket type is
// larger relative to its page than page type: a reader holds a pocket
// map closer, but not that much closer.
var Classes = []struct {
	Class SizeClass
	Spec  ClassSpec
}{
	{Pocket, ClassSpec{Font: 7, MinFont: 5.5, MaxFont: 10, MaxWidth: 400}},
	{Page, ClassSpec{Font: 8.5, MinFont: 6.5, MaxFont: 12, MaxWidth: 1000}},
	{Poster, ClassSpec{Font: 14, MinFont: 10, MaxFont: 20}},
}

// Spec is the class's spec; ok is false for an unknown class.
func (c SizeClass) Spec() (ClassSpec, bool) {
	for _, k := range Classes {
		if k.Class == c {
			return k.Spec, true
		}
	}
	return ClassSpec{}, false
}

// ParseSizeClass reads a class name; the error lists the classes.
func ParseSizeClass(s string) (SizeClass, error) {
	for _, k := range Classes {
		if string(k.Class) == s {
			return k.Class, nil
		}
	}
	return "", fmt.Errorf("unknown size %q (pocket, page or poster, or [width, height] in points)", s)
}

// Target is the frame a drawing must fit, as a host page gives it: a
// box in printed points and the size class it is read at. A zero
// Target is none: the drawing is as large as its source says.
type Target struct {
	Width, Height float64   // points; Height 0 keeps the drawing's own proportions
	Class         SizeClass // "" for the class Width falls in
}

// IsZero reports whether no target is set.
func (t Target) IsZero() bool { return t.Width <= 0 && t.Class == "" }

// Resolve fills in what the target leaves out: a class from the width,
// a width from the class (its MaxWidth, a pocket map 400 pt wide; a
// poster 1400 pt), and the class's spec.
func (t Target) Resolve() (Target, ClassSpec) {
	if t.Class == "" {
		t.Class = Poster
		for _, k := range Classes {
			if k.Spec.MaxWidth > 0 && t.Width <= k.Spec.MaxWidth+1e-9 {
				t.Class = k.Class
				break
			}
		}
	}
	spec, ok := t.Class.Spec()
	if !ok {
		t.Class, spec = Page, Classes[1].Spec
	}
	if t.Width <= 0 {
		t.Width = spec.MaxWidth
		if t.Width <= 0 {
			t.Width = 1400
		}
	}
	return t, spec
}

// Fit is how a drawing of size w × h is scaled into the target: the
// largest scale at which it fits the box (the width alone when the
// target has no height). A zero target or an empty drawing gives 1.
func (t Target) Fit(w, h float64) float64 {
	if t.IsZero() || w <= 0 || h <= 0 {
		return 1
	}
	t, _ = t.Resolve()
	s := t.Width / w
	if t.Height > 0 {
		s = math.Min(s, t.Height/h)
	}
	return s
}

// Importance ranks a label for when there is no room for every one:
// a less important label gives way first, and only labels below Major
// may be left out (Label.Dropped). The zero value is Normal.
type Importance int

// Importance levels.
const (
	// Minor: given way first when a drawing is fitted to a size (an
	// ordinary stop between two others on a crowded line): its name by
	// the step minor-labels, by detail wholesale (see Fit).
	Minor Importance = -1
	// Normal: may be left out by the step minor-labels where it finds
	// no room (fit.labels-importance); never without fitting.
	Normal Importance = 0
	// Major: never left out (an interchange, a named major station, a
	// node the reader looks for); a leader line before an error.
	Major Importance = 1
	// Key: never left out, placed first (a terminus that names a line's
	// direction, the title of a diagram's main node).
	Key Importance = 2
)

// ParseImportance reads "minor", "normal", "major" or "key".
func ParseImportance(s string) (Importance, error) {
	switch s {
	case "minor":
		return Minor, nil
	case "normal", "":
		return Normal, nil
	case "major":
		return Major, nil
	case "key":
		return Key, nil
	}
	return Normal, fmt.Errorf("unknown importance %q (minor, normal, major or key)", s)
}

func (i Importance) String() string {
	switch {
	case i <= Minor:
		return "minor"
	case i == Normal:
		return "normal"
	case i == Major:
		return "major"
	}
	return "key"
}

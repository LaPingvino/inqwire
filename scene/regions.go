package scene

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// DefaultRamp is the built-in sequential ramp a value scale takes when
// neither the map nor its sheet gives colours: light to dark, warm, so
// that more reads as more and every step stays readable under a name.
var DefaultRamp = []string{"#fbe3a6", "#f6c27a", "#ee9d5e", "#df7559", "#c3566b", "#9a467b", "#6c3b7a"}

// NoValueColour fills an area without a value on a scaled drawing.
const NoValueColour = "#e4e2dd"

// Colour is the fill of step i: the scale's colours, else DefaultRamp
// spread over the steps.
func (sc *Scale) Colour(i int) string {
	if i < 0 {
		return sc.noneColour()
	}
	if i < len(sc.Colours) {
		return sc.Colours[i]
	}
	if i < len(sc.SheetColours) {
		return sc.SheetColours[i]
	}
	n := len(sc.Steps)
	if n <= 1 {
		return DefaultRamp[len(DefaultRamp)/2]
	}
	t := float64(i) / float64(n-1)
	k := int(math.Round(t * float64(len(DefaultRamp)-1)))
	return DefaultRamp[k]
}

func (sc *Scale) noneColour() string {
	if sc.NoneColour != "" {
		return sc.NoneColour
	}
	return NoValueColour
}

// Label is step i's legend text: its label, else the value.
func (sc *Scale) Label(i int) string {
	if i >= 0 && i < len(sc.Labels) {
		return sc.Labels[i]
	}
	if i >= 0 && i < len(sc.Steps) {
		return strconv.FormatFloat(sc.Steps[i], 'f', -1, 64)
	}
	return ""
}

// Fill is how an area is painted by its value: one colour, or for a
// range the colours of its two ends (striped); ok is false when the
// scene has no scale or the area no value and the scale lists none.
func (s *Scene) Fill(a *Area) (lo, hi string, ok bool) {
	sc := s.ValueScale
	if sc == nil {
		return "", "", false
	}
	if !a.HasValue {
		if a.Region || a.Kind == "group" { // a sector shows its parent's fill
			c := sc.noneColour()
			return c, c, true
		}
		return "", "", false
	}
	lo, hi = sc.Colour(sc.Step(a.Value)), sc.Colour(sc.Step(a.ValueMax))
	return lo, hi, true
}

// RangeID names the stripe pattern of a range's two colours.
func RangeID(lo, hi string) string {
	clean := func(c string) string {
		return strings.NewReplacer("#", "", " ", "", "(", "", ")", "", ",", "-").Replace(c)
	}
	return fmt.Sprintf("range-%s-%s", clean(lo), clean(hi))
}

// scaleEntries are the value scale's legend rows: its title, a swatch
// per step, one per range the areas use, and the areas without a value
// when the scale names them. Each has a Class "scale:…", so a frozen
// legend keeps each row's own swatch (LegendEntries).
func (s *Scene) scaleEntries() []LegendEntry {
	sc := s.ValueScale
	if sc == nil {
		return nil
	}
	var out []LegendEntry
	if sc.Title != "" {
		out = append(out, LegendEntry{Text: sc.Title, Kind: "heading", Class: "scale:title"})
	}
	for i := range sc.Steps {
		out = append(out, LegendEntry{Text: sc.Label(i), Kind: "box", Class: fmt.Sprint("scale:", i), Style: Style{Fill: sc.Colour(i), Stroke: "#8a8a8a"}})
	}
	seen := map[string]bool{}
	none := false
	for _, a := range s.Areas {
		if !a.Visible() {
			continue
		}
		if !a.HasValue {
			none = none || a.Region || a.Kind == "group"
			continue
		}
		if a.ValueMax <= a.Value {
			continue
		}
		i, j := sc.Step(a.Value), sc.Step(a.ValueMax)
		k := fmt.Sprint(i, "-", j)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, LegendEntry{Text: sc.Label(i) + "–" + sc.Label(j), Kind: "box", Class: "scale:" + k,
			Style: Style{Fill: "url(#" + RangeID(sc.Colour(i), sc.Colour(j)) + ")", Stroke: "#8a8a8a"}})
	}
	if none && sc.None != "" {
		out = append(out, LegendEntry{Text: sc.None, Kind: "box", Class: "scale:none", Style: Style{Fill: sc.noneColour(), Stroke: "#8a8a8a"}})
	}
	return out
}

// NameColour is the text colour of an area's name set inside an area
// filled by its value (a sector without one: by its parent's): white on
// a fill where white reads better than black, else colour, the name's
// own. A name on a leader, outside, keeps its own.
func (s *Scene) NameColour(a *Area, colour string) string {
	if a == nil || a.Label == nil || len(a.Label.Leader) > 1 {
		return colour
	}
	lo, _, ok := s.Fill(a)
	if !ok && a.SectorOf != "" { // unfilled: its parent's fill shows
		if p := s.Area(a.SectorOf); p != nil {
			if p.In != "" {
				p = s.Area(p.In) // drawn as its group
			}
			if p != nil {
				lo, _, ok = s.Fill(p)
			}
		}
	}
	if !ok {
		return colour
	}
	w, okw := Contrast(lo, "#ffffff")
	b, okb := Contrast(lo, "#000000")
	if okw && okb && w > b {
		return "#ffffff"
	}
	return colour
}

// AttributionInLegend says the credits line goes at the foot of the
// legend box, as its last note: when there is a legend box anyway (lines
// or a scale listed, a title, notes). Without one it goes at the foot
// of the canvas (label.AttributionBox).
func (s *Scene) AttributionInLegend() bool {
	if s.Attribution == "" {
		return false
	}
	l := s.Legend
	return l.Heading != "" || l.Subheading != "" || len(l.Notes) > 0 || (l.Show && len(s.LegendEntries()) > 0)
}

// LegendNotes are the notes at the foot of the legend box: the map's,
// then the attribution when it goes there.
func (s *Scene) LegendNotes() []string {
	if s.AttributionInLegend() {
		return append(append([]string(nil), s.Legend.Notes...), s.Attribution)
	}
	return s.Legend.Notes
}

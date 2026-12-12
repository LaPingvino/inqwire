// Package label measures labels and places them. Labels inside nodes
// and group titles are fixed; labels beside nodes and hub capsules,
// along edges, and area names are placed by the solver (Solve), shared
// by every layout engine.
package label

import (
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// Defaults for labels whose style names no font.
const (
	DefaultFamily   = "Helvetica, Arial, sans-serif"
	DefaultFontSize = 14.0
)

// FontOf is the font a resolved style asks for, with defaults filled in.
func FontOf(st scene.Style) text.Font {
	f := text.Font{Family: st.FontFamily, Size: st.FontSize, Bold: st.Bold, Italic: st.Italic}
	if f.Family == "" {
		f.Family = DefaultFamily
	}
	if f.Size <= 0 {
		f.Size = DefaultFontSize
	}
	return f
}

// Measure sets Size, Ascent and LineHeight on every label in the scene.
// A nil Measurer means text.Rough.
func Measure(s *scene.Scene, m text.Measurer) {
	if m == nil {
		m = text.Rough{}
	}
	for _, r := range s.Labels() {
		b := text.MeasureLines(m, r.Label.Lines(), FontOf(r.Style))
		r.Label.Size = geom.Pt(b.Width, b.Height)
		r.Label.Ascent = b.Ascent
		r.Label.LineHeight = b.LineHeight
	}
}

// groupTitlePad is the space between a group's top edge and its title.
const groupTitlePad = 4

// PlaceFixed places the labels the solver does not move: inside labels
// centred in their node, group titles at the top centre of their box.
// It also gives area names a first place, at the centre of their area
// (or at their hinted offset), which Solve then improves. Labels must be
// measured first.
func PlaceFixed(s *scene.Scene) {
	for _, r := range s.Labels() {
		l := r.Label
		switch r.Kind {
		case scene.NodeInside:
			if r.Node.Positioned {
				l.Box = geom.Centered(r.Node.Pos, l.Size.X, l.Size.Y)
				l.Dir, l.Placed = scene.C, true
			}
		case scene.GroupTitle:
			b := r.Group.Bounds
			if !b.Empty() {
				c := b.Center()
				y := b.Min.Y + groupTitlePad
				if l.Hint.Dir == scene.S {
					y = b.Max.Y - groupTitlePad - l.Size.Y
				}
				l.Box = geom.R(c.X-l.Size.X/2, y, l.Size.X, l.Size.Y)
				l.Dir, l.Placed = scene.C, true
			}
		case scene.AreaName:
			b := r.Area.Bounds()
			if !b.Empty() {
				c := b.Center()
				if l.Hint.HasOffset {
					c = c.Add(l.Hint.Offset)
				}
				l.Box = geom.Centered(c, l.Size.X, l.Size.Y)
				l.Dir, l.Placed = scene.C, true
			}
		}
	}
}

// Legend metrics, in points.
const (
	LegendPad    = 6
	LegendSwatch = 24
	LegendGap    = 6
)

// LegendFont is the font of legend rows: the scene default, a little
// smaller.
func LegendFont(s *scene.Scene) text.Font {
	f := FontOf(s.Default)
	f.Size *= 0.85
	return f
}

// LayoutLegend sets s.Legend.Box. On a fixed canvas the legend goes
// inside the chosen corner; otherwise below or above the drawing, at the
// chosen side, so it never covers anything. It does nothing when the
// legend is off or has no entries.
func LayoutLegend(s *scene.Scene, m text.Measurer) {
	s.Legend.Box = geom.Rect{}
	entries := s.LegendEntries()
	if !s.Legend.Show || len(entries) == 0 {
		return
	}
	if m == nil {
		m = text.Rough{}
	}
	f := LegendFont(s)
	row := f.Size * text.LineGap * 1.15
	w := 0.0
	for _, e := range entries {
		w = max(w, m.Measure(e.Text, f).Width)
	}
	w += LegendSwatch + LegendGap
	h := float64(len(entries)) * row
	if s.Legend.Title != "" {
		tf := f
		tf.Bold = true
		w = max(w, m.Measure(s.Legend.Title, tf).Width)
		h += row
	}
	w += 2 * LegendPad
	h += 2 * LegendPad
	corner := s.Legend.Corner
	if corner == "" {
		corner = scene.SE
	}
	dx, dy := corner.Vector()
	var b geom.Rect
	if s.CanvasFixed {
		b = s.Canvas
	} else {
		b = s.Bounds()
	}
	x := b.Max.X - w
	if dx < 0 {
		x = b.Min.X
	}
	var y float64
	switch {
	case s.CanvasFixed && dy < 0:
		y = b.Min.Y
	case s.CanvasFixed:
		y = b.Max.Y - h
	case dy < 0:
		y = b.Min.Y - h - LegendGap
	default:
		y = b.Max.Y + LegendGap
	}
	if s.CanvasFixed {
		x += -dx * LegendPad
		y += -dy * LegendPad
		if dy == 0 {
			y -= LegendPad
		}
	}
	s.Legend.Box = geom.R(x, y, w, h)
}

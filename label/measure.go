// Package label measures labels and places them. Labels inside nodes
// and group titles are fixed; labels beside nodes and hub capsules,
// along edges, and area names are placed by the solver (Solve), shared
// by every layout engine.
package label

import (
	"strings"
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
// A nil Measurer means text.Default (real font widths).
func Measure(s *scene.Scene, m text.Measurer) {
	if m == nil {
		m = text.Default
	}
	floor := s.TypeFloor()
	for _, r := range s.Labels() {
		v := measureBlock(m, r.Label.Lines(), r.Label, FontOf(r.Style), floor)
		v.set(r.Label)
	}
}

// Sublabel metrics: its size relative to the name's, and the extra space
// between the name and the sublabel, in the name's font sizes, on top of
// the ordinary line spacing.
const (
	SubScale = 0.85
	SubGap   = 0.3
)

// SubFont is the font of a sublabel under a name in font f: smaller and
// never bold.
func SubFont(f text.Font) text.Font {
	f.Size *= SubScale
	f.Bold = false
	return f
}

// Badge metrics, in the badge's font sizes: the pill's height, the
// text's padding at each end, the space between badges; and the space
// above the row, in the name's font sizes.
const (
	BadgeScale  = 0.75
	BadgeHeight = 1.45
	BadgePad    = 0.45
	BadgeSpace  = 0.35
	BadgeAbove  = 0.3
)

// BadgeFont is the font of badges under a name in font f.
func BadgeFont(f text.Font) text.Font {
	f.Size *= BadgeScale
	f.Bold = true
	f.Italic = false
	return f
}

// BadgeWidths are the widths of a label's badges, in points.
func BadgeWidths(m text.Measurer, bs []scene.Badge, f text.Font) []float64 {
	bf := BadgeFont(f)
	out := make([]float64, len(bs))
	for i, b := range bs {
		out[i] = m.Measure(b.Text, bf).Width + 2*BadgePad*bf.Size
	}
	return out
}

// block is how a label's text is set: its size, the first baseline,
// the line spacing and where the sublabel and the badges go.
type block struct {
	size                geom.Point
	ascent, lineHeight  float64
	subTop, subSize     float64
	badgeTop, badgeSize float64
	badgeWidths         []float64
}

func (b block) set(l *scene.Label) {
	l.Size, l.Ascent, l.LineHeight = b.size, b.ascent, b.lineHeight
	l.SubTop, l.SubSize = b.subTop, b.subSize
	l.BadgeTop, l.BadgeSize, l.BadgeWidths = b.badgeTop, b.badgeSize, b.badgeWidths
}

// measureBlock measures name lines in font f with the label's sublabel
// and badges under them.
func measureBlock(m text.Measurer, lines []string, l *scene.Label, f text.Font, floor float64) block {
	b := text.MeasureLines(m, lines, f)
	out := block{size: geom.Pt(b.Width, b.Height), ascent: b.Ascent, lineHeight: b.LineHeight}
	if l.Pill {
		// a pill round the text: half an em of padding at the ends,
		// a fifth above and below
		px, py := PillPadX*f.Size, PillPadY*f.Size
		out.size = geom.Pt(out.size.X+2*px, out.size.Y+2*py)
		out.ascent += py
		return out
	}
	if l.Sub != "" {
		sf := SubFont(f)
		sf.Size = max(sf.Size, floor)
		sb := text.MeasureLines(m, []string{l.Sub}, sf)
		out.subTop = out.size.Y + SubGap*f.Size + sb.Ascent
		out.subSize = sf.Size
		out.size = geom.Pt(max(out.size.X, sb.Width), out.size.Y+SubGap*f.Size+sb.Height)
	}
	if len(l.Badges) > 0 {
		bfont := f // the name's font as badges take it
		if BadgeFont(f).Size < floor {
			bfont.Size = floor / BadgeScale // badges at the floor
		}
		bf := BadgeFont(bfont)
		w := 0.0
		out.badgeWidths = BadgeWidths(m, l.Badges, bfont)
		for i, bw := range out.badgeWidths {
			if i > 0 {
				w += BadgeSpace * bf.Size
			}
			w += bw
		}
		out.badgeTop = out.size.Y + BadgeAbove*f.Size
		out.badgeSize = bf.Size
		out.size = geom.Pt(max(out.size.X, w), out.badgeTop+BadgeHeight*bf.Size)
	}
	return out
}

// PillPadX and PillPadY are a pill's padding round its text, in font
// sizes.
const (
	PillPadX = 0.45
	PillPadY = 0.18
)

// groupTitlePad is the space between a group's top edge and its title.
const groupTitlePad = 4

// BoxPad is the space inside a box around its body text, in points.
const BoxPad = 8

// bodyGap is the space between a box's title and its body: more than
// the least gap between labels (GapEm), so the two do not read as one.
func bodyGap(body *scene.Label) float64 {
	return max(groupTitlePad, 0.55*body.LineHeight)
}

// BoxSize is the least size of a box that holds its title and body,
// the labels being measured.
func BoxSize(g *scene.Group) geom.Point {
	w, h := 0.0, 2.0*groupTitlePad
	if t := g.Label; t != nil && t.Text != "" {
		w = t.Size.X
		h += t.Size.Y
		if b := g.Body; b != nil && b.Text != "" {
			h += bodyGap(b)
		}
	}
	if b := g.Body; b != nil && b.Text != "" {
		w = max(w, b.Size.X)
		h += b.Size.Y + BoxPad - groupTitlePad
	}
	return geom.Pt(w+2*BoxPad, h)
}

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
		case scene.GroupBody:
			b := r.Group.Bounds
			if !b.Empty() {
				y := b.Min.Y + groupTitlePad
				if t := r.Group.Label; t != nil && t.Text != "" {
					y += t.Size.Y + bodyGap(l)
				}
				l.Box = geom.R(b.Min.X+BoxPad, y, l.Size.X, l.Size.Y)
				l.Dir, l.Placed = scene.E, true
			}
		case scene.GroupTitle:
			b := r.Group.Bounds
			if !b.Empty() {
				c := b.Center()
				y := b.Min.Y + groupTitlePad
				if l.Hint.Dir == scene.S {
					y = b.Max.Y - groupTitlePad - l.Size.Y
				}
				l.Box = titlePlace(s, r, b, y, c.X)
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

// TitleBand is where a group's title goes when nothing moves it: centred
// in the band at the top of its box (at the foot for a title hinted
// south). A router keeps edges out of it, so the title need not dodge.
func TitleBand(g *scene.Group) geom.Rect {
	l, b := g.Label, g.Bounds
	if l == nil || l.Text == "" || b.Empty() {
		return geom.Rect{}
	}
	y := b.Min.Y + groupTitlePad
	if l.Hint.Dir == scene.S {
		y = b.Max.Y - groupTitlePad - l.Size.Y
	}
	return geom.R(b.Center().X-l.Size.X/2, y, l.Size.X, l.Size.Y)
}

// titlePlace is where a group's title goes in the band at y: centred,
// unless edges run through it there and less of them at the left or
// the right of the band (an arrow entering a cluster from above runs
// through a centred title); style property label.title-dodge. Ties
// keep the earlier place.
func titlePlace(s *scene.Scene, r scene.LabelRef, b geom.Rect, y, cx float64) geom.Rect {
	l := r.Label
	w, h := l.Size.X, l.Size.Y
	places := []geom.Rect{geom.R(cx-w/2, y, w, h)}
	if s.KnobOn(scene.KnobTitleDodge) && b.W() >= w+2*BoxPad+1 {
		places = append(places, geom.R(b.Min.X+BoxPad, y, w, h), geom.R(b.Max.X-BoxPad-w, y, w, h))
	}
	fs := FontOf(r.Style).Size
	best, bestN := places[0], -1
	for _, p := range places {
		ll := *l
		ll.Box = p
		ink := Ink(&ll, fs)
		n := 0
		for _, e := range s.Edges {
			if path := s.EdgePath(e); len(path) > 1 && LineIn(path, 0, ink) > LineInMin {
				n++
			}
		}
		if bestN < 0 || n < bestN {
			best, bestN = p, n
		}
		if n == 0 {
			break
		}
	}
	return best
}

// Legend metrics, in points.
const (
	LegendPad       = 6
	LegendSwatch    = 24
	LegendGap       = 6
	LegendColumnGap = 10
)

// LegendFont is the font of legend rows: the scene default, a little
// smaller.
func LegendFont(s *scene.Scene) text.Font {
	f := FontOf(s.Default)
	f.Size = s.AtFloor(f.Size * 0.85)
	return f
}

// NoteFont is the font of footnotes at the foot of the legend box.
func NoteFont(s *scene.Scene) text.Font {
	f := FontOf(s.Default)
	f.Size = s.AtFloor(f.Size * 0.8)
	f.Bold = false
	return f
}

// AttributionFont is the font of the credits line at the foot of the
// drawing: as small as the footnotes.
func AttributionFont(s *scene.Scene) text.Font { return NoteFont(s) }

// AttributionPad is the space between the credits line and the edge of
// the drawing, in points.
const AttributionPad = 3.0

// AttributionBox is where the credits line goes on the canvas: along
// its foot, at its left; empty without one.
func AttributionBox(s *scene.Scene, m text.Measurer) geom.Rect {
	if s.Attribution == "" || s.AttributionInLegend() {
		return geom.Rect{} // none, or the legend's last note
	}
	if m == nil {
		m = text.Default
	}
	f := AttributionFont(s)
	b := text.MeasureLines(m, []string{s.Attribution}, f)
	c := s.Canvas
	return geom.R(c.Min.X+AttributionPad, c.Max.Y-AttributionPad-b.Height, b.Width, b.Height)
}

// NoteGap is the space above the footnotes, in their font sizes.
const NoteGap = 0.6

// HeadingFont is the font of the map's title in the legend box: the
// default font, larger and bold.
func HeadingFont(s *scene.Scene) text.Font {
	f := FontOf(s.Default)
	f.Size *= 1.6
	f.Bold = true
	return f
}

// SubheadingFont is the font of the map's subtitle.
func SubheadingFont(s *scene.Scene) text.Font {
	f := FontOf(s.Default)
	f.Bold = false
	return f
}

// HeadingHeight is the height the title and subtitle take at the top of
// the legend box, with the space under them when rows follow.
func HeadingHeight(s *scene.Scene, rows bool) float64 {
	h := 0.0
	if s.Legend.Heading != "" {
		h += HeadingFont(s).Size * 1.25
	}
	if s.Legend.Subheading != "" {
		h += SubheadingFont(s).Size * 1.35
	}
	if h > 0 && rows {
		h += 0.5 * FontOf(s.Default).Size
	}
	return h
}

// LegendSize is the size the legend box takes (its title block, rows
// and notes), as LayoutLegend lays it out; ok is false when there is no
// legend to draw. Labels must have been measured.
func LegendSize(s *scene.Scene, m text.Measurer) (w, h float64, ok bool) {
	return legendSize(s, m, s.Knob(scene.KnobLegendColumnsShare), s.Knob(scene.KnobLegendTallShare))
}

// LayoutLegend sets s.Legend.Box. On a fixed canvas the legend goes
// inside it, along its edge, where it covers no station, hub or line:
// the chosen corner when that is free, else the free place along the
// edge nearest to it (PlaceLegend). Otherwise it goes below or above
// the drawing, at the chosen side, so it never covers anything. It does
// nothing when the legend is off or has no entries.
func LayoutLegend(s *scene.Scene, m text.Measurer) {
	s.Legend.Box = geom.Rect{}
	w, h, ok := legendSize(s, m, s.Knob(scene.KnobLegendColumnsShare), s.Knob(scene.KnobLegendTallShare))
	if !ok {
		return
	}
	corner := s.Legend.Corner
	if corner == "" {
		corner = scene.SE
	}
	if s.CanvasFixed {
		s.Legend.Box = PlaceLegend(s, w, h, corner)
		return
	}
	dx, dy := corner.Vector()
	b := s.Bounds()
	x := b.Max.X - w
	if dx < 0 {
		x = b.Min.X
	}
	y := b.Max.Y + LegendGap
	if dy < 0 {
		y = b.Min.Y - h - LegendGap
	}
	s.Legend.Box = geom.R(x, y, w, h)
}

// legendSize is the legend box's size; ok is false when there is no
// legend to draw.
// Columns take at most share of the canvas width, and only when the
// rows take more than tall of its height.
func legendSize(s *scene.Scene, m text.Measurer, share, tall float64) (w, h float64, ok bool) {
	s.FreezeLegend()
	entries := s.LegendEntries()
	if !s.Legend.Show {
		entries = nil
	}
	notes := s.LegendNotes()
	if len(entries) == 0 && s.Legend.Heading == "" && s.Legend.Subheading == "" && len(notes) == 0 {
		return 0, 0, false
	}
	if m == nil {
		m = text.Default
	}
	f := LegendFont(s)
	if len(notes) > 0 {
		nf := NoteFont(s)
		if len(entries) > 0 || s.Legend.Heading != "" || s.Legend.Subheading != "" {
			h += NoteGap * nf.Size
		}
		for _, n := range notes {
			w = max(w, m.Measure(n, nf).Width)
			h += nf.Size * text.LineGap
		}
	}
	row := f.Size * text.LineGap * 1.15
	ew := 0.0
	for _, e := range entries {
		ew = max(ew, m.Measure(e.Text, f).Width+LegendSwatch+LegendGap)
	}
	// A long legend on a canvas too small for it goes into columns
	// (column-major), as the legend.columns-* style properties allow.
	cols, rows := 1, len(entries)
	if s.CanvasFixed && float64(len(entries)) >= s.Knob(scene.KnobLegendColumnsMin) {
		for float64(cols) < s.Knob(scene.KnobLegendColumnsMax) {
			if float64(rows)*row <= tall*s.Canvas.H() {
				break
			}
			c := cols + 1
			if float64(c)*ew+float64(c-1)*LegendColumnGap > share*s.Canvas.W() {
				break
			}
			cols, rows = c, (len(entries)+c-1)/c
		}
	}
	s.Legend.Wrapped = nil
	if avail := s.Canvas.W() - 4*LegendPad; s.CanvasFixed && cols == 1 && ew > avail && avail > 0 {
		// one column wider than the canvas: the long entries broken
		// over lines at word gaps to fit it (a word longer stays whole)
		tw := avail - LegendSwatch - LegendGap
		ew = 0
		extra := 0
		s.Legend.Wrapped = make([][]string, len(entries))
		for i, e := range entries {
			lines := wrapWords(e.Text, tw, func(t string) float64 { return m.Measure(t, f).Width })
			s.Legend.Wrapped[i] = lines
			extra += len(lines) - 1
			for _, l := range lines {
				ew = max(ew, m.Measure(l, f).Width+LegendSwatch+LegendGap)
			}
		}
		h += float64(extra) * LegendWrapLine(f.Size)
	}
	s.Legend.Columns, s.Legend.ColumnWidth = cols, ew
	w = max(w, float64(cols)*ew+float64(cols-1)*LegendColumnGap)
	h += float64(rows) * row
	if s.Legend.Heading != "" {
		w = max(w, m.Measure(s.Legend.Heading, HeadingFont(s)).Width)
	}
	if s.Legend.Subheading != "" {
		w = max(w, m.Measure(s.Legend.Subheading, SubheadingFont(s)).Width)
	}
	h += HeadingHeight(s, len(entries) > 0)
	if s.Legend.Title != "" && len(entries) > 0 {
		tf := f
		tf.Bold = true
		w = max(w, m.Measure(s.Legend.Title, tf).Width)
		h += row
	}
	w += 2 * LegendPad
	h += 2 * LegendPad
	return w, h, true
}

// LegendWrapLine is the height a wrapped legend entry's every line
// after its first adds, for type of size f.
func LegendWrapLine(f float64) float64 { return float64(f * text.LineGap) }

// wrapWords breaks s at spaces into lines no wider than w as measured
// (a word wider than w on a line of its own), greedily.
func wrapWords(s string, w float64, width func(string) float64) []string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return []string{s}
	}
	var lines []string
	cur := words[0]
	for _, wd := range words[1:] {
		if t := cur + " " + wd; width(t) <= w {
			cur = t
			continue
		}
		lines = append(lines, cur)
		cur = wd
	}
	return append(lines, cur)
}

// TypeSizes are the drawing's type sizes in canvas points, as the fit
// and the checks judge them: ordinary is the size most of its text is
// set in (the most labels, the smaller on a tie), smallest the least
// size of any text drawn (a sublabel's included). Labels the solver
// left without a place are not drawn and do not count. A drawing with
// no text has DefaultFontSize for both.
func TypeSizes(s *scene.Scene) (ordinary, smallest float64) {
	count := map[float64]int{}
	for _, l := range s.Labels() {
		if !Drawn(l) || l.Label.Text == "" {
			continue
		}
		fs := FontOf(l.Style).Size
		count[fs]++
		if smallest == 0 || fs < smallest {
			smallest = fs
		}
		if l.Label.SubSize > 0 && l.Label.SubSize < smallest {
			smallest = l.Label.SubSize
		}
	}
	best := 0
	for fs, n := range count {
		if n > best || n == best && fs < ordinary {
			ordinary, best = fs, n
		}
	}
	if best == 0 {
		return DefaultFontSize, DefaultFontSize
	}
	return ordinary, smallest
}

// Drawn reports whether a label is drawn: placed, or of a kind that is
// not placed by the solver (text inside a node, a group's title).
func Drawn(l scene.LabelRef) bool {
	return l.Label.Placed || !l.Kind.Movable()
}

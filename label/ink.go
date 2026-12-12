package label

import (
	"strings"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// CapHeight is the height of capital letters in font sizes, about the
// same in every sans-serif InqWire measures.
const CapHeight = 0.72

// LineInMin is the length of a line's centre line, in points, that must
// reach into a label's letters before the line counts as running
// through it, for the solver and the check alike.
const LineInMin = 0.5

// descenders are the characters that reach below the baseline.
const descenders = "gjpqyQ,;()[]{}|/çşţąęįųµ"

// Ink is the part of a label's box its letters take: the box without
// the space above the capitals and, for a single line with no
// descenders, without the space under the baseline. A line that only
// passes through that empty space grazes the label but does not run
// through it.
func Ink(l *scene.Label, fs float64) geom.Rect {
	return inkOf(l.Box, l.Ascent, l.DrawLines(), l.Sub != "" || len(l.Badges) > 0, fs)
}

func inkOf(box geom.Rect, ascent float64, lines []string, more bool, fs float64) geom.Rect {
	if box.Empty() || ascent <= 0 {
		return box
	}
	ink := box
	if top := ascent - CapHeight*fs; top > 0 {
		ink.Min.Y += top
	}
	if len(lines) == 1 && !more && !strings.ContainsAny(lines[0], descenders) {
		ink.Max.Y = box.Min.Y + ascent
	}
	if ink.Max.Y <= ink.Min.Y {
		return box
	}
	return ink
}

// LineIn is how far a drawn line reaches into a label's letters: the
// length of its centre line p inside the ink box widened by half the
// stroke width w (0: the centre line alone). A line whose centre runs
// through the letters crosses the label; one whose stroke only touches
// them is a lesser fault (the solver's EdgeTouch, the check's
// edge_touches_label); one in the empty space under them is neither.
func LineIn(p geom.Polyline, w float64, ink geom.Rect) float64 {
	if len(p) < 2 || ink.Empty() {
		return 0
	}
	r := ink.Inset(-w / 2)
	if p.Bounds().Overlap(r.Inset(-1)) == 0 && !p.Bounds().Empty() {
		return 0
	}
	return p.LengthIn(r)
}

// StrokeOf is the width an edge is drawn with (1 when its style has
// none).
func StrokeOf(s *scene.Scene, e *scene.Edge) float64 {
	if w := s.EdgeStyle(e).StrokeWidth; w > 0 {
		return w
	}
	return 1
}

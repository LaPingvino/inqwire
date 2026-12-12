// Package text is how InqWire learns how big a piece of text is. Callers
// with real fonts (InQuire's font engine) implement Measurer so label
// boxes match the printed page; Rough is a built-in estimate that lets
// the library work on its own.
package text

import "unicode"

// Font names a face and size.
type Font struct {
	Family string // CSS-style family list, e.g. "Helvetica, Arial, sans-serif"
	Size   float64
	Bold   bool
	Italic bool
}

// Extent is the size of one line of text. Ascent and Descent are
// measured from the baseline, both positive.
type Extent struct {
	Width, Ascent, Descent float64
}

// Measurer measures a single line of text (no newlines) in a font.
type Measurer interface {
	Measure(s string, f Font) Extent
}

// Block is the size of a multi-line text block.
type Block struct {
	Width, Height float64
	Ascent        float64 // of the first line
	LineHeight    float64 // baseline to baseline
}

// LineGap is the line height as a multiple of the font size.
const LineGap = 1.2

// MeasureLines measures lines stacked LineGap×size apart.
func MeasureLines(m Measurer, lines []string, f Font) Block {
	var b Block
	b.LineHeight = f.Size * LineGap
	var last Extent
	for i, l := range lines {
		e := m.Measure(l, f)
		if e.Width > b.Width {
			b.Width = e.Width
		}
		if i == 0 {
			b.Ascent = e.Ascent
		}
		last = e
	}
	if len(lines) > 0 {
		b.Height = b.Ascent + float64(len(lines)-1)*b.LineHeight + last.Descent
	}
	return b
}

// Rough estimates widths from character classes, tuned to a typical
// sans-serif (Helvetica/Arial). It is deterministic and needs no font
// files; expect ±10 % on Latin text.
type Rough struct{}

// Measure implements Measurer.
func (Rough) Measure(s string, f Font) Extent {
	w := 0.0
	for _, r := range s {
		w += runeWidth(r)
	}
	if f.Bold {
		w *= 1.07
	}
	return Extent{Width: w * f.Size, Ascent: 0.77 * f.Size, Descent: 0.23 * f.Size}
}

// runeWidth is the advance of r in ems.
func runeWidth(r rune) float64 {
	switch {
	case unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Me, r) || r == '​' || r == '‍':
		return 0
	case wide(r):
		return 1.0
	case r == ' ':
		return 0.278
	case r >= '0' && r <= '9':
		return 0.556
	}
	switch r {
	case 'i', 'j', 'l', '.', ',', ':', ';', '\'', '|', '!', 'í', 'ì', 'ï', 'î':
		return 0.24
	case 'f', 't', 'r', 'I', '(', ')', '[', ']', '/', '-', '"':
		return 0.33
	case 'm', 'w':
		return 0.83
	case 'M', 'W', '@', '%':
		return 0.92
	}
	if unicode.IsUpper(r) {
		return 0.68
	}
	if unicode.IsPunct(r) || unicode.IsSymbol(r) {
		return 0.5
	}
	return 0.54
}

// wide reports East Asian wide and fullwidth characters.
func wide(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r) ||
		(r >= 0xFF00 && r <= 0xFF60) || (r >= 0x3000 && r <= 0x303F)
}

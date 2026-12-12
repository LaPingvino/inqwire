package scene

import (
	"math"
	"strconv"
	"strings"
)

// LowContrast is the contrast ratio with a white page below which a line
// is hard to see at pocket size (official light yellows and limes are
// about 1.5): the check line_low_contrast notes it, and an automatic
// casing (Scene.Casing) outlines it.
const LowContrast = 1.8

// CasingWidth is the width of a casing on each side of a line, in
// points.
const CasingWidth = 0.75

// Luminance is a CSS colour's relative luminance (WCAG 2), from #rgb or
// #rrggbb or one of a few names; ok is false for any other colour.
func Luminance(c string) (float64, bool) {
	c = strings.ToLower(strings.TrimSpace(c))
	switch c {
	case "white":
		c = "#ffffff"
	case "black":
		c = "#000000"
	}
	if !strings.HasPrefix(c, "#") {
		return 0, false
	}
	h := c[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, false
	}
	lin := func(x uint64) float64 {
		f := float64(x) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	r, g, b := lin(v>>16&0xff), lin(v>>8&0xff), lin(v&0xff)
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}

// Contrast is the WCAG contrast ratio of two colours (1 to 21); ok is
// false when either is not a colour Luminance reads.
func Contrast(a, b string) (float64, bool) {
	la, oka := Luminance(a)
	lb, okb := Luminance(b)
	if !oka || !okb {
		return 0, false
	}
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05), true
}

// CasingOf is the casing a line drawn in style st gets: its own, or the
// scene's automatic one when the line is hard to see on white.
func (s *Scene) CasingOf(st Style) string {
	if st.Casing != "" {
		if st.Casing == "none" {
			return ""
		}
		return st.Casing
	}
	if s.Casing == "" {
		return ""
	}
	if c, ok := Contrast(st.Stroke, "white"); ok && c < LowContrast-1e-9 {
		return s.Casing
	}
	return ""
}

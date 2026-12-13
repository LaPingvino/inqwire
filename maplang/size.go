package maplang

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// fit lays the map out for target t instead of the canvas as written:
// the canvas becomes the target's box (its height, when the target has
// none, keeps the written proportions), labels take the size class's
// type size, and line widths, station sizes and every other text size
// keep their proportion to the type. The grid, margin and coastline
// tolerance are kept in proportion to the canvas. The map then prints
// one canvas point per point (Scene.Scale 1). st is how far fitting has
// given: its type size instead of the class's, the margin tightened
// when spacing has given; it is put on the scene for the solver.
func (m *Map) fit(t scene.Target, st scene.Fit) {
	s := m.Scene
	t, spec := s.ResolveTarget(t)
	if st.Font > 0 {
		spec.Font = st.Font
	}
	s.Fit = &st
	w0, h0 := s.Canvas.W(), s.Canvas.H()
	if w0 <= 0 || h0 <= 0 {
		w0, h0 = DefaultWidth, DefaultHeight
	}
	w, h := t.Width, t.Height
	if h <= 0 {
		h = w * h0 / w0
	} else if s.KnobOn(scene.KnobAspect) {
		// aspect = keep: the canvas as written, as large as fits the box.
		if float64(w*h0) > float64(h*w0) {
			w = h * w0 / h0
		} else {
			h = w * h0 / w0
		}
	}
	k := w / w0 // canvas scale
	f0 := s.Default.FontSize
	if f0 <= 0 {
		f0 = DefaultFontSize
	}
	r := spec.Font / f0 // type scale
	s.Canvas = geom.R(0, 0, w, h)
	s.Target, s.Scale = t, 1
	m.scaleType(r)
	m.typeScale = r
	for _, n := range s.Nodes {
		if n.Pinned && n.Positioned {
			n.Pos = n.Pos.Scale(k)
		}
	}
	for _, a := range s.Areas {
		if a.Anchor != nil && a.GeoAnchor == nil {
			p := a.Anchor.Scale(k)
			a.Anchor = &p
		}
	}
	for _, b := range m.Boxes {
		if b.Pos != nil {
			p := b.Pos.Scale(k)
			b.Pos = &p
		}
		b.Size = b.Size.Scale(k)
	}
	lo := &m.Layout
	if lo.Margin > 0 {
		lo.Margin = math.Max(lo.Margin*k, spec.Font)
	} else {
		lo.Margin = math.Max(24*k, spec.Font)
	}
	if st.Spacing {
		lo.Margin = math.Max(lo.Margin*s.Knob(scene.KnobSpacing), spec.Font/2)
	}
	lo.Grid *= k
	lo.Simplify *= k
}

// scaleType scales every type size, line width, dash, station size and
// label offset by r, keeping their proportions (fit, and a style
// sheet's type as written).
func (m *Map) scaleType(r float64) {
	s := m.Scene
	scaleStyle := func(st *scene.Style) {
		st.FontSize *= r
		st.StrokeWidth *= r
		if len(st.Dash) > 0 {
			st.Dash = append([]float64(nil), st.Dash...)
		}
		for i := range st.Dash {
			st.Dash[i] *= r
		}
	}
	scaleStyle(&s.Default)
	for name, st := range s.Styles {
		scaleStyle(&st)
		s.Styles[name] = st
	}
	for _, n := range s.Nodes {
		scaleStyle(&n.Style)
		n.Size = n.Size.Scale(r)
		if n.XLabel != nil && n.XLabel.Hint.HasOffset {
			n.XLabel.Hint.Offset = n.XLabel.Hint.Offset.Scale(r)
		}
	}
	for _, l := range s.Lines {
		scaleStyle(&l.Style)
	}
	for _, e := range s.Edges {
		scaleStyle(&e.Style)
	}
	for _, g := range s.Groups {
		scaleStyle(&g.Style)
	}
	for _, a := range s.Areas {
		scaleStyle(&a.Style)
	}
}

// retype sets the map's type as written to r times its own, every
// other size in proportion (a style sheet's font-size on the drawing).
func (m *Map) retype(r float64) {
	m.scaleType(r)
	m.typeScale = m.scale() * r
}

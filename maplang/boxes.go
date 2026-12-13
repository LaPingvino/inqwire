package maplang

import (
	"math"
	"sort"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

// BoxGap is the space between boxes flowed over the canvas, in points.
const BoxGap = 14.0

// placeBoxes sets every box's bounds, its labels being measured: a box
// with pos where it says (its size given or fitted to its text); the
// others in rows, columns per row (row given, or the next with room),
// each row centred, the block centred on the canvas less the margin,
// every flowed box as wide as the widest text needs (no wider than its
// column), wider when its own text needs it and its row has room. When
// the centred block would leave the legend (or the title block) too
// little room at the side of its corner and the canvas has it, the
// block is centred in what is left beside it, so the legend covers no
// box.
func placeBoxes(m *Map, meas text.Measurer) {
	s := m.Scene
	cols := m.Columns
	if cols <= 0 {
		cols = 2
	}
	margin := m.Layout.Margin
	if margin <= 0 {
		margin = 24
	}
	inner := s.Canvas.Inset(margin)
	need := map[string]geom.Point{}
	for _, b := range m.Boxes {
		if g := s.Group(b.ID); g != nil {
			sz := label.BoxSize(g)
			if b.Size.X > 0 {
				sz = b.Size
			}
			need[b.ID] = sz
		}
	}
	rows := map[int][]*Box{}
	cur := 1
	width := 0.0
	for _, b := range m.Boxes {
		g := s.Group(b.ID)
		if g == nil {
			continue
		}
		if b.Pos != nil {
			g.Bounds = geom.R(b.Pos.X, b.Pos.Y, need[b.ID].X, need[b.ID].Y)
			continue
		}
		r := b.Row
		if r == 0 {
			for len(rows[cur]) >= cols {
				cur++
			}
			r = cur
		}
		rows[r] = append(rows[r], b)
		if b.Size.X == 0 {
			width = math.Max(width, need[b.ID].X)
		}
	}
	if len(rows) == 0 {
		return
	}
	colW := (inner.W() - BoxGap*float64(cols-1)) / float64(cols)
	width = math.Min(width, colW)
	var order []int
	for r := range rows {
		order = append(order, r)
	}
	sort.Ints(order)
	heights := make([]float64, len(order))
	sum := 0.0
	for i, r := range order {
		for _, b := range rows[r] {
			heights[i] = math.Max(heights[i], need[b.ID].Y)
		}
		sum += heights[i]
	}
	gap := BoxGap
	total := sum + float64(gap*float64(len(order)-1))
	area := inner
	if _, lh, ok := label.LegendSize(s, meas); ok && (inner.H()-total)/2 < lh+gap {
		// The centred block leaves the legend no room at its side: make
		// it room there, the gaps between rows closing to half if need be.
		g := gap
		if sum+lh+float64(g*float64(len(order))) > inner.H()+1e-9 {
			g = (inner.H() - sum - lh) / float64(len(order))
		}
		if g >= BoxGap/2-1e-9 {
			gap, total = g, sum+float64(g*float64(len(order)-1))
			corner := s.Legend.Corner
			if corner == "" {
				corner = scene.SE
			}
			if _, dy := corner.Vector(); dy < 0 {
				area.Min.Y += lh + gap
			} else {
				area.Max.Y -= lh + gap
			}
		}
	}
	y := area.Min.Y + math.Max(0, (area.H()-total)/2)
	for i, r := range order {
		bs := rows[r]
		ws := make([]float64, len(bs))
		rowW := BoxGap * float64(len(bs)-1)
		// A box whose text needs more than the common width may take
		// its share of the row (all of it when alone).
		share := (inner.W() - BoxGap*float64(len(bs)-1)) / float64(len(bs))
		for k, b := range bs {
			ws[k] = math.Max(width, math.Min(need[b.ID].X, share))
			if b.Size.X > 0 {
				ws[k] = b.Size.X
			}
			rowW += ws[k]
		}
		x := inner.Min.X + (inner.W()-rowW)/2
		for k, b := range bs {
			h := heights[i]
			if b.Size.Y > 0 {
				h = b.Size.Y
			}
			s.Group(b.ID).Bounds = geom.R(x, y, ws[k], h)
			x += ws[k] + BoxGap
		}
		y += heights[i] + gap
	}
}

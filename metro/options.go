// Package metro lays out maps: it projects geographic positions onto the
// page, enlarges a crowded centre as the London Underground map does, and
// draws the lines schematically (segments at multiples of 45°, the
// stations' relative order and the network's topology kept), with
// coastlines simplified but still recognisable. Pinned stations keep
// their positions. Everything here is deterministic.
package metro

import "github.com/LaPingvino/inqwire/scene"

// Options tune Layout.
type Options struct {
	// Schematic draws lines at multiples of 45°; false keeps the
	// projected geography (straight lines from stop to stop).
	Schematic bool
	// Angles is the schematic angle set, the step between directions in
	// degrees: Octilinear (45, also 0), Orthogonal (90) or Hexalinear
	// (60).
	Angles float64
	// Plane reads positions as plane coordinates [x, y] (y up, any
	// unit: a floor plan in metres, a diagram's own units), not
	// longitude and latitude.
	Plane bool
	// Expand enlarges the centre; nil for none.
	Expand *Expand
	// Grid is the spacing of the schematic grid in points; 0 chooses one
	// from the station density.
	Grid float64
	// Margin is kept free around the stations, in points; default 24.
	Margin float64
	// Simplify is the coastline tolerance in points; 0 for a third of the
	// grid.
	Simplify float64
	// NoUntangle keeps the given positions even where a line doubles
	// back on a short link (for comparison; see Result.Untangled).
	NoUntangle bool
	// CornerRadius rounds the corners of routes, in points; nil for
	// DefaultCornerRadius, 0 for sharp corners.
	CornerRadius *float64
	// LineGap is the gap between lines drawn side by side, in points;
	// nil for DefaultLineGap.
	LineGap *float64
	// Smooth draws the lines flowing (style property route-shape =
	// "smooth"): on a schematic layout each keeps its octilinear track,
	// every corner rounded as far as its runs allow; otherwise every link
	// is a cubic whose ends follow the line's direction through each
	// stop. Positions are the same. A line's own scene.Line.RouteShape,
	// when set, wins; lines side by side on a link keep one shape.
	Smooth bool
	// Done, when closed, ends the schematic's optimisation early
	// (ctx.Done()): the layout is then unfinished, for a caller that
	// stops anyway.
	Done <-chan struct{}
}

// Route defaults.
const (
	DefaultCornerRadius = 6.0 // points
	DefaultLineGap      = 1.0 // points
)

func (o Options) cornerRadius() float64 {
	if o.CornerRadius != nil {
		return *o.CornerRadius
	}
	return DefaultCornerRadius
}

func (o Options) lineGap() float64 {
	if o.LineGap != nil {
		return *o.LineGap
	}
	return DefaultLineGap
}

// Expand is a TfL-style enlarged centre: within Radius of the centre
// distances grow by Factor; beyond it everything moves out by the same
// amount, so order and direction from the centre are kept.
type Expand struct {
	Centre string        // a station ID or name
	At     *scene.GeoPos // or a position
	Factor float64       // > 1 enlarges
	Radius float64       // kilometres
	// Outer scales distances beyond Radius (0 or 1: as they are; 0.6
	// draws the outskirts at 60 %, shortening long arms).
	Outer float64
	// Fixed keeps Factor as given; otherwise maplang.Draw may grow it
	// (GrowFactors) when that leaves fewer problems.
	Fixed bool
}

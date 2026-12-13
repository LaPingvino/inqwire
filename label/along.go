package label

import (
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Names along a feature. A river drawn narrower than its name is high
// holds no straight name; a name turned to follow it does
// (cartographic practice for a gently curving river), and an edge's
// name may be set along its edge (label-rule = "along"). The text is
// turned as a whole, straight: along the feature's direction where the
// name lies, not bent letter by letter round its curve.
//
// A turned label keeps Box as the bounding box of the turned text,
// which every coarse test may use safely (it only overstates); what
// decides needs the turned box itself: Corners, Overlap and the
// label's own frame (Frame, FramePath, FrameInk), in which the text is
// upright.
//
// Floating point: angles are whole multiples of AlongStep, their sines
// and cosines a table of constants, every product rounded on its own,
// so every platform turns alike.

// AlongStep is the step of a turned label's angle, in degrees.
const AlongStep = 5.0

// AlongMaxAngle is the steepest a name is turned, in degrees: steeper
// text is hard to read, and a feature that runs nearly north–south
// gets its name across it rather than standing on end.
const AlongMaxAngle = 60.0

// alongTurnCost is what turning a name costs, in units of
// Weights.Preference per 10°: a straight place of the same quality
// wins.
const alongTurnCost = 0.5

// sinSteps is sin(k·5°) for k = 0 … 18.
var sinSteps = [19]float64{
	0, 0.08715574274765817, 0.17364817766693033, 0.25881904510252074,
	0.3420201433256687, 0.42261826174069944, 0.5, 0.573576436351046,
	0.6427876096865393, 0.7071067811865476, 0.766044443118978, 0.8191520442889918,
	0.8660254037844386, 0.9063077870366499, 0.9396926207859083, 0.9659258262890683,
	0.984807753012208, 0.9961946980917455, 1,
}

// sincos is the sine and cosine of deg, a multiple of AlongStep in
// [-90, 90].
func sincos(deg float64) (float64, float64) {
	k := int(math.Round(math.Abs(deg) / AlongStep))
	if k > 18 {
		k = 18
	}
	s, c := sinSteps[k], sinSteps[18-k]
	if deg < 0 {
		s = -s
	}
	return s, c
}

// AlongAngle is the angle a name set along direction d takes: d's
// angle quantised to AlongStep, the right way up (in (-90, 90]); ok is
// false when that is steeper than AlongMaxAngle. 0 is no turn.
func AlongAngle(d geom.Point) (float64, bool) {
	if d.X == 0 && d.Y == 0 {
		return 0, false
	}
	deg := math.Atan2(d.Y, d.X) * 180 / math.Pi
	for deg > 90 {
		deg -= 180
	}
	for deg <= -90 {
		deg += 180
	}
	deg = math.Round(deg/AlongStep) * AlongStep
	if math.Abs(deg) > AlongMaxAngle {
		return 0, false
	}
	return deg, true
}

// turn rotates p about c by deg degrees, clockwise on the page (y down),
// as SVG's rotate does.
func turn(p, c geom.Point, deg float64) geom.Point {
	if deg == 0 {
		return p
	}
	s, co := sincos(deg)
	d := p.Sub(c)
	return geom.Pt(c.X+float64(d.X*co)-float64(d.Y*s), c.Y+float64(d.X*s)+float64(d.Y*co))
}

func turnPath(p geom.Polyline, c geom.Point, deg float64) geom.Polyline {
	out := make(geom.Polyline, len(p))
	for i, q := range p {
		out[i] = turn(q, c, deg)
	}
	return out
}

// turnedCorners are the corners of a w×h box about c turned by deg.
func turnedCorners(c geom.Point, w, h, deg float64) []geom.Point {
	out := make([]geom.Point, 4)
	for k, q := range []geom.Point{{X: -w / 2, Y: -h / 2}, {X: w / 2, Y: -h / 2}, {X: w / 2, Y: h / 2}, {X: -w / 2, Y: h / 2}} {
		out[k] = SnapPt(turn(c.Add(q), c, deg))
	}
	return out
}

// turnedBounds is the bounding box of a w×h box about c turned by deg.
func turnedBounds(c geom.Point, w, h, deg float64) geom.Rect {
	return geom.Polyline(turnedCorners(c, w, h, deg)).Bounds()
}

// Frame is a label's own box: its text's size about the centre of Box,
// before it is turned by Angle.
func Frame(l *scene.Label) geom.Rect {
	if l.Angle == 0 {
		return l.Box
	}
	return geom.Centered(l.Box.Center(), l.Size.X, l.Size.Y)
}

// Corners are the corners of the label's text as turned on the page.
func Corners(l *scene.Label) []geom.Point {
	if l.Angle == 0 {
		return rectCorners(l.Box)
	}
	return turnedCorners(l.Box.Center(), l.Size.X, l.Size.Y, l.Angle)
}

// FramePath is polyline p in the label's frame, where Frame is upright.
func FramePath(l *scene.Label, p geom.Polyline) geom.Polyline {
	if l.Angle == 0 {
		return p
	}
	return turnPath(p, l.Box.Center(), -l.Angle)
}

// FrameInk is the label's ink box (Ink) in its own frame.
func FrameInk(l *scene.Label, fs float64) geom.Rect {
	if l.Angle == 0 {
		return Ink(l, fs)
	}
	return inkOf(Frame(l), l.Ascent, l.DrawLines(), l.Sub != "" || len(l.Badges) > 0, fs)
}

// LineThrough is how far line p (stroke width w) reaches into the
// letters of label l, turned or not (LineIn in the label's frame).
func LineThrough(l *scene.Label, p geom.Polyline, w, fs float64) float64 {
	return LineIn(FramePath(l, p), w, FrameInk(l, fs))
}

// Overlap is the area two placed labels share, each as turned.
func Overlap(a, b *scene.Label) float64 {
	if a.Angle == 0 && b.Angle == 0 {
		return a.Box.Overlap(b.Box)
	}
	if a.Box.Overlap(b.Box) == 0 {
		return 0
	}
	return polyOverlap(Corners(a), Corners(b))
}

// OverlapRect is the area label l, as turned, shares with box r.
func OverlapRect(l *scene.Label, r geom.Rect) float64 {
	if l.Angle == 0 {
		return l.Box.Overlap(r)
	}
	if l.Box.Overlap(r) == 0 {
		return 0
	}
	return polyOverlap(Corners(l), rectCorners(r))
}

func rectCorners(r geom.Rect) []geom.Point {
	return []geom.Point{r.Min, {X: r.Max.X, Y: r.Min.Y}, r.Max, {X: r.Min.X, Y: r.Max.Y}}
}

// polyOverlap is the area of the intersection of two convex polygons,
// both wound clockwise on the page (Sutherland–Hodgman), snapped.
func polyOverlap(p, q []geom.Point) float64 {
	out := p
	for i := range q {
		if len(out) == 0 {
			return 0
		}
		a, b := q[i], q[(i+1)%len(q)]
		side := func(r geom.Point) float64 {
			return float64((b.X-a.X)*(r.Y-a.Y)) - float64((b.Y-a.Y)*(r.X-a.X))
		}
		var next []geom.Point
		for j := range out {
			c, d := out[j], out[(j+1)%len(out)]
			sc, sd := side(c), side(d)
			if sc >= 0 {
				next = append(next, c)
			}
			if (sc >= 0) != (sd >= 0) {
				t := sc / (sc - sd)
				next = append(next, c.Add(d.Sub(c).Scale(t)))
			}
		}
		out = next
	}
	area := 0.0
	for i := range out {
		a, b := out[i], out[(i+1)%len(out)]
		area += float64(a.X*b.Y) - float64(b.X*a.Y)
	}
	return math.Round(math.Abs(area)/2*4096) / 4096
}

// offTurned is offArea for a name w×h about c turned by deg.
func offTurned(a, home *scene.Area, c geom.Point, w, h, deg float64) float64 {
	cover := turnedCover(home, c, w, h, deg, 6)
	if a.Kind != home.Kind {
		return cover
	}
	return 1 - cover
}

// turnedCover is the fraction of a w×h box about c, turned by deg, that
// lies on area a (even–odd), sampled on an n×n grid in its frame.
func turnedCover(a *scene.Area, c geom.Point, w, h, deg float64, n int) float64 {
	if len(a.Rings) == 0 {
		return 0
	}
	in := 0
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			q := geom.Pt(c.X-w/2+float64(w*(float64(i)+0.5))/float64(n), c.Y-h/2+float64(h*(float64(j)+0.5))/float64(n))
			if a.Contains(turn(q, c, deg)) {
				in++
			}
		}
	}
	return float64(in) / float64(n*n)
}

// alongArea offers the name of area a places that follow its home
// area from point at: walking along the feature both ways from at in
// steps of half the name's length, at each step the name centred
// across the feature and turned to its direction there (the principal
// axis of the outline within the name's length; straight where that
// is level).
func (sv *solver) alongArea(home *scene.Area, at geom.Point, w, h, fs float64) []cand {
	var pts []geom.Point
	for _, ring := range home.Rings {
		for i, p := range ring {
			pts = append(pts, p)
			// long edges are sampled, so a band of few points still
			// shows its direction
			q := ring[(i+1)%len(ring)]
			if d := p.Dist(q); d > fs {
				k := int(math.Ceil(d / fs))
				for s := 1; s < k; s++ {
					pts = append(pts, p.Add(q.Sub(p).Scale(float64(s)/float64(k))))
				}
			}
		}
	}
	axis := func(c geom.Point) (float64, bool) {
		var near []geom.Point
		for _, p := range pts {
			if p.Dist(c) <= w {
				near = append(near, p)
			}
		}
		if len(near) < 3 {
			return 0, false
		}
		var mx, my float64
		for _, p := range near {
			mx += p.X
			my += p.Y
		}
		mx /= float64(len(near))
		my /= float64(len(near))
		var sxx, sxy, syy float64
		for _, p := range near {
			dx, dy := p.X-mx, p.Y-my
			sxx += float64(dx * dx)
			sxy += float64(dx * dy)
			syy += float64(dy * dy)
		}
		// the principal axis: half the angle of (sxx-syy, 2sxy)
		half := math.Atan2(float64(2*sxy), sxx-syy) / 2
		return AlongAngle(geom.Pt(math.Cos(half), math.Sin(half)))
	}
	var out []cand
	place := func(p geom.Point, k int) (geom.Point, float64, bool) {
		deg, ok := axis(p)
		if !ok {
			return p, 0, false
		}
		s, c := sincos(deg)
		cc, ok := acrossCentre(home, p, geom.Pt(-s, c), 2*fs, fs/8)
		if !ok {
			return p, deg, false
		}
		cc = SnapPt(cc)
		cd := cand{box: turnedBounds(cc, w, h, deg), dir: scene.C, angle: deg}
		if cd.box.DistToPoint(at) > AreaReachEm*fs {
			return cc, deg, false // beyond the reach of onArea's places
		}
		// centred across its feature the name is on it: it pays for
		// being turned and for the steps from the anchor
		cd.static = sv.w.Preference*(1+alongTurnCost*math.Abs(deg)/10) + float64(k)*0.25*sv.w.Preference
		out = append(out, cd)
		return cc, deg, true
	}
	start, deg0, ok := place(at, 0)
	if !ok {
		return out
	}
	for _, sgn := range []float64{1, -1} {
		p, deg := start, deg0
		for k := 1; k <= alongSteps; k++ {
			s, c := sincos(deg)
			q := p.Add(geom.Pt(c, s).Scale(sgn * w / 2))
			np, nd, ok := place(q, k)
			if !ok {
				break
			}
			p, deg = np, nd
		}
	}
	return out
}

// alongSteps is how many steps of half a name's length a name walks
// along its feature each way from its anchor.
const alongSteps = 4

// acrossCentre finds the middle of area a across point p, along
// direction n, within reach: the middle of the run of points on the
// area nearest to p, sampled every step.
func acrossCentre(a *scene.Area, p, n geom.Point, reach, step float64) (geom.Point, bool) {
	k := int(math.Ceil(reach / step))
	bestLo, bestHi, bestD := 0, 0, math.Inf(1)
	lo := math.MaxInt
	for i := -k; i <= k+1; i++ {
		in := i <= k && a.Contains(p.Add(n.Scale(float64(i)*step)))
		switch {
		case in && lo == math.MaxInt:
			lo = i
		case !in && lo != math.MaxInt:
			hi := i - 1
			d := 0.0
			if lo > 0 {
				d = float64(lo)
			} else if hi < 0 {
				d = float64(-hi)
			}
			if d < bestD-1e-9 {
				bestLo, bestHi, bestD = lo, hi, d
			}
			lo = math.MaxInt
		}
	}
	if math.IsInf(bestD, 1) {
		return geom.Point{}, false
	}
	return p.Add(n.Scale(float64(bestLo+bestHi) / 2 * step)), true
}

// alongEdge offers an edge's name places set along its route at the
// points ts of its length, on both sides, the text turned to the
// route's direction there (label.along = 2).
func (sv *solver) alongEdge(p geom.Polyline, w, h float64, ts []float64) []cand {
	var out []cand
	span := 0.5 * w / math.Max(p.Length(), 1) // half the name's length, as a share of the edge's
	for rank, t := range ts {
		pt, _ := p.At(t)
		// the direction of the stretch the name lies along, not the
		// tangent at its middle: a curving edge bends under a long name
		a, _ := p.At(t - span)
		b, _ := p.At(t + span)
		deg, ok := AlongAngle(b.Sub(a))
		if !ok || deg == 0 {
			continue // the straight places are offered already
		}
		s, c := sincos(deg)
		nrm := geom.Pt(-s, c)
		for side, sgn := range []float64{1, -1} {
			// off the stretch by the gap, and by how far the curve
			// strays from its chord under the name
			bow := math.Max(geom.SegmentDist(a, b, pt), 0)
			cc := SnapPt(pt.Add(nrm.Scale(sgn * (sv.gap + h/2 + bow))))
			out = append(out, cand{box: turnedBounds(cc, w, h, deg), dir: dirOf(pt, cc), angle: deg,
				static: (float64(rank) + 0.25*float64(side)) * sv.w.Preference})
		}
	}
	return out
}

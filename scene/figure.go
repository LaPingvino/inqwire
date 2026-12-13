package scene

import "github.com/LaPingvino/inqwire/geom"

// Figures. A drawing may hold panels beside its main drawing: smaller
// drawings of their own (a part of a map enlarged, the sectors of a
// zone, a second view of a diagram) laid out on one sheet with it, in
// one size class and at one type size. The main drawing is the scene
// itself, in its own canvas; each panel is a scene of its own, drawn in
// its own canvas and placed in a box of the figure. A figure is fitted
// as one: its type is the smallest any of its drawings needs, so a
// panel never prints its names larger than the main drawing's, and the
// type floor (TypeFloor) is met by all of them.

// Figure is a scene's panels and the sheet that holds them with it.
type Figure struct {
	// Canvas is the whole figure in the main drawing's canvas points:
	// the main canvas and every panel's slot (its box and caption).
	Canvas geom.Rect
	Panels []*Panel
}

// Panel is one drawing of a figure besides the main one.
type Panel struct {
	ID    string
	Title string // its caption; "" none
	// Box is where the panel's drawing goes, in the main drawing's
	// canvas points: the panel's View is mapped onto it, kept in
	// proportion (Scale maps one onto the other).
	Box geom.Rect
	// Caption is the caption's box, over Box (empty: none drawn).
	Caption geom.Rect
	// Scene is the panel's drawing, in its own canvas points.
	Scene *Scene
	// Inside says the panel is drawn over the main drawing's canvas, in
	// a free part of it (else beside it, in a slot of its own); the
	// main drawing kept its names and legend clear of Box (KeepOut).
	Inside bool
	// Of is the area or group the panel enlarges (an inset), "" none;
	// Outline is the box round it on the main drawing and Leader the
	// line from Outline to Box that says which part the panel shows
	// (empty: not linked so).
	Of      string
	Outline geom.Rect
	Leader  geom.Polyline
}

// Scale is how many main-canvas points a point of the panel's canvas
// takes in its box (1 when the panel is drawn at its box's size).
func (p *Panel) Scale() float64 {
	v := p.Scene.View()
	if v.W() <= 0 || v.H() <= 0 {
		return 1
	}
	k := p.Box.W() / v.W()
	if h := p.Box.H() / v.H(); h < k {
		k = h
	}
	return k
}

// Panel is the scene's panel with that ID, nil none.
func (s *Scene) Panel(id string) *Panel {
	if s.Figure == nil {
		return nil
	}
	for _, p := range s.Figure.Panels {
		if p.ID == id {
			return p
		}
	}
	return nil
}

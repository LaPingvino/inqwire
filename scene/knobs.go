package scene

import (
	"fmt"
	"sort"
)

// Style properties. Every choice of layout, labelling and checking that
// a house style may want to set (how large pocket type is, what a
// leader line costs, when a legend goes into columns, when a crowded
// centre is enlarged) is a named property with a default, read in one
// place: Scene.Knob. A style layer sets them in Scene.Knobs; a property
// not set there has its default. The names are those a style sheet
// would use: a layer, a dot, a dashed name.
type Property struct {
	Name    string
	Default float64
	Doc     string
}

// Property names, by the layer that reads them.
const (
	// scene: size classes (ClassSpec), per class.
	KnobSizeFont     = "size.%s.font"
	KnobSizeMinFont  = "size.%s.min-font"
	KnobSizeMaxFont  = "size.%s.max-font"
	KnobSizeMaxWidth = "size.%s.max-width"

	// label: the ladder for a name with no room.
	KnobLeaders        = "label.leaders"
	KnobLeaderCost     = "label.leader-cost"
	KnobReach          = "label.reach"
	KnobDropMinorCost  = "label.drop-minor-cost"
	KnobDropNormalCost = "label.drop-normal-cost"
	// label: group titles step aside from edges running through them.
	KnobTitleDodge = "label.title-dodge"
	// label: names turned along the feature they name.
	KnobAlong = "label.along"
	// label: legend columns.
	KnobLegendColumnsMin   = "legend.columns-min"
	KnobLegendColumnsMax   = "legend.columns-max"
	KnobLegendTallShare    = "legend.tall-share"
	KnobLegendColumnsShare = "legend.columns-share"
	// legend.columns-share-crowded: the share a legend may take when
	// at columns-share it covers stations wherever it goes.
	KnobLegendColumnsShareCrowded = "legend.columns-share-crowded"
	// legend.band: a legend that covers something wherever it goes on a
	// canvas whose height is free gets a band of its own.
	KnobLegendBand = "legend.band"

	// maplang: the automatic enlargement of a crowded centre.
	KnobExpandAuto        = "expand.auto"
	KnobExpandAutoRadius  = "expand.auto-radius"
	KnobExpandAutoShare   = "expand.auto-share"
	KnobExpandAutoDensity = "expand.auto-density"
	// check: the centre metrics (check.CentreOf).
	KnobCentreReach = "centre.reach"
	// fitting (see Fit): the floor, what may give, by how much.
	KnobMinType          = "fit.min-type"
	KnobLabelsImportance = "fit.labels-importance"
	KnobDetailImportance = "fit.detail-importance"
	KnobSpacing          = "fit.spacing"
	KnobTypeStep         = "fit.type-step"
	// fitting: limits on growing, the printed margin, the height a
	// target without one is judged by, reflowing a diagram.
	KnobGrow       = "fit.grow"
	KnobMaxType    = "fit.max-type"
	KnobMargin     = "fit.margin"
	KnobTallAspect = "fit.tall-aspect"
	KnobReflow     = "fit.reflow"
	KnobShrink     = "fit.shrink"
	KnobAspect     = "fit.aspect"
	KnobPolyline   = "fit.polyline"

	// graph transforms (graph.go): what a dense graph leaves out or
	// draws otherwise so that it reads.
	KnobReduce = "graph.reduce"
	KnobHub    = "graph.hub"

	// maplang: input checks.
	KnobFarOutFactor = "check.far-out-factor"
	KnobFarOutKm     = "check.far-out-km"
)

// Properties are all style properties with their defaults.
var Properties = func() []Property {
	ps := []Property{
		{KnobLeaders, 1, "1: a name with no room beside its node may go further out with a leader line; 0: never"},
		{KnobLeaderCost, 30, "what a leader line costs a name, against the solver's other weights"},
		{KnobReach, 2.4, "the furthest a name beside its node goes without a leader line, in its own font sizes from the node's edge (the solver's outermost ring; capped at 2.4, check's label_far)"},
		{KnobDropMinorCost, 18, "what leaving out a minor name costs"},
		{KnobDropNormalCost, 28, "what leaving out a normal name costs (only on a drawing with a target size)"},
		{KnobTitleDodge, 1, "1: a group's title moves to the left or right of its band when edges run through it centred; 0: always centred"},
		{KnobAlong, 1, "0: every name horizontal; 1: an area's name (a river) that finds no straight place on its own area within reach is turned to follow it; 2: also every edge's name is set along its edge (label-rule = \"along\")"},
		{KnobLegendColumnsMin, 6, "the fewest legend entries that may go into columns"},
		{KnobLegendColumnsMax, 3, "the most legend columns"},
		{KnobLegendTallShare, 0.3, "a legend whose rows take more of the canvas height than this goes into columns"},
		{KnobLegendColumnsShare, 0.6, "the most of the canvas width legend columns may take"},
		{KnobLegendColumnsShareCrowded, 1, "the most of the canvas width legend columns may take when at legend.columns-share the legend covers stations wherever it goes"},
		{KnobLegendBand, 1, "1: on a canvas fitted to a width with its height free, a legend that covers a station, hub or line wherever it goes along the edge gets a band of its own below the map (above for a north corner), the canvas growing by its height; 0: it stays on the map"},
		{KnobExpandAuto, 1, "1: a schematic map without expand whose stations crowd round one place gets that place enlarged when that leaves fewer problems; 0: never"},
		{KnobExpandAutoRadius, 1.0 / 8, "the crowded place's radius, as a share of the stations' extent"},
		{KnobExpandAutoShare, 0.2, "the least share of all stations the crowded place must hold"},
		{KnobExpandAutoDensity, 3, "how many times denser than the map's average the crowded place must be"},
		{KnobCentreReach, 1.5, "the centre the centre metrics measure (check.CentreOf, the centre-* assertions): the stations within this many times the enlarged centre's radius of its middle, so that the names just outside it, which crowd against it, count too"},
		{KnobMinType, 0, "the type size floor in points (min-type); 0: the size class's min-font. A hard floor: below it nothing shrinks"},
		{KnobLabelsImportance, float64(Normal), "minor-labels lets names up to this importance be left out (-1 minor, 0 normal; major and key never)"},
		{KnobDetailImportance, float64(Minor), "detail takes the names of stops up to this importance wholesale"},
		{KnobSpacing, 0.6, "spacing shrinks the room around names and the margin to this share"},
		{KnobTypeStep, 0.5, "type shrinks by this many points a step"},
		{KnobGrow, 0, "the most a diagram scaled into its target may grow past its own size (1: never larger than its source says); 0: no limit"},
		{KnobMaxType, 0, "the largest the ordinary type may print, in points; 0: the size class's max-font. A diagram scaled into its target grows no further; a map's type is no larger"},
		{KnobMargin, 4, "the white margin round a drawing whose canvas is not fixed (a DOT diagram), as printed, in points; it is counted inside the target, and 0 is none. A map prints its canvas, its own margin inside it"},
		{KnobTallAspect, 1.4142, "when a DOT diagram drawn for a target with a width and no height is reflowed, its layouts are compared as if the target were this many times as tall as wide, so a long strip does not win by its width alone (it still prints at any height); 0: by the width alone"},
		{KnobPolyline, 2, "a DOT diagram with at least this many edges per node whose type prints under the class's size, and whose source names no splines, draws its edges as straight segments (Graphviz splines=polyline) where curves tangle; 0: never"},
		{KnobReflow, 1, "1: a DOT diagram drawn for a target whose layout as written prints its type under the class's size may be laid out again (another rank direction, wide ranks staggered, tighter spacing) when that prints it larger; 0: as written"},
		{KnobShrink, 0, "the least share of its size class's type the type may shrink to (shrink = \"70%\" is 0.7), a floor beside min-type (the higher holds); 0: none"},
		{KnobAspect, 0, "1: a drawing keeps its own proportions in its frame (a map's canvas fits inside the target box, a DOT diagram is not reflowed); 0: it may take the frame's"},
		{KnobReduce, ReduceNeeded, "0: every edge is drawn; 1: a directed diagram drawn for a target whose type, laid out every other way, still prints under the size class's size leaves out the edges a longer path implies (transitive reduction; edges with a name, a port, a line or a look of their own stay), when that prints it larger; 2: always (reduce = \"always\"; reduce=true on the graph). The edges left out are noted (edges_omitted)"},
		{KnobHub, 0, "a node of a directed diagram that at least this share of its nodes point to (and at least 6) is a hub: the edges into it are left out and its name says how many (\"N more edges in\"), as for a base library every package uses; an edge that is its tail's only one stays. Noted (edges_omitted); 0: no hubs"},
		{KnobFarOutFactor, 8, "a station further from the others' median than this many times their median distance is station_far_out"},
		{KnobFarOutKm, 5, "and further than this many kilometres"},
	}
	for _, k := range Classes {
		c := string(k.Class)
		ps = append(ps,
			Property{fmt.Sprintf(KnobSizeFont, c), k.Spec.Font, "ordinary label size at size class " + c + ", in printed points"},
			Property{fmt.Sprintf(KnobSizeMinFont, c), k.Spec.MinFont, "smallest printed text that reads at size class " + c},
			Property{fmt.Sprintf(KnobSizeMaxFont, c), k.Spec.MaxFont, "largest the ordinary type grows to at size class " + c + " when a drawing is scaled into a target larger than it needs (0: no limit)"},
			Property{fmt.Sprintf(KnobSizeMaxWidth, c), k.Spec.MaxWidth, "widest target that counts as size class " + c + " (0: no limit)"})
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Name < ps[j].Name })
	return ps
}()

// Knob is the value of style property name: the scene's own when set
// (source and host), else the style sheet's, else the default. An unknown name is a programming error and panics.
func (s *Scene) Knob(name string) float64 {
	if s != nil {
		if v, ok := s.Knobs[name]; ok {
			return v
		}
		if v, ok := s.SheetKnobs[name]; ok {
			return v
		}
	}
	for _, p := range Properties {
		if p.Name == name {
			return p.Default
		}
	}
	panic("scene: unknown style property " + name)
}

// KnobOn reports whether a 1/0 style property is on.
func (s *Scene) KnobOn(name string) bool { return s.Knob(name) != 0 }

// ClassSpec is size class c's spec as this scene's style properties
// set it; ok is false for an unknown class.
func (s *Scene) ClassSpec(c SizeClass) (ClassSpec, bool) {
	if _, ok := c.Spec(); !ok {
		return ClassSpec{}, false
	}
	n := string(c)
	return ClassSpec{
		Font:     s.Knob(fmt.Sprintf(KnobSizeFont, n)),
		MinFont:  s.Knob(fmt.Sprintf(KnobSizeMinFont, n)),
		MaxFont:  s.Knob(fmt.Sprintf(KnobSizeMaxFont, n)),
		MaxWidth: s.Knob(fmt.Sprintf(KnobSizeMaxWidth, n)),
	}, true
}

// ResolveTarget is t.Resolve with the class specs this scene's style
// properties set: the class from the width by their max widths, the
// spec of the class, its Font no larger than MaxType.
func (s *Scene) ResolveTarget(t Target) (Target, ClassSpec) {
	if t.Class == "" {
		t.Class = Poster
		for _, k := range Classes {
			sp, _ := s.ClassSpec(k.Class)
			if sp.MaxWidth > 0 && t.Width <= sp.MaxWidth+1e-9 {
				t.Class = k.Class
				break
			}
		}
	}
	spec, ok := s.ClassSpec(t.Class)
	if !ok {
		t.Class = Page
		spec, _ = s.ClassSpec(Page)
	}
	if t.Width <= 0 {
		t.Width = spec.MaxWidth
		if t.Width <= 0 {
			t.Width = 1400
		}
	}
	if mt := s.MaxType(spec); mt > 0 && spec.Font > mt {
		spec.Font = mt
	}
	return t, spec
}

// CheckKnobs reports a name in k that is no style property.
func CheckKnobs(k map[string]float64) error {
	names := make([]string, 0, len(k))
	for n := range k {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		known := false
		for _, p := range Properties {
			known = known || p.Name == n
		}
		if !known {
			return fmt.Errorf("unknown style property %q (scene.Properties lists them)", n)
		}
	}
	return nil
}

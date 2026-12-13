package scene

// Routing says who draws a diagram's edges once a layout has placed its
// nodes, and in what shape. A layout engine (Graphviz) orders the ranks
// and places the nodes; InqWire may own the routes (package route).
type Routing struct {
	// Router: RouterEngine keeps the layout engine's routes; RouterOwn
	// routes every edge with InqWire's router; RouterRepair, the
	// default (""), keeps the engine's routes and reroutes only those
	// that run through a node or a group's title.
	Router string
	// Shape is the shape of InqWire's routes: RouteSpline (straight
	// runs with rounded corners, as curves), RoutePolyline (straight
	// segments) or RouteOrthogonal (horizontal and vertical runs); ""
	// is RouteSpline.
	Shape string
	// Bundle lets edges with a common source or target share one port
	// and a trunk, splitting as late as they can.
	Bundle bool
}

// Routers and route shapes.
const (
	RouterEngine    = "graphviz"
	RouterOwn       = "inqwire"
	RouterRepair    = "repair"
	RouteSpline     = "spline"
	RoutePolyline   = "polyline"
	RouteOrthogonal = "orthogonal"
)

// Effective is the router in use: Router, or RouterRepair when unset.
func (r Routing) Effective() string {
	if r.Router == "" {
		return RouterRepair
	}
	return r.Router
}

// Own reports whether InqWire routes some edges.
func (r Routing) Own() bool { return r.Effective() != RouterEngine }

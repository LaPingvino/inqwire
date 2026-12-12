package maplang_test

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
)

// Stability probes: a station is added where the map has room, far
// from every label, and nothing else may move. A label solver that
// lets an addition ripple across the map makes a map nobody can edit:
// a guide author adds two ferry piers on one shore and a name on the
// other shore jumps (docs/DESIGN.md, "Stable under additions").
const (
	// probeClearEm is how far, in font sizes, the probe station must
	// lie from every label, station, line and the legend already
	// drawn: beyond the reach of its own name's candidates
	// (label.RingsEm and the name's width), so that its name cannot
	// touch any other.
	probeClearEm = 8.0
	// probeRoomEm is the room, in font sizes, a probe station needs in
	// the solver's test: enough for its name beside it; probeFarEm is
	// how far, in font sizes, a label must be from the probe to be
	// held to probeMoveMax (nearer ones may make way for its name);
	// probeSpots is how many places are probed per map.
	probeRoomEm = 3.0
	probeFarEm  = 6.0
	probeSpots  = 6
	// probeMoveMax is how far, in points, a label may move when the
	// probe is added: rounding, nothing a reader would see.
	probeMoveMax = 0.5
	// probeTries is how many places are tried for the probe, and
	// probeAims how many times each is aimed at.
	probeTries = 3
	probeAims  = 3
)

func setMaps(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/maps/*.toml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no maps (%v)", err)
	}
	return files
}

// The label solver alone: every map of the set, laid out, gets a
// station with a name in one roomy place after another, and is
// labelled again each time. No label far from the station may move: a
// label near it may make way, but the rest of the map stays as it was.
func TestLabelsStableUnderAddition(t *testing.T) {
	for _, f := range setMaps(t) {
		t.Run(strings.TrimSuffix(filepath.Base(f), ".toml"), func(t *testing.T) {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			d, err := maplang.Draw(src, maplang.Options{})
			if err != nil {
				t.Fatal(err)
			}
			s := d.Scene
			fs := fontSize(s)
			spots := roomySpots(s, probeRoomEm*fs)
			if len(spots) == 0 {
				t.Skipf("no room %.0f font sizes clear of everything", probeRoomEm)
			}
			var like *scene.Node
			for _, n := range s.Nodes {
				if n.XLabel != nil && n.Positioned {
					like = n
					break
				}
			}
			if like == nil {
				t.Skip("no station with a name")
			}
			label.Solve(s, nil, label.Options{})
			before := labelPlaces(s)
			nodes := s.Nodes
			for i, p := range spreadOut(spots, probeSpots, probeFarEm*fs) {
				probe := *like
				probe.ID, probe.Pos, probe.Geo, probe.Label = fmt.Sprintf("zz-probe-%d", i), p, nil, nil
				probe.XLabel = &scene.Label{Text: "Probe"}
				s.Nodes = append(nodes[:len(nodes):len(nodes)], &probe)
				label.Solve(s, nil, label.Options{})
				for k, b := range labelPlaces(s) {
					a, ok := before[k]
					if !ok || a.DistToPoint(p) < probeFarEm*fs {
						continue
					}
					if m := a.Center().Dist(b.Center()); m > probeMoveMax {
						t.Errorf("%s moved %.1f pt when a station was added at (%.0f, %.0f), %.0f pt away", k, m, p.X, p.Y, a.DistToPoint(p))
					}
				}
			}
			s.Nodes = nodes
		})
	}
}

// spreadOut takes up to n of the spots, each at least d from those
// taken before it, in order.
func spreadOut(spots []geom.Point, n int, d float64) []geom.Point {
	var out []geom.Point
	for _, p := range spots {
		ok := true
		for _, q := range out {
			if p.Dist(q) < d {
				ok = false
				break
			}
		}
		if ok {
			out = append(out, p)
			if len(out) == n {
				break
			}
		}
	}
	return out
}

// The whole pipeline, on the maps that follow geography: a station
// added by its position, inside the map and far from everything, moves
// no other station and no label. (The schematic layout is a search
// over the whole map: a station added anywhere may change its outcome,
// docs/DESIGN.md, "Stable under additions".)
func TestGeographicStableUnderAddition(t *testing.T) {
	for _, f := range setMaps(t) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		m, err := maplang.Read(src)
		if err != nil {
			t.Fatal(err)
		}
		if m.Layout.Schematic {
			continue
		}
		t.Run(strings.TrimSuffix(filepath.Base(f), ".toml"), func(t *testing.T) { probeGeographic(t, src) })
	}
}

func fontSize(s *scene.Scene) float64 {
	if fs := s.Default.FontSize; fs > 0 {
		return fs
	}
	return 10
}

// probeGeographic adds a station to src where the drawing has room, far
// from everything, and checks that nothing moved.
func probeGeographic(t *testing.T, src []byte) {
	t.Helper()
	base, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	clear := probeClearEm * fontSize(base.Scene)
	// Inside the stations' bounds as drawn: a station beyond them
	// rightly changes the map's scale.
	inner := stationBounds(base.Scene)
	places := probePlaces(base.Scene, clear)
	if len(places) == 0 {
		t.Skipf("no room %.0f font sizes clear of everything", probeClearEm)
	}
	for _, pl := range places {
		// Aimed by the affine fit of the nearest stations; where it
		// lands is not quite where it was aimed (the enlarged centre):
		// aim again by the miss, a few times.
		g := pl.g
		for aim := 0; aim < probeAims; aim++ {
			at := fmt.Sprintf("at = [%.6f, %.6f]", g.Lon, g.Lat)
			probed := fmt.Sprintf("%s\n\n[station.zz-probe]\nname = \"Probe\"\n%s\n", src, at)
			d, err := maplang.Draw([]byte(probed), maplang.Options{})
			if err != nil {
				t.Fatal(err)
			}
			n := d.Scene.Node("zz-probe")
			if n == nil || !n.Positioned {
				break
			}
			if room(base.Scene, n.Pos, "") < clear || !inner.Contains(n.Pos) {
				landed, ok := toGeo(pl.nodes, n.Pos)
				if !ok {
					break
				}
				g.Lon += pl.g.Lon - landed.Lon
				g.Lat += pl.g.Lat - landed.Lat
				continue
			}
			for _, m := range base.Scene.Nodes {
				// Not by a hair: a hundredth of a point is enough to move
				// a name elsewhere (a sampled cover flips).
				if o := d.Scene.Node(m.ID); o != nil && m.Positioned && o.Pos.Dist(m.Pos) > 1e-6 {
					t.Errorf("station %s moved %.3g pt when a station was added (%s)", m.ID, o.Pos.Dist(m.Pos), at)
				}
			}
			before := labelPlaces(base.Scene)
			for k, b := range labelPlaces(d.Scene) {
				if a0, ok := before[k]; ok {
					if m := a0.Center().Dist(b.Center()); m > probeMoveMax {
						t.Errorf("%s moved %.1f pt when a station was added (%s), %.0f pt from everything", k, m, at, room(base.Scene, n.Pos, ""))
					}
				}
			}
			return
		}
	}
	t.Skipf("no place found %.0f font sizes clear of everything", probeClearEm)
}

type probePlace struct {
	g     scene.GeoPos  // aimed at
	nodes []*scene.Node // the stations with a geographic position
}

// probePlaces are the roomiest points of the drawing at least clear
// from everything and inside the stations' geographic bounds, the
// roomiest first, each as the affine fit of the nearest stations takes
// it back to geography.
func probePlaces(s *scene.Scene, clear float64) []probePlace {
	var geo []*scene.Node
	var lo, hi scene.GeoPos
	for _, n := range s.Nodes {
		if n.Geo == nil || !n.Positioned {
			continue
		}
		if len(geo) == 0 {
			lo, hi = *n.Geo, *n.Geo
		}
		geo = append(geo, n)
		lo.Lat, lo.Lon = math.Min(lo.Lat, n.Geo.Lat), math.Min(lo.Lon, n.Geo.Lon)
		hi.Lat, hi.Lon = math.Max(hi.Lat, n.Geo.Lat), math.Max(hi.Lon, n.Geo.Lon)
	}

	spots := roomySpots(s, clear)
	var out []probePlace
	if len(geo) < 3 {
		return nil
	}
	for _, sp := range spots {
		g, ok := toGeo(geo, sp)
		if !ok || g.Lat <= lo.Lat || g.Lat >= hi.Lat || g.Lon <= lo.Lon || g.Lon >= hi.Lon {
			continue
		}
		out = append(out, probePlace{g, geo})
		if len(out) == probeTries {
			break
		}
	}
	return out
}

// roomySpots are the points inside the stations' bounds at least clear
// from everything drawn, the roomiest first.
func roomySpots(s *scene.Scene, clear float64) []geom.Point {
	type spot struct {
		p    geom.Point
		room float64
	}
	var spots []spot
	c := stationBounds(s)
	step := clear / 4
	for y := c.Min.Y + step; y < c.Max.Y; y += step {
		for x := c.Min.X + step; x < c.Max.X; x += step {
			p := geom.Pt(x, y)
			if r := room(s, p, ""); r >= clear {
				spots = append(spots, spot{p, r})
			}
		}
	}
	sort.SliceStable(spots, func(i, j int) bool { return spots[i].room > spots[j].room+1e-9 })
	out := make([]geom.Point, len(spots))
	for i, sp := range spots {
		out[i] = sp.p
	}
	return out
}

func stationBounds(s *scene.Scene) geom.Rect {
	var c geom.Rect
	for _, n := range s.Nodes {
		if n.Positioned {
			c = c.Union(geom.Rect{Min: n.Pos, Max: n.Pos})
		}
	}
	return c
}

// toGeo takes a drawing position back to geography: the least-squares
// affine map of the six stations nearest to it.
func toGeo(nodes []*scene.Node, p geom.Point) (scene.GeoPos, bool) {
	ns := append([]*scene.Node(nil), nodes...)
	sort.SliceStable(ns, func(i, j int) bool { return ns[i].Pos.Dist(p) < ns[j].Pos.Dist(p)-1e-9 })
	if len(ns) > 6 {
		ns = ns[:6]
	}
	// Normal equations for [x y 1]·w = lon (and lat).
	var m [3][3]float64
	var bl, bt [3]float64
	for _, n := range ns {
		v := [3]float64{n.Pos.X - p.X, n.Pos.Y - p.Y, 1}
		for i := 0; i < 3; i++ {
			for j := 0; j < 3; j++ {
				m[i][j] += v[i] * v[j]
			}
			bl[i] += v[i] * n.Geo.Lon
			bt[i] += v[i] * n.Geo.Lat
		}
	}
	wl, ok1 := solve3(m, bl)
	wt, ok2 := solve3(m, bt)
	// At p itself the offsets are 0: the position is the constant term.
	return scene.GeoPos{Lon: wl[2], Lat: wt[2]}, ok1 && ok2
}

// solve3 solves m·x = b by Cramer's rule.
func solve3(m [3][3]float64, b [3]float64) ([3]float64, bool) {
	det := func(a [3][3]float64) float64 {
		return a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	}
	d := det(m)
	var x [3]float64
	if math.Abs(d) < 1e-12 {
		return x, false
	}
	for k := 0; k < 3; k++ {
		a := m
		for i := 0; i < 3; i++ {
			a[i][k] = b[i]
		}
		x[k] = det(a) / d
	}
	return x, true
}

// room is how far p lies from the nearest placed label, station, line
// or the legend of s, leaving out the node skip and its name.
func room(s *scene.Scene, p geom.Point, skip string) float64 {
	best := math.Inf(1)
	if !s.Legend.Box.Empty() {
		best = s.Legend.Box.DistToPoint(p)
	}
	for _, r := range s.Labels() {
		if r.Label.Placed && (r.Node == nil || r.Node.ID != skip) {
			best = math.Min(best, r.Label.Box.DistToPoint(p))
		}
	}
	for _, n := range s.Nodes {
		if n.Positioned && n.ID != skip {
			best = math.Min(best, n.Pos.Dist(p))
		}
	}
	for _, e := range s.Edges {
		path := s.EdgePath(e)
		for i := 1; i < len(path); i++ {
			best = math.Min(best, segDist(p, path[i-1], path[i]))
		}
	}
	return best
}

func segDist(p, a, b geom.Point) float64 {
	d := b.Sub(a)
	l2 := d.X*d.X + d.Y*d.Y
	if l2 < 1e-12 {
		return p.Dist(a)
	}
	t := math.Max(0, math.Min(1, ((p.X-a.X)*d.X+(p.Y-a.Y)*d.Y)/l2))
	return p.Dist(a.Add(d.Scale(t)))
}

// labelPlaces are the placed movable labels by owner and name.
func labelPlaces(s *scene.Scene) map[string]geom.Rect {
	out := map[string]geom.Rect{}
	for _, r := range s.Labels() {
		if r.Kind.Movable() && r.Label.Placed {
			out[r.Owner()+" "+r.Name()] = r.Label.Box
		}
	}
	return out
}

// Every feature named by a point lies wholly on its feature, on every
// map of the set: off the water for land, on it for water. Except where
// the feature is drawn narrower than its name is high: a river two
// points wide holds no straight name (names along a curve would); there
// the name must still not lie mostly off it.
func TestFeatureNamesOnTheirFeatures(t *testing.T) {
	narrow := map[string]bool{"prague-metro.toml Vltava": true}
	for _, f := range setMaps(t) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := maplang.Draw(src, maplang.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, a := range d.Scene.Areas {
			if a.Anchor == nil {
				continue
			}
			max := 0.0
			if narrow[filepath.Base(f)+" "+a.Name] {
				max = 0.5
			}
			if off, ok := label.OffArea(d.Scene, a); ok && off > max {
				t.Errorf("%s: the name of %s lies %.0f%% off it", filepath.Base(f), a.Name, off*100)
			}
		}
	}
}

// Muĉjo's report (testdata/maps/lisbon-suburban-ferries.toml): adding
// the Seixal and Montijo ferries pushed the Barreiro peninsula's name
// onto the water until he moved the feature's point south. With the
// point where it was, every feature's name stays wholly on its feature
// and every assertion holds.
func TestFerriesKeepThePeninsula(t *testing.T) {
	src, err := os.ReadFile("testdata/maps/lisbon-suburban-ferries.toml")
	if err != nil {
		t.Fatal(err)
	}
	moved, was := "at = [-9.060, 38.632]", "at = [-9.068, 38.648]"
	if !strings.Contains(string(src), moved) {
		t.Fatalf("the fixture lacks %q", moved)
	}
	d, err := maplang.Draw([]byte(strings.Replace(string(src), moved, was, 1)), maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Problems {
		if p.Severity == check.Error {
			t.Errorf("%s", p)
		}
	}
	for _, a := range d.Scene.Areas {
		if off, ok := label.OffArea(d.Scene, a); ok && off > 0 {
			t.Errorf("the name of %s lies %.0f%% off it", a.Name, off*100)
		}
	}
}

// A name away from its own place says, in the problem about it, what
// took that place.
func TestProblemsSayWhatTookThePlace(t *testing.T) {
	src, err := os.ReadFile("testdata/maps/lisbon-suburban-ferries.toml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range d.Problems {
		if p.Code == check.CodeWaterOverLabel && p.Subject == "Algés pier" {
			if !strings.Contains(p.Message, "its preferred place is taken by label ") {
				t.Errorf("does not say what took its place: %s", p)
			}
			return
		}
	}
	t.Error("no water_over_label for Algés pier")
}

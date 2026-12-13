// Command handmeasure measures a hand-drawn map's crowded centre with
// the same metrics InqWire holds its own drawings to (check.CentreOf),
// so that a hand map a user keeps can be a target in numbers:
//
//	go run ./internal/handmeasure -map maplang/testdata/maps/lisbon-suburban-ferries.toml hand.svg
//
// The SVG is read as a drawing of the map's stations: every text whose
// content is a station's name is that station's name, at the station
// mark (circle) nearest to it; its box is measured with InqWire's own
// measurer (text.Default) in the text's size and weight (in -family,
// by default the widest of the faces sans-serif commonly is), from its
// anchor and baseline. Other texts count as names too (they take
// room), polylines and lines are the lines. The centre is the map's
// own (maplang.Map.Core), its stations found by their geographic
// positions, so the hand map and InqWire's drawings measure the same
// stations. Only the numbers are printed; the drawing stays the user's.
package main

import (
	"bytes"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/text"
)

func main() {
	mapFile := flag.String("map", "", "the map (.toml) the hand drawing draws")
	family := flag.String("family", "sans-serif", "the family the drawing's text is measured in (a generic family: the widest of its usual faces)")
	flag.Parse()
	if *mapFile == "" || flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: handmeasure -map MAP.toml HAND.svg")
		os.Exit(2)
	}
	src, err := os.ReadFile(*mapFile)
	if err != nil {
		fail(err)
	}
	m, err := maplang.Read(src)
	if err != nil {
		fail(err)
	}
	b, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		fail(err)
	}
	s, matched, err := Scene(b, m, *family)
	if err != nil {
		fail(err)
	}
	fmt.Printf("stations matched by name: %d\n", matched)
	fmt.Printf("centre %s\n", check.CentreOf(s, check.Options{}))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "handmeasure:", err)
	os.Exit(1)
}

type mark struct {
	at geom.Point
	r  float64
}

type txt struct {
	x, y, size float64
	bold       bool
	anchor     string
	s          string
}

// Scene is the hand drawing as a laid-out, labelled scene in printed
// points, its station nodes carrying the map's IDs and geographic
// positions, and the map's centre (Scene.Core); matched is how many
// station names were found.
func Scene(svg []byte, m *maplang.Map, family string) (*scene.Scene, int, error) {
	var marks []mark
	var texts []txt
	var lines []geom.Polyline
	scale := 1.0
	dec := xml.NewDecoder(bytes.NewReader(svg))
	var cur *txt
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			a := attrs(t)
			if a["transform"] != "" {
				return nil, 0, fmt.Errorf("%s has a transform, which this reader does not follow", t.Name.Local)
			}
			switch t.Name.Local {
			case "svg":
				if vb := strings.Fields(strings.ReplaceAll(a["viewBox"], ",", " ")); len(vb) == 4 {
					if vbW, printed := num(vb[2]), num(a["width"]); vbW > 0 && printed > 0 {
						scale = printed / vbW
					}
				}
			case "circle":
				marks = append(marks, mark{geom.Pt(num(a["cx"]), num(a["cy"])), num(a["r"])})
			case "polyline", "polygon":
				if t.Name.Local == "polygon" {
					continue // areas
				}
				f := strings.Fields(strings.ReplaceAll(a["points"], ",", " "))
				var p geom.Polyline
				for i := 0; i+1 < len(f); i += 2 {
					p = append(p, geom.Pt(num(f[i]), num(f[i+1])))
				}
				lines = append(lines, p)
			case "line":
				lines = append(lines, geom.Polyline{geom.Pt(num(a["x1"]), num(a["y1"])), geom.Pt(num(a["x2"]), num(a["y2"]))})
			case "text":
				cur = &txt{x: num(a["x"]), y: num(a["y"]), size: num(a["font-size"]), bold: a["font-weight"] == "bold", anchor: a["text-anchor"]}
			}
		case xml.CharData:
			if cur != nil {
				cur.s += string(t)
			}
		case xml.EndElement:
			if t.Name.Local == "text" && cur != nil {
				cur.s = strings.TrimSpace(cur.s)
				if cur.s != "" && cur.size > 0 {
					texts = append(texts, *cur)
				}
				cur = nil
			}
		}
	}
	// Concentric circles are one mark (a ring and its dot): the largest.
	var ms []mark
	for _, k := range marks {
		dup := false
		for i := range ms {
			if ms[i].at.Dist(k.at) < 1 {
				ms[i].r, dup = math.Max(ms[i].r, k.r), true
			}
		}
		if !dup {
			ms = append(ms, k)
		}
	}
	byName := map[string]*scene.Node{}
	for _, n := range m.Scene.Nodes {
		if n.XLabel != nil && n.Geo != nil {
			if name := n.XLabel.Lines()[0]; name != "" && byName[name] == nil {
				byName[name] = n
			}
		}
	}
	s := scene.New("hand")
	s.Default = scene.Style{FontSize: 1}
	s.Knobs = m.Scene.Knobs
	used := map[int]bool{}
	matched := 0
	sizes := 0.0
	for i, t := range texts {
		f := text.Font{Family: family, Size: t.size * scale, Bold: t.bold}
		e := text.Default.Measure(t.s, f)
		x := t.x * scale
		switch t.anchor {
		case "middle":
			x -= e.Width / 2
		case "end":
			x -= e.Width
		}
		y := t.y * scale
		l := &scene.Label{Text: t.s, Placed: true, Ascent: e.Ascent,
			Size: geom.Pt(e.Width, e.Ascent+e.Descent),
			Box:  geom.Rect{Min: geom.Pt(x, y-e.Ascent), Max: geom.Pt(x+e.Width, y+e.Descent)}}
		n := &scene.Node{ID: fmt.Sprintf("text-%d", i), Shape: scene.Plain, Positioned: true, XLabel: l,
			Style: scene.Style{FontSize: f.Size, Bold: t.bold}}
		if st := byName[t.s]; st != nil {
			// the nearest unused station mark
			best, bestD := -1, math.Inf(1)
			for k, mk := range ms {
				if d := l.Box.DistToPoint(mk.at.Scale(scale)); !used[k] && d < bestD {
					best, bestD = k, d
				}
			}
			if best >= 0 && bestD < 4*f.Size {
				used[best] = true
				mk := ms[best]
				g := *st.Geo
				n.ID, n.Geo, n.Shape = st.ID, &g, scene.Circle
				n.Pos, n.Size = mk.at.Scale(scale), geom.Pt(2*mk.r*scale, 2*mk.r*scale)
				matched++
				sizes += f.Size
			}
		}
		if n.Geo == nil {
			n.Pos = l.Box.Center()
		}
		s.Nodes = append(s.Nodes, n)
	}
	if matched > 0 {
		s.Default.FontSize = sizes / float64(matched)
	}
	for i, p := range lines {
		var r geom.Bezier
		for k := range p {
			q := p[k].Scale(scale)
			if k == 0 {
				r = append(r, q)
				continue
			}
			a := r[len(r)-1]
			r = append(r, a, q, q)
		}
		if len(r) >= 4 {
			s.Edges = append(s.Edges, &scene.Edge{ID: fmt.Sprintf("line-%d", i), Route: r})
		}
	}
	s.Core = m.Core()
	return s, matched, nil
}

func attrs(t xml.StartElement) map[string]string {
	a := map[string]string{}
	for _, x := range t.Attr {
		a[x.Name.Local] = x.Value
	}
	return a
}

func num(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 64)
	return f
}

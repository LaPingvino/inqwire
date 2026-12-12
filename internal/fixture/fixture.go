// Package fixture builds scenes for tests: a crowded, map-like scene for
// the label solver and a small boxes-and-arrows diagram, both with fixed
// positions so no layout engine is involved.
package fixture

import (
	"fmt"
	"math"

	"github.com/LaPingvino/inqwire/geom"
	"github.com/LaPingvino/inqwire/scene"
)

// Crowded is a transit-map-like scene on a fixed 600×420 canvas: four
// lines that cross in a dense centre, a river along the bottom, a ferry
// across it and, on the far bank, a tight 3×3 knot of stations whose
// centre ("Cacilhas") has no room left for its label. Station labels are
// 10 pt; the legend sits in the south-west corner.
func Crowded() *scene.Scene {
	s := scene.New("crowded")
	s.Canvas = geom.R(0, 0, 600, 420)
	s.CanvasFixed = true
	s.Default = scene.Style{FontSize: 10}
	s.Legend = scene.Legend{Show: true, Title: "Lines", Corner: scene.SW}
	s.Styles["red"] = scene.Style{Stroke: "#d22", StrokeWidth: 3}
	s.Styles["blue"] = scene.Style{Stroke: "#25c", StrokeWidth: 3}
	s.Styles["green"] = scene.Style{Stroke: "#2a4", StrokeWidth: 3}
	s.Styles["yellow"] = scene.Style{Stroke: "#eb0", StrokeWidth: 3}
	s.Styles["ferry"] = scene.Style{Stroke: "#08a", StrokeWidth: 1.5, Dash: []float64{5, 3}}
	s.Styles["station"] = scene.Style{Fill: "white", Stroke: "black", StrokeWidth: 1.2}

	s.Areas = append(s.Areas, &scene.Area{ID: "tejo", Name: "Tejo", Kind: "water",
		Rings: []geom.Polygon{ring(
			-10, 318, 80, 306, 170, 314, 260, 300, 350, 306, 440, 296, 530, 304, 610, 298,
			610, 352, 520, 346, 430, 352, 340, 344, 250, 350, 160, 344, 70, 350, -10, 344,
		)}})

	station := func(id, name string, x, y float64) {
		if s.Node(id) != nil {
			return
		}
		s.Nodes = append(s.Nodes, &scene.Node{ID: id, Shape: scene.Circle, Class: "station",
			XLabel: &scene.Label{Text: name}, Pos: geom.Pt(x, y), Size: geom.Pt(7, 7), Positioned: true})
	}
	line := func(id, label string, stops []string) {
		s.Lines = append(s.Lines, &scene.Line{ID: id, Label: label, Class: id, Stops: stops})
		for i := 1; i < len(stops); i++ {
			s.Edges = append(s.Edges, &scene.Edge{ID: fmt.Sprintf("%s%d", id, i), From: stops[i-1], To: stops[i], Line: id})
		}
	}

	// Red: west–east across the middle.
	red := []string{"Belem", "Alcantara", "Santos", "CaisSodre", "Baixa", "Martim", "Anjos", "Arroios", "Alameda", "Olaias", "Chelas", "Oriente"}
	redNames := []string{"Belém", "Alcântara", "Santos", "Cais do Sodré", "Baixa-Chiado", "Martim Moniz", "Anjos", "Arroios", "Alameda", "Olaias", "Chelas", "Oriente"}
	for i, id := range red {
		station(id, redNames[i], 40+float64(i)*47, 200)
	}
	line("red", "Red line", red)

	// Blue: north–south through Baixa.
	blue := []string{"Odivelas", "Lumiar", "Campo", "Saldanha", "Rato", "Baixa", "Rossio", "Terreiro"}
	blueNames := []string{"Odivelas", "Lumiar", "Campo Grande", "Saldanha", "Rato", "", "Rossio", "Terreiro do Paço"}
	bx := 40 + 4*47.0
	for i, id := range blue {
		station(id, blueNames[i], bx, 40+float64(i)*32)
	}
	line("blue", "Blue line", blue)

	// Green: a diagonal from the north-west to the river.
	green := []string{"Pontinha", "Benfica", "Laranjeiras", "Marques", "Avenida", "Martim", "Rossio", "Santa", "Graca"}
	greenNames := []string{"Pontinha", "Benfica", "Laranjeiras", "Marquês de Pombal", "Avenida", "", "", "Santa Apolónia", "Graça"}
	for i, id := range green {
		x := 70 + float64(i)*38
		y := 60 + float64(i)*28
		switch id {
		case "Martim":
			x, y = 40+5*47, 200
		case "Rossio":
			x, y = bx, 232
		case "Avenida":
			x, y = 198, 178
		}
		station(id, greenNames[i], x, y)
	}
	line("green", "Green line", green)

	// Yellow: an arc around the centre, sharing Saldanha and Alameda.
	yellow := []string{"Rato", "Picoas", "Saldanha", "Areeiro", "Alameda", "Penha", "Graca"}
	for i, id := range yellow {
		a := math.Pi * (1.05 - float64(i)*0.16)
		station(id, map[string]string{"Picoas": "Picoas", "Areeiro": "Areeiro", "Penha": "Penha de França"}[id],
			300+150*math.Cos(a), 210-120*math.Sin(a))
	}
	line("yellow", "Yellow line", yellow)

	// The knot on the south bank, and the ferry to it.
	knot := [][]string{
		{"Ginjal", "Almada", "Arsenal"},
		{"Olho", "Cacilhas", "Romeira"},
		{"Cova", "Pragal", "Laranjeiro"},
	}
	knotNames := map[string]string{"Ginjal": "Ginjal", "Almada": "Almada Velha", "Arsenal": "Arsenal",
		"Olho": "Olho de Boi", "Cacilhas": "Cacilhas", "Romeira": "Romeira",
		"Cova": "Cova da Piedade", "Pragal": "Pragal", "Laranjeiro": "Laranjeiro"}
	for r, row := range knot {
		for c, id := range row {
			station(id, knotNames[id], 330+float64(c-1)*16, 384+float64(r-1)*16)
		}
	}
	line("ferry", "Ferry", []string{"Terreiro", "Cacilhas"})
	return s
}

// Diagram is a small boxes-and-arrows flow with fixed positions: three
// boxes in a group, a decision diamond, labelled edges and a legend.
func Diagram() *scene.Scene {
	s := scene.New("diagram")
	s.Directed = true
	s.Legend = scene.Legend{Show: true}
	s.Styles["io"] = scene.Style{Fill: "#eef", Legend: "Input or output"}
	node := func(id, text string, shape scene.Shape, x, y, w, h float64, class string) {
		s.Nodes = append(s.Nodes, &scene.Node{ID: id, Shape: shape, Label: &scene.Label{Text: text}, Class: class,
			Pos: geom.Pt(x, y), Size: geom.Pt(w, h), Positioned: true})
	}
	node("in", "Read the\nsource", scene.Box, 80, 40, 100, 44, "io")
	node("parse", "Parse", scene.RoundBox, 80, 130, 100, 36, "")
	node("ok", "Valid?", scene.Diamond, 80, 230, 110, 60, "")
	node("out", "Write SVG", scene.Box, 260, 230, 100, 36, "io")
	node("err", "Report", scene.Ellipse, 80, 330, 100, 40, "")
	s.Groups = append(s.Groups, &scene.Group{ID: "front", Kind: "cluster", Label: &scene.Label{Text: "Front end"},
		Members: []string{"in", "parse"}, Bounds: geom.R(14, 2, 132, 156)})
	edge := func(id, from, to, text string) {
		e := &scene.Edge{ID: id, From: from, To: to}
		if text != "" {
			e.Label = &scene.Label{Text: text}
		}
		s.Edges = append(s.Edges, e)
	}
	edge("in->parse", "in", "parse", "")
	edge("parse->ok", "parse", "ok", "tokens")
	edge("ok->out", "ok", "out", "yes")
	edge("ok->err", "ok", "err", "no")
	return s
}

// ring builds a polygon from x, y pairs.
func ring(xy ...float64) geom.Polygon {
	var pg geom.Polygon
	for i := 0; i+1 < len(xy); i += 2 {
		pg = append(pg, geom.Pt(xy[i], xy[i+1]))
	}
	return pg
}

package main

import (
	"math"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
)

// A made-up map and a made-up hand drawing of it at half scale (viewBox
// 400 wide printed at 200): Alfa and Bravo in the centre, their names
// touching, a line through Bravo's name; Zulu far out.
const testMap = `
[map]
title = "t"
width = 200
height = 200
expand = { at = [0, 0], factor = 2, radius = 1 }

[station.a]
name = "Alfa"
at = [0, 0]

[station.b]
name = "Bravo"
at = [0.005, 0]

[station.z]
name = "Zulu"
at = [1, 1]

[line.l]
name = "L"
stops = ["a", "b", "z"]
`

const testSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="200" height="200" viewBox="0 0 400 400">
<polyline points="100,100 200,100 380,380" stroke="black"/>
<polyline points="130,40 130,200" stroke="black"/>
<circle cx="100" cy="100" r="8"/><circle cx="100" cy="100" r="3"/>
<circle cx="200" cy="100" r="8"/>
<circle cx="380" cy="380" r="8"/>
<text x="100" y="80" font-size="20" text-anchor="end">Alfa</text>
<text x="100" y="80" font-size="20" text-anchor="start">Bravo</text>
<text x="370" y="370" font-size="20" text-anchor="end">Zulu</text>
<text x="20" y="390" font-size="12">legend text</text>
</svg>`

func TestScene(t *testing.T) {
	m, err := maplang.Read([]byte(testMap))
	if err != nil {
		t.Fatal(err)
	}
	s, matched, err := Scene([]byte(testSVG), m, "sans-serif")
	if err != nil {
		t.Fatal(err)
	}
	if matched != 3 {
		t.Fatalf("matched %d stations, want 3", matched)
	}
	a := s.Node("a")
	if a == nil || a.Pos.X != 50 || a.Pos.Y != 50 || a.Size.X != 8 {
		t.Fatalf("Alfa at %+v: want (50, 50), 8 pt across (the ring, halved)", a)
	}
	if s.Default.FontSize != 10 {
		t.Errorf("type %v pt, want 10 (20 halved)", s.Default.FontSize)
	}
	c := check.CentreOf(s, check.Options{})
	if c.From != "expand" || c.Nodes != 2 || c.Names != 2 {
		t.Fatalf("centre %s: want Alfa and Bravo", c)
	}
	if c.Gap != 0 || c.Overlaps != 0 {
		t.Errorf("gap %v em, overlaps %d: want touching names (0, no overlap)", c.Gap, c.Overlaps)
	}
	if c.Through != 1 {
		t.Errorf("through %d, want 1 (the line at x 65 through Bravo)", c.Through)
	}
	if math.Abs(c.SpacingPt-50) > 1e-9 {
		t.Errorf("spacing %v pt, want 50", c.SpacingPt)
	}
}

func TestTransformRefused(t *testing.T) {
	m, err := maplang.Read([]byte(testMap))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := Scene([]byte(`<svg width="10" viewBox="0 0 10 10"><g transform="scale(2)"><circle cx="1" cy="1" r="1"/></g></svg>`), m, "sans-serif"); err == nil {
		t.Error("a transform is read as if it were not there")
	}
}

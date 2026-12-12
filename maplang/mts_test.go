package maplang_test

import (
	"os"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
)

// The MTS map (testdata/mts.toml) is a real map: Muĉjo's, from the first
// real trial of InqWire. Each test here holds one thing that trial found
// wrong.

func drawMTS(t *testing.T) *maplang.Drawing {
	t.Helper()
	src, err := os.ReadFile("testdata/mts.toml")
	if err != nil {
		t.Fatal(err)
	}
	d, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// codes returns the problems with the given codes.
func codes(d *maplang.Drawing, cs ...string) []check.Problem {
	var out []check.Problem
	for _, p := range d.Problems {
		for _, c := range cs {
			if p.Code == c {
				out = append(out, p)
			}
		}
	}
	return out
}

// Labels keep apart: none overlaps, none comes nearer another than the
// minimum gap, every one is placed.
func TestMTSLabelsApart(t *testing.T) {
	d := drawMTS(t)
	for _, p := range codes(d, check.CodeLabelOverlap, check.CodeLabelGap, check.CodeLabelUnplaced, check.CodeLabelClipped) {
		t.Errorf("%s", p)
	}
	// The sublabel is a line of its own, smaller, and set further from
	// the name than the lines of one name are from each other (0.2 font
	// sizes of leading).
	c := d.Scene.Node("cacilhas").XLabel
	fs := 9.0
	space := c.SubTop - 0.77*c.SubSize - fs // name's descent to sublabel's ascent
	if c.Sub == "" || c.SubSize >= fs || space < 0.25*fs {
		t.Errorf("Cacilhas' sublabel: size %.1f, %.1f pt below the name", c.SubSize, space)
	}
}

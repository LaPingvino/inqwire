package text

import (
	"bytes"
	"fmt"
	"image/png"
	"os/exec"
	"strings"
	"testing"
)

// The measured width must cover what a real renderer draws, whatever
// font it substitutes: rsvg-convert, when present, draws each name in
// the stacks below and the inked width must not exceed the measurement.
func TestMeasureCoversRendered(t *testing.T) {
	if _, err := exec.LookPath("rsvg-convert"); err != nil {
		t.Skip("rsvg-convert not installed")
	}
	// Only where the fallback is a font Metrics knows: elsewhere a wider
	// default would fail this test without saying anything about InqWire.
	out, err := exec.Command("fc-match", "-f", "%{family}", "sans-serif").Output()
	if err != nil {
		t.Skip("fc-match not available")
	}
	fam := strings.ToLower(strings.SplitN(string(out), ",", 2)[0])
	if _, ok := faces[fam]; !ok {
		if _, ok := aliases[fam]; !ok {
			t.Skipf("the default sans-serif here is %q, which Metrics has no widths for", fam)
		}
	}
	names := []string{"Boa Esperança", "Cacilhas", "Fertagus · MTS · CMet", "Monte de Caparica", "WWW mmm"}
	for _, fam := range []string{"Jost, sans-serif", "sans-serif", "DejaVu Sans", "Arial, Helvetica, sans-serif"} {
		for _, bold := range []bool{false, true} {
			for _, s := range names {
				f := Font{Family: fam, Size: 40, Bold: bold}
				want := Metrics{}.Measure(s, f).Width
				got, ok := inked(t, s, f)
				if !ok {
					continue
				}
				if got > want+1 {
					t.Errorf("%q in %q bold=%v: drawn %.1f pt wide, measured %.1f", s, fam, bold, got, want)
				}
			}
		}
	}
}

// inked renders s and returns the width of its ink, in points.
func inked(t *testing.T, s string, f Font) (float64, bool) {
	weight := "normal"
	if f.Bold {
		weight = "bold"
	}
	svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="80"><rect width="1200" height="80" fill="white"/>`+
		`<text x="10" y="55" font-family="%s" font-size="%g" font-weight="%s">%s</text></svg>`, f.Family, f.Size, weight, s)
	cmd := exec.Command("rsvg-convert", "-f", "png")
	cmd.Stdin = bytes.NewReader([]byte(svg))
	out, err := cmd.Output()
	if err != nil {
		t.Logf("rsvg-convert: %v", err)
		return 0, false
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	b := img.Bounds()
	minX, maxX := b.Max.X, b.Min.X
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, _, _, _ := img.At(x, y).RGBA(); r < 0x8000 {
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
	}
	if maxX < minX {
		return 0, false
	}
	// Ink starts at the first glyph's left side bearing, a little right of
	// x; measure from x, as the advance does.
	return float64(maxX + 1 - 10), true
}

package text

import (
	"math"
	"testing"
)

func TestRough(t *testing.T) {
	f := Font{Size: 10}
	m := Rough{}
	if w := m.Measure("iiii", f).Width; w >= m.Measure("MMMM", f).Width {
		t.Error("narrow letters should measure narrower than wide ones")
	}
	if w := m.Measure("東京", f).Width; w != 20 {
		t.Errorf("CJK width %v, want 20", w)
	}
	if a, b := m.Measure("é", f).Width, m.Measure("e", f).Width; a != b {
		t.Error("a combining mark should add no width")
	}
	b := MeasureLines(m, []string{"one", "two lines"}, f)
	if b.LineHeight != 12 || b.Height != 7.7+12+2.3 {
		t.Errorf("block %+v", b)
	}
}

func TestMetricsWidths(t *testing.T) {
	f := Font{Family: "Arial", Size: 10}
	// Arial: "Hi" = H 722 + i 222 thousandths.
	if got := (Metrics{}).Measure("Hi", f).Width; math.Abs(got-9.44) > 0.01 {
		t.Errorf("Arial Hi = %v, want 9.44", got)
	}
	jost := (Metrics{}).Measure("Boa Esperança", Font{Family: "Jost", Size: 9}).Width
	stack := (Metrics{}).Measure("Boa Esperança", Font{Family: "Jost, sans-serif", Size: 9}).Width
	dejavu := (Metrics{}).Measure("Boa Esperança", Font{Family: "DejaVu Sans", Size: 9}).Width
	if !(jost < stack && stack == dejavu) {
		t.Errorf("Jost %v, Jost+sans-serif %v, DejaVu %v: the stack should measure as its widest fallback", jost, stack, dejavu)
	}
	if b, r := (Metrics{}).Measure("Pragal", Font{Family: "Jost", Size: 9, Bold: true}).Width,
		(Metrics{}).Measure("Pragal", Font{Family: "Jost", Size: 9}).Width; b <= r {
		t.Errorf("bold %v not wider than regular %v", b, r)
	}
	if got := Families("Futura, 'Jost'"); len(got) != 4 || got[3] != "jost" {
		t.Errorf("Families = %v", got)
	}
}

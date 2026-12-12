package text

import "testing"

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

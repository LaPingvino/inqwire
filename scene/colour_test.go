package scene

import "testing"

func TestContrast(t *testing.T) {
	for _, c := range []struct {
		col      string
		min, max float64
	}{
		{"#FBCD01", 1.4, 1.7}, // MTS line 2
		{"#000", 20.9, 21.1},
		{"#00A3E8", 2.5, 3.5},
	} {
		r, ok := Contrast(c.col, "white")
		if !ok || r < c.min || r > c.max {
			t.Errorf("%s: %.2f %v", c.col, r, ok)
		}
	}
	if _, ok := Contrast("tealish", "white"); ok {
		t.Error("a name it does not know")
	}
	s := New("c")
	if s.CasingOf(Style{Stroke: "#FBCD01"}) != "" {
		t.Error("casing without asking")
	}
	s.Casing = "#444"
	if s.CasingOf(Style{Stroke: "#FBCD01"}) != "#444" || s.CasingOf(Style{Stroke: "#00A3E8"}) != "" {
		t.Error("automatic casing")
	}
	if s.CasingOf(Style{Stroke: "#FBCD01", Casing: "none"}) != "" || s.CasingOf(Style{Stroke: "#00A3E8", Casing: "#000"}) != "#000" {
		t.Error("a line's own casing")
	}
}

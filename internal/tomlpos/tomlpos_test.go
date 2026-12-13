package tomlpos

import "testing"

func TestFind(t *testing.T) {
	src := []byte(`# a sheet
[style]
name = "x"
description = """
not = a key
"""

[style.fit]
give = ["minor-labels",
  "type"]

[rule."*"]
halo-width = 0.3

[rule."station.interchange"]
  marker.size = 4

[station.a]
at = [1, 2]
lines = { a = 1 }
`)
	for _, c := range []struct {
		path      string
		line, col int
	}{
		{"style.name", 3, 1},
		{"style.fit.give", 9, 1},
		{"style.fit", 8, 1},
		{"rule.*.halo-width", 13, 1},
		{"rule.*.colour", 12, 1},
		{"rule.station.interchange.marker.size", 16, 3},
		{"station.a.at[1]", 19, 1},
		{"station.a.lines.a", 20, 1},
		{"not", 0, 0},
		{"style.description", 4, 1},
		{"nowhere.at.all", 0, 0},
	} {
		if l, col := Find(src, c.path); l != c.line || col != c.col {
			t.Errorf("%s: line %d column %d, want %d, %d", c.path, l, col, c.line, c.col)
		}
	}
}

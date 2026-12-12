package fixture

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

var number = regexp.MustCompile(`-?[0-9]+(\.[0-9]+)?`)

// SameSVG reports whether two renderings match: the same bytes, or the
// same text with every number within 0.05 of its counterpart. Floating
// point may round differently on another processor (arm64 fuses
// multiply-adds), which moves a coordinate's last digit; a change in the
// drawing itself still fails.
func SameSVG(a, b []byte) bool {
	if string(a) == string(b) {
		return true
	}
	na, nb := number.FindAllIndex(a, -1), number.FindAllIndex(b, -1)
	if len(na) != len(nb) {
		return false
	}
	ia, ib := 0, 0
	for k := range na {
		if string(a[ia:na[k][0]]) != string(b[ib:nb[k][0]]) {
			return false
		}
		x, err1 := strconv.ParseFloat(string(a[na[k][0]:na[k][1]]), 64)
		y, err2 := strconv.ParseFloat(string(b[nb[k][0]:nb[k][1]]), 64)
		if err1 != nil || err2 != nil || math.Abs(x-y) > 0.05 {
			return false
		}
		ia, ib = na[k][1], nb[k][1]
	}
	return string(a[ia:]) == string(b[ib:])
}

// Keep writes a drawing that differs from its golden file into the
// folder INQWIRE_GOLDEN_OUT names, if set, so CI can hand back what
// another system drew.
func Keep(name string, got []byte) {
	dir := os.Getenv("INQWIRE_GOLDEN_OUT")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0o755); err == nil {
		_ = os.WriteFile(filepath.Join(dir, name), got, 0o644)
	}
}

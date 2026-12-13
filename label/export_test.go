package label

import "math"

// KeptDrift makes every Solve until the returned stop is called measure
// how far the local search's kept costs drift from fresh ones; drift
// reports the largest seen.
func KeptDrift() (drift func() float64, stop func()) {
	worst := 0.0
	verifyFull = func(sv *solver) {
		for i, it := range sv.items {
			for c := range it.cands {
				worst = math.Max(worst, math.Abs(sv.full[i][c]-sv.cost(i, c, nil, -1)))
			}
		}
	}
	return func() float64 { return worst }, func() { verifyFull = nil }
}

package label_test

import (
	"os"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/metro"
	"github.com/LaPingvino/inqwire/scene"
)

// TestSearchMeasure logs what the local search and the sliding
// candidates buy on the two crowded fixtures (go test ./label -run
// Measure -v), and fails if sliding stops paying.
func TestSearchMeasure(t *testing.T) {
	builds := map[string]func() *scene.Scene{
		"crowded": fixture.Crowded,
		"lisbon": func() *scene.Scene {
			src, err := os.ReadFile("../maplang/testdata/lisbon.toml")
			if err != nil {
				t.Fatal(err)
			}
			m, err := maplang.Read(src)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := metro.Layout(m.Scene, m.Layout); err != nil {
				t.Fatal(err)
			}
			return m.Scene
		},
	}
	for _, name := range []string{"crowded", "lisbon"} {
		scores := map[string]label.Result{}
		for _, o := range []struct {
			name string
			opt  label.Options
		}{{"greedy", label.Options{GreedyOnly: true}}, {"no slide", label.Options{NoSlide: true}}, {"full", label.Options{}}} {
			res := label.Solve(builds[name](), nil, o.opt)
			scores[o.name] = res
			t.Logf("%-8s %-9s score %7.1f unplaced %d", name, o.name, res.Score, len(res.Unplaced))
		}
		full, noSlide := scores["full"], scores["no slide"]
		if full.Score > noSlide.Score+1e-9 || len(full.Unplaced) > len(noSlide.Unplaced) {
			t.Errorf("%s: sliding candidates made it worse: %.1f/%d vs %.1f/%d", name,
				full.Score, len(full.Unplaced), noSlide.Score, len(noSlide.Unplaced))
		}
	}
}

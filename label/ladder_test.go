package label_test

import (
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
)

// The ladder for a name with no room: no name is left out unless the
// scene's fitting lets it (scene.Fit); with label.leaders on, a name
// still in conflict may get a leader line; off, none does.
func TestLadder(t *testing.T) {
	s := fixture.Crowded()
	res := label.Solve(s, nil, label.Options{})
	if len(res.Dropped) > 0 {
		t.Errorf("%d names left out with no fitting", len(res.Dropped))
	}
	t.Logf("leaders %d, unplaced %d", res.Leaders, len(res.Unplaced))
	for _, r := range s.Labels() {
		if len(r.Label.Leader) > 0 && (r.Kind != scene.NodeOutside || !r.Label.Placed) {
			t.Errorf("%s: a leader on a label that is no placed station name", r.Name())
		}
	}
	s = fixture.Crowded()
	s.Knobs = map[string]float64{scene.KnobLeaders: 0}
	if res := label.Solve(s, nil, label.Options{}); res.Leaders > 0 {
		t.Errorf("label.leaders 0: %d leaders", res.Leaders)
	}
	s = fixture.Crowded()
	s.Fit = &scene.Fit{Labels: true}
	for _, r := range s.Labels() {
		r.Label.Importance = scene.Minor
	}
	res2 := label.Solve(s, nil, label.Options{})
	if len(res2.Unplaced) > len(res.Unplaced) {
		t.Errorf("minor-labels left more unplaced: %d vs %d", len(res2.Unplaced), len(res.Unplaced))
	}
	for _, d := range res2.Dropped {
		found := false
		for _, r := range s.Labels() {
			found = found || (r.Name() == d.Name && r.Label.Dropped && !r.Label.Placed)
		}
		if !found {
			t.Errorf("%s reported left out but not marked", d.Name)
		}
	}
}

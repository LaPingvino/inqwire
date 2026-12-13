package scene

import (
	"strings"
	"testing"
)

func TestKnobs(t *testing.T) {
	s := New("k")
	if v := s.Knob(KnobLeaderCost); v != 30 {
		t.Errorf("default leader cost %v", v)
	}
	s.Knobs = map[string]float64{KnobLeaderCost: 5, "size.pocket.font": 8}
	if v := s.Knob(KnobLeaderCost); v != 5 {
		t.Errorf("set leader cost %v", v)
	}
	if sp, _ := s.ClassSpec(Pocket); sp.Font != 8 || sp.MinFont != 5.5 {
		t.Errorf("pocket spec %+v", sp)
	}
	if tg, sp := s.ResolveTarget(Target{Width: 300}); tg.Class != Pocket || sp.Font != 8 {
		t.Errorf("resolved %+v %+v", tg, sp)
	}
	if err := CheckKnobs(map[string]float64{"label.leader-cost": 1}); err != nil {
		t.Error(err)
	}
	if err := CheckKnobs(map[string]float64{"label.leadr-cost": 1}); err == nil {
		t.Error("an unknown property passed")
	}
	defer func() {
		if recover() == nil {
			t.Error("reading an unknown property did not panic")
		}
	}()
	s.Knob("no.such")
}

func TestGiveAndFit(t *testing.T) {
	g, err := ParseGive("type, minor-labels")
	if err != nil || len(g) != 2 || g[0] != GiveType {
		t.Errorf("%v %v", g, err)
	}
	if _, err := ParseGive("labels"); err == nil {
		t.Error("an unknown step passed")
	}
	s := New("f")
	if may, _ := s.MayDrop(Minor, true); may {
		t.Error("a name may go with no fitting")
	}
	s.Fit = &Fit{Labels: true}
	if may, forced := s.MayDrop(Normal, true); !may || forced {
		t.Error("minor-labels: a normal name may go, not must")
	}
	if may, _ := s.MayDrop(Major, true); may {
		t.Error("a major name may go")
	}
	s.Fit.Detail = true
	if _, forced := s.MayDrop(Minor, true); !forced {
		t.Error("detail: a minor stop's name must go")
	}
	if _, forced := s.MayDrop(Minor, false); forced {
		t.Error("detail took a name that is no stop's")
	}
	if s.MinType(ClassSpec{MinFont: 5.5}) != 5.5 {
		t.Error("floor is not the class's")
	}
	s.Knobs = map[string]float64{KnobMinType: 6}
	if s.MinType(ClassSpec{MinFont: 5.5}) != 6 {
		t.Error("min-type ignored")
	}
	r := FitReport{Class: Pocket, Width: 300, Height: 200, Scale: 1, Font: 7, Fits: true}
	if got := r.String(); !strings.Contains(got, "nothing had to give") {
		t.Error(got)
	}
	r.Gave, r.Dropped, r.Font, r.Fits, r.MinType = []GiveStep{GiveMinorLabels, GiveType}, []string{"A", "B"}, 6.5, false, 6
	got := r.String()
	for _, w := range []string{"gave minor-labels, type", "2 left out by giving way: A, B", "type 6.5 pt", "still does not fit"} {
		if !strings.Contains(got, w) {
			t.Errorf("%q lacks %q", got, w)
		}
	}
	// names dropped by giving way and names still without a place are
	// told apart, the latter named
	r.Font, r.Unplaced = 7, []string{"C"}
	if got := r.String(); !strings.Contains(got, "1 still without a place: C") || strings.Contains(got, "still does not fit") {
		t.Error(got)
	}
}

func TestSizeAndImportance(t *testing.T) {
	if _, err := ParseSizeClass("tiny"); err == nil {
		t.Error("tiny passed")
	}
	tg, sp := Target{Class: Poster}.Resolve()
	if tg.Width != 1400 || sp.Font != 14 {
		t.Errorf("%+v %+v", tg, sp)
	}
	if f := (Target{Width: 400, Height: 100}).Fit(800, 100); f != 0.5 {
		t.Errorf("fit %v", f)
	}
	if f := (Target{Width: 400, Height: 100}).Fit(100, 400); f != 0.25 {
		t.Errorf("fit by height %v", f)
	}
	for _, c := range []struct {
		in   string
		want Importance
	}{{"minor", Minor}, {"normal", Normal}, {"major", Major}, {"key", Key}} {
		if got, err := ParseImportance(c.in); err != nil || got != c.want || got.String() != c.in {
			t.Errorf("%s: %v %v", c.in, got, err)
		}
	}
	if _, err := ParseImportance("vip"); err == nil {
		t.Error("vip passed")
	}
}

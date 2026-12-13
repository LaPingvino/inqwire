package inqwire_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"
)

// Ask resumes: its Needs carry the widths it drew, and an Ask handed
// them (AskOptions.Samples) draws none of them again, for the same
// target or another, and answers exactly as without them. Draw's own
// drawings (the target's, a cap search's) come along with a Prior.
func TestAskSamplesResume(t *testing.T) {
	ctx := context.Background()
	src := guideSrc(t, "cp-porto")
	sh := pocketGuide(t)
	h := 391.0
	ask := func(w float64, prior *inqwire.Result, ss *inqwire.Samples) (*inqwire.Needs, int64) {
		t.Helper()
		opt := inqwire.Options{Target: scene.Target{Width: w, Height: h, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth}
		opt.Ask.Prior, opt.Ask.Samples = prior, ss
		before := inqwire.AskDraws()
		n, err := inqwire.Ask(ctx, src, opt)
		if err != nil {
			t.Fatal(err)
		}
		return n, inqwire.AskDraws() - before
	}
	cold, coldN := ask(252, nil, nil)
	if cold.Samples.Len() == 0 {
		t.Fatal("no samples")
	}
	again, againN := ask(252, nil, cold.Samples)
	if fmt.Sprint(again.Steps) != fmt.Sprint(cold.Steps) || againN > 1 {
		t.Errorf("again with its samples: %d drawings (cold %d); %v, %v", againN, coldN, again.Steps, cold.Steps)
	}
	// another width: the rungs both search are not drawn again
	other, otherN := ask(300, nil, nil)
	resumed, resumedN := ask(300, nil, cold.Samples)
	if fmt.Sprint(resumed.Steps) != fmt.Sprint(other.Steps) || resumedN > otherN {
		t.Errorf("another width with the samples: %d drawings, %d without; %v, %v", resumedN, otherN, resumed.Steps, other.Steps)
	}
	// another cap: only the target's own capped drawing is new
	h = 600
	capCold, capColdN := ask(252, nil, nil)
	capWarm, capWarmN := ask(252, nil, cold.Samples)
	h = 391
	if fmt.Sprint(capWarm.Steps) != fmt.Sprint(capCold.Steps) || capWarmN >= capColdN {
		t.Errorf("another cap with the samples: %d drawings, %d without; %v, %v", capWarmN, capColdN, capWarm.Steps, capCold.Steps)
	}
	// samples of other options are not used
	opt := inqwire.Options{Target: scene.Target{Width: 300, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth,
		Knobs: map[string]float64{scene.KnobMinType: 6}}
	opt.Ask.Samples = cold.Samples
	before := inqwire.AskDraws()
	if _, err := inqwire.Ask(ctx, src, opt); err != nil {
		t.Fatal(err)
	}
	if inqwire.AskDraws() == before {
		t.Error("samples of other knobs were used")
	}
	// Draw's drawings come with the Prior
	r, err := inqwire.Draw(ctx, src, inqwire.Options{Target: scene.Target{Width: 252, Height: 391, Class: scene.Pocket}, Style: sh, Fit: inqwire.FitWidth})
	if err != nil {
		t.Fatal(err)
	}
	withPrior, priorN := ask(252, r, nil)
	t.Logf("drawings: cold %d, again %d; 300 pt %d, resumed %d; cap 600 %d, resumed %d; with the prior %d", coldN, againN, otherN, resumedN, capColdN, capWarmN, priorN)
	if fmt.Sprint(withPrior.Steps) != fmt.Sprint(cold.Steps) || priorN >= coldN {
		t.Errorf("with the prior: %d drawings, cold %d; %v, %v", priorN, coldN, withPrior.Steps, cold.Steps)
	}
}

// needsText is what a Needs asks, its samples left out (a cache: the
// same needs may come with more or fewer).
func needsText(n *inqwire.Needs) string {
	if n == nil {
		return "<nil>"
	}
	c := *n
	c.Samples = nil
	return fmt.Sprint(c)
}

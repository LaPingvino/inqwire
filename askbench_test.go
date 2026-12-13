package inqwire_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// TestAskTimes times Draw and Ask on the guide maps (and others) in a
// pocket column in the pocket-guide sheet: a measurement, not a test,
// run only when INQWIRE_ASKBENCH names the maps ("guide" for the nine
// of the Portugal guide, or a comma list of the set's names);
// INQWIRE_ASKWIDTH sets the column (252 pt).
func TestAskTimes(t *testing.T) {
	which := os.Getenv("INQWIRE_ASKBENCH")
	if which == "" {
		t.Skip("INQWIRE_ASKBENCH unset")
	}
	if which == "guide" {
		which = "aml,amp,cp,cp-porto,interurban,lisbon-metro,lisbon-suburban,mts,porto"
	}
	w := 252.0
	if s := os.Getenv("INQWIRE_ASKWIDTH"); s != "" {
		if _, err := fmt.Sscan(s, &w); err != nil {
			t.Fatal(err)
		}
	}
	sh, err := style.Resolve("pocket-guide", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var total time.Duration
	for _, name := range strings.Split(which, ",") {
		src, err := os.ReadFile("maplang/testdata/maps/" + name + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		opt := inqwire.Options{Target: scene.Target{Width: w, Class: scene.Pocket}, Style: sh}
		t0 := time.Now()
		r, err := inqwire.Draw(ctx, src, opt)
		if err != nil {
			t.Fatal(err)
		}
		draw := time.Since(t0)
		t0 = time.Now()
		if os.Getenv("INQWIRE_ASKPRIOR") != "0" {
			opt.Ask.Prior = r
		}
		n, err := inqwire.Ask(ctx, src, opt)
		if err != nil {
			t.Fatal(err)
		}
		ask := time.Since(t0)
		total += draw + ask
		t.Logf("%s: draw %.1fs ask %.1fs; drawn %.2f gave %v fits %v; %v", name, draw.Seconds(), ask.Seconds(), r.Size.PrintWidth, r.Fit.Gave, r.Fit.Fits, n.Steps)
	}
	t.Logf("total %.1fs", total.Seconds())
}

package inqwire_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// TestAskTimes times Draw and Ask on maps of the set in a pocket column
// in the pocket-guide sheet: a measurement, not a test, run only when
// INQWIRE_ASKBENCH names the maps ("guide" for the nine of the Portugal
// guide, or a comma list of the set's names). INQWIRE_ASKWIDTH sets the
// column (252 pt), INQWIRE_ASKHEIGHT its height (0: none) and
// INQWIRE_ASKFIT the fit ("" the sheet's; "width" makes the height a
// cap), INQWIRE_ASKWORKERS Ask's workers (0: its default),
// INQWIRE_ASKPRIOR=0 leaves the prior Draw out, INQWIRE_ASKCONCURRENT=1
// asks of every map at once, as a host drawing ahead does.
func TestAskTimes(t *testing.T) {
	which := os.Getenv("INQWIRE_ASKBENCH")
	if which == "" {
		t.Skip("INQWIRE_ASKBENCH unset")
	}
	if which == "guide" {
		which = "aml,amp,cp,cp-porto,interurban,lisbon-metro,lisbon-suburban,mts,porto"
	}
	w, h, workers := 252.0, 0.0, 0
	if s := os.Getenv("INQWIRE_ASKHEIGHT"); s != "" {
		if _, err := fmt.Sscan(s, &h); err != nil {
			t.Fatal(err)
		}
	}
	if s := os.Getenv("INQWIRE_ASKWIDTH"); s != "" {
		if _, err := fmt.Sscan(s, &w); err != nil {
			t.Fatal(err)
		}
	}
	if s := os.Getenv("INQWIRE_ASKWORKERS"); s != "" {
		if _, err := fmt.Sscan(s, &workers); err != nil {
			t.Fatal(err)
		}
	}
	sh, err := style.Resolve("pocket-guide", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	names := strings.Split(which, ",")
	lines := make([]string, len(names))
	var mu sync.Mutex
	var total time.Duration
	one := func(i int) {
		name := names[i]
		src, err := os.ReadFile("maplang/testdata/maps/" + name + ".toml")
		if err != nil {
			t.Error(err)
			return
		}
		opt := inqwire.Options{Target: scene.Target{Width: w, Height: h, Class: scene.Pocket}, Style: sh, Fit: os.Getenv("INQWIRE_ASKFIT")}
		opt.Ask.Workers = workers
		t0 := time.Now()
		r, err := inqwire.Draw(ctx, src, opt)
		if err != nil {
			t.Error(err)
			return
		}
		draw := time.Since(t0)
		if os.Getenv("INQWIRE_ASKPRIOR") != "0" {
			opt.Ask.Prior = r
		}
		t0 = time.Now()
		d0 := inqwire.AskDraws()
		n, err := inqwire.Ask(ctx, src, opt)
		if err != nil {
			t.Error(err)
			return
		}
		ask := time.Since(t0)
		mu.Lock()
		total += draw + ask
		mu.Unlock()
		lines[i] = fmt.Sprintf("%s: draw %.1fs ask %.1fs (%d widths, counted %s); drawn %.2f gave %v fits %v; %v",
			name, draw.Seconds(), ask.Seconds(), inqwire.AskDraws()-d0, map[bool]string{true: "with the others", false: "alone"}[os.Getenv("INQWIRE_ASKCONCURRENT") == "1"],
			r.Size.PrintWidth, r.Fit.Gave, r.Fit.Fits, n.Steps)
	}
	t0 := time.Now()
	if os.Getenv("INQWIRE_ASKCONCURRENT") == "1" {
		var wg sync.WaitGroup
		for i := range names {
			wg.Add(1)
			go func() { defer wg.Done(); one(i) }()
		}
		wg.Wait()
	} else {
		for i := range names {
			one(i)
		}
	}
	for _, l := range lines {
		t.Log(l)
	}
	t.Logf("draw+ask summed %.1fs, wall %.1fs", total.Seconds(), time.Since(t0).Seconds())
}

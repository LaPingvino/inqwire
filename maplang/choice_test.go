package maplang_test

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
)

// choiceOf is the enlargement a drawing chose: the expand_auto or
// expand_grown note's factor, "plain" for none.
func choiceOf(d *maplang.Drawing) string {
	for _, p := range d.Problems {
		if p.Code == check.CodeExpandAuto || p.Code == check.CodeExpandGrown {
			if m := regexp.MustCompile(`enlarged ([0-9.]+) times`).FindStringSubmatch(p.Message); m != nil {
				return p.Code + " " + m[1]
			}
			return p.Code
		}
	}
	return "plain"
}

// lastName appends a letter to the last name the source writes: one
// label's text, usually far from any crowded centre.
func lastName(src []byte) []byte {
	re := regexp.MustCompile(`(?m)^(name\s*=\s*")([^"]*)"`)
	all := re.FindAllIndex(src, -1)
	if len(all) == 0 {
		return src
	}
	at := all[len(all)-1]
	m := re.FindSubmatchIndex(src[at[0]:at[1]])
	end := at[0] + m[5]
	out := append([]byte(nil), src[:end]...)
	out = append(out, 'e')
	return append(out, src[end:]...)
}

// A map's discrete choices (the enlargement of a crowded centre, grown
// or automatic) are made on probe drawings whose problem counts move
// with any small change to the solver's costs. They must not flip on
// a small change that has nothing to do with them: weights 5% off for
// the side a name prefers and for its neighbours' agreement, or one
// name a letter longer. Drawn for pocket at 300 pt (INQWIRE_STABILITY=
// full: 252, 300 and 800 pt, the last for page).
func TestChoicesSteady(t *testing.T) {
	if testing.Short() {
		t.Skip("draws the set four times")
	}
	files, err := filepath.Glob("testdata/maps/*.toml")
	if err != nil {
		t.Fatal(err)
	}
	type size struct {
		w     float64
		class scene.SizeClass
	}
	sizes := []size{{300, scene.Pocket}}
	if os.Getenv("INQWIRE_STABILITY") == "full" {
		sizes = []size{{252, scene.Pocket}, {300, scene.Pocket}, {800, scene.Page}}
	}
	pref, cons := label.DefaultWeights, label.DefaultWeights
	pref.Preference *= 1.05
	cons.Consistency *= 1.05
	type variant struct {
		name string
		w    *label.Weights
		text bool
	}
	variants := []variant{{"as is", nil, false}, {"preference +5%", &pref, false}, {"consistency +5%", &cons, false}, {"one name longer", nil, true}}
	type job struct {
		file string
		size size
		v    int
	}
	var jobs []job
	for _, f := range files {
		for _, z := range sizes {
			for i := range variants {
				jobs = append(jobs, job{f, z, i})
			}
		}
	}
	got := make([]string, len(jobs))
	next := make(chan int)
	var wg sync.WaitGroup
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				j := jobs[i]
				src, err := os.ReadFile(j.file)
				if err != nil {
					got[i] = err.Error()
					continue
				}
				v := variants[j.v]
				if v.text {
					src = lastName(src)
				}
				d, err := maplang.Draw(src, maplang.Options{Target: scene.Target{Width: j.size.w, Class: j.size.class},
					Solve: label.Options{Weights: v.w}})
				if err != nil {
					got[i] = err.Error()
					continue
				}
				got[i] = choiceOf(d)
			}
		}()
	}
	for i := range jobs {
		next <- i
	}
	close(next)
	wg.Wait()
	// Known: two small maps at 300 pt whose probe drawings move by two
	// errors on these changes (lisbon-suburban's factor 1.25 from 53
	// to 74 with the consistency weight 5% off, the map as written at
	// 75), more than any margin that still lets a small map's clearly
	// better factor win (lisbon-suburban at its own size: 16 against
	// 10). Logged, not failed; any other flip fails.
	known := map[string]bool{"lisbon-suburban.toml@300": true, "porto.toml@300": true}
	var flips []string
	for i := 0; i < len(jobs); i += len(variants) {
		for k := 1; k < len(variants); k++ {
			if got[i+k] != got[i] {
				j := jobs[i]
				msg := fmt.Sprintf("%s at %v pt: %s as is, %s with %s", filepath.Base(j.file), j.size.w, got[i], got[i+k], variants[k].name)
				if known[fmt.Sprintf("%s@%v", filepath.Base(j.file), j.size.w)] {
					t.Logf("known: %s", msg)
					continue
				}
				flips = append(flips, msg)
			}
		}
	}
	if len(flips) > 0 {
		t.Errorf("choices flip on small unrelated changes:\n%s", strings.Join(flips, "\n"))
	}
}

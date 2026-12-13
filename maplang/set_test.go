package maplang_test

import (
	"fmt"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/style"
)

// guideMaps are Muĉjo's guide maps (his nine, and his Lisbon suburban
// map with the ferries completed), which drew without errors when he
// shared them and must stay so.
var guideMaps = map[string]bool{
	"aml.toml": true, "amp.toml": true, "cp.toml": true, "cp-porto.toml": true, "interurban.toml": true,
	"lisbon-metro.toml": true, "lisbon-suburban.toml": true, "lisbon-suburban-ferries.toml": true, "mts.toml": true, "porto.toml": true,
}

// The set: real maps by others (testdata/maps, see its README). A rule
// change to layout or labelling must improve or keep the set as a
// whole, so the problems every map draws with are kept in one file,
// testdata/maps/problems.txt: code and subject, no numbers, so another
// processor's rounding does not move it. go test ./maplang -update
// rewrites it; the diff is the change's effect on the whole set. The
// pictures: go run ./internal/sheet (docs/DESIGN.md, "The set").
func TestSet(t *testing.T) {
	files, err := filepath.Glob("testdata/maps/*.toml")
	if err != nil || len(files) < 11 {
		t.Fatalf("the set has %d maps (%v)", len(files), err)
	}
	var b strings.Builder
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := maplang.Draw(src, maplang.Options{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		fmt.Fprintf(&b, "%s\n", filepath.Base(f))
		for _, p := range d.Problems {
			fmt.Fprintf(&b, "  %s %s %s\n", p.Severity, p.Code, p.Subject)
			if p.Severity == check.Error && guideMaps[filepath.Base(f)] {
				t.Errorf("%s: %s", filepath.Base(f), p)
			}
		}
	}
	got := b.String()
	const golden = "testdata/maps/problems.txt"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run go test ./maplang -update)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		fixture.Keep("maps-problems.txt", []byte(got))
		t.Errorf("the set draws with other problems than %s (go test ./maplang -update, then read the diff):\n%s", golden, got)
	}
}

// TestCentreTargets holds maps' crowded centres to the targets in
// testdata/maps/centre-targets.txt (a hand-drawn map's numbers, for
// one): each map drawn at its own size in its sheet, every assertion
// of its line holding.
func TestCentreTargets(t *testing.T) {
	src, err := os.ReadFile("testdata/maps/centre-targets.txt")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ln := range strings.Split(string(src), "\n") {
		f := strings.Fields(ln)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if len(f) < 3 {
			t.Fatalf("centre-targets.txt: %q wants MAP SHEET ASSERTION...", ln)
		}
		n++
		m, err := os.ReadFile(filepath.Join("testdata/maps", f[0]+".toml"))
		if err != nil {
			t.Fatal(err)
		}
		sh, err := style.Resolve(f[1], nil)
		if err != nil {
			t.Fatal(err)
		}
		d, err := maplang.Draw(m, maplang.Options{Style: sh})
		if err != nil {
			t.Fatalf("%s: %v", f[0], err)
		}
		for _, o := range check.Assert(d.Scene, check.Options{}, f[2:]...) {
			if !o.OK {
				t.Errorf("%s in %s: %v", f[0], f[1], o.Problems)
			}
		}
		t.Logf("%s in %s: centre %s", f[0], f[1], check.CentreOf(d.Scene, check.Options{}))
	}
	if n == 0 {
		t.Error("no targets")
	}
}

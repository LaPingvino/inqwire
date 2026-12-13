package gv_test

import (
	"context"
	"fmt"
	"github.com/LaPingvino/inqwire/internal/fixture"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/gv"
)

// The diagram set: real DOT diagrams of different kinds (testdata/
// diagrams, see its README), judged together like the map set: the
// problems each draws with are kept in testdata/diagrams/problems.txt,
// code and subject only. go test ./gv -update rewrites it; the diff is
// a change's effect on the whole set.
func TestDiagramSet(t *testing.T) {
	files, err := filepath.Glob("testdata/diagrams/*.dot")
	if err != nil || len(files) < 5 {
		t.Fatalf("the set has %d diagrams (%v)", len(files), err)
	}
	var b strings.Builder
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d, err := gv.Draw(context.Background(), src, gv.Options{})
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		fmt.Fprintf(&b, "%s\n", filepath.Base(f))
		for _, p := range d.Problems {
			fmt.Fprintf(&b, "  %s %s %s\n", p.Severity, p.Code, p.Subject)
		}
	}
	got := b.String()
	const golden = "testdata/diagrams/problems.txt"
	if *update {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("%v (run go test ./gv -update)", err)
	}
	if strings.ReplaceAll(string(want), "\r\n", "\n") != got {
		fixture.Keep("diagrams-problems.txt", []byte(got))
		t.Errorf("the diagram set draws with other problems than %s (go test ./gv -update, then read the diff):\n%s", golden, got)
	}
}

package svg_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inqwire/internal/fixture"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./svg -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from the golden file (run go test ./svg -update and review the diff)", name)
	}
}

func TestGolden(t *testing.T) {
	for name, build := range map[string]func() *scene.Scene{
		"crowded.svg": fixture.Crowded,
		"diagram.svg": fixture.Diagram,
	} {
		t.Run(name, func(t *testing.T) {
			s := build()
			label.Solve(s, nil, label.Options{})
			out := svg.Bytes(s, svg.Options{Background: "white"})
			golden(t, name, out)
			if again := svg.Bytes(s, svg.Options{Background: "white"}); !bytes.Equal(out, again) {
				t.Error("two renders differ")
			}
		})
	}
}

func TestRealText(t *testing.T) {
	s := fixture.Diagram()
	label.Solve(s, nil, label.Options{})
	out := svg.Bytes(s, svg.Options{})
	for _, want := range []string{">Parse</text>", "<tspan", ">source</tspan>", ">tokens</text>", "Input or output</text>", "Front end</text>"} {
		if !bytes.Contains(out, []byte(want)) {
			t.Errorf("output lacks %q", want)
		}
	}
}

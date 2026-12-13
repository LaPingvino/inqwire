package inqwire_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

// Every shipped sheet fits the drawings it is for: drawn in it, each
// fixture it targets holds every assertion the sheet makes
// ([style.asserts]). The targets are the kinds of drawing each sheet is
// written for (docs/STYLES.md, "Shipped sheets"); pocket-guide is drawn
// at pocket size, the others at the fixture's own.

const (
	maps = "maplang/testdata/maps/"
	dots = "gv/testdata/diagrams/"
)

var pocket = scene.Target{Width: 300, Class: scene.Pocket}

var sheetTargets = map[string]struct {
	target   scene.Target
	fixtures []string
}{
	"schematic": {fixtures: []string{maps + "lisbon-metro.toml", maps + "porto.toml", maps + "mts.toml", maps + "prague-metro.toml", maps + "cp-porto.toml"}},
	"flowline":  {fixtures: []string{maps + "lisbon-metro.toml", maps + "porto.toml", maps + "prague-metro.toml", maps + "toronto-streetcar.toml"}},
	"gridline":  {fixtures: []string{maps + "lisbon-metro.toml", maps + "porto.toml", maps + "prague-metro.toml", maps + "mts.toml"}},
	"mainline":  {fixtures: []string{maps + "cp.toml", maps + "norway-rail.toml", maps + "interurban.toml"}},
	"technical": {fixtures: []string{dots + "tcp-states.dot", dots + "go-nethttp.dot", dots + "inqwire-packages.dot", dots + "arch-git-deps.dot"}},
	"pocket-guide": {target: pocket, fixtures: []string{
		maps + "mts.toml", maps + "lisbon-metro.toml", maps + "porto.toml", maps + "cp.toml",
		maps + "interurban.toml", maps + "lisbon-suburban.toml", maps + "lisbon-suburban-ferries.toml",
		maps + "aml.toml", "maplang/testdata/aml-boxes.toml", maps + "amp.toml", maps + "cp-porto.toml"}},
}

func TestShippedSheetsHold(t *testing.T) {
	for _, name := range style.Names() {
		tg, ok := sheetTargets[name]
		if name == "base" {
			continue
		}
		if !ok {
			t.Errorf("shipped sheet %s has no targets in sheetTargets", name)
			continue
		}
		sh, err := style.Resolve(name, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(sh.Asserts) == 0 {
			t.Errorf("%s asserts nothing", name)
		}
		mine := map[string]bool{}
		for _, a := range sh.Asserts {
			mine[a] = true
		}
		for _, f := range tg.fixtures {
			t.Run(name+"/"+filepath.Base(f), func(t *testing.T) {
				if testing.Short() && heavy(f) {
					t.Skip("heavy fixture")
				}
				src, err := os.ReadFile(f)
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(f, ".dot") {
					gvMu.Lock()
					defer gvMu.Unlock()
				}
				r, err := inqwire.Draw(context.Background(), src, inqwire.Options{DOT: gv.Engine{}, Target: tg.target, Style: sh})
				if err != nil {
					t.Fatal(err)
				}
				seen := 0
				for _, o := range r.Assertions {
					if !mine[o.Source] {
						continue
					}
					seen++
					if !o.OK {
						for _, p := range o.Problems {
							t.Errorf("%s: %s", o.Source, p.Message)
						}
					}
				}
				if seen < len(sh.Asserts) {
					t.Errorf("only %d of the sheet's %d assertions were checked", seen, len(sh.Asserts))
				}
			})
		}
	}
}

// Sheets attach to a drawing every way docs/STYLES.md names: [map]
// style, a DOT graph's style attribute (beside Graphviz's own style
// words on clusters), and Options.Style from sheet bytes; the sheet's
// assertions show among the drawing's outcomes.
func TestSheetAttaches(t *testing.T) {
	has := func(r *inqwire.Result, src string) bool {
		for _, o := range r.Assertions {
			if o.Source == src {
				return true
			}
		}
		return false
	}
	draw := func(src string, opt inqwire.Options) *inqwire.Result {
		t.Helper()
		opt.DOT = gv.Engine{}
		gvMu.Lock()
		defer gvMu.Unlock()
		r, err := inqwire.Draw(context.Background(), []byte(src), opt)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	mapSrc := `[map]
style = "gridline"
width = 300
height = 200

[line.a]
name = "A"
colour = "#c00"
stations = ["x", "y", "z"]

[station.x]
name = "Ex"
at = [0, 0]

[station.y]
name = "Why"
at = [1, 0]

[station.z]
name = "Zed"
at = [2, 1]
`
	if r := draw(mapSrc, inqwire.Options{}); !has(r, "markers:station=dot") {
		t.Errorf("[map] style: gridline's assertions not checked: %v", r.Assertions)
	}
	dotSrc := `digraph g { style = "technical"; subgraph cluster_a { style = filled; a -> b } b -> c }`
	r := draw(dotSrc, inqwire.Options{})
	if len(r.Assertions) == 0 {
		t.Errorf("DOT style: technical's assertions not checked")
	}
	for _, p := range r.Problems {
		if p.Severity == check.Error {
			t.Errorf("DOT style: %s %s", p.Code, p.Message)
		}
	}
	own, err := style.Parse([]byte("[style]\nname = \"mine\"\n[style.asserts]\nall = [\"labels:horizontal\"]\n[rule.edge]\ncolour = \"#336\"\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := draw(dotSrc, inqwire.Options{Style: own}); !has(r, "labels:horizontal") {
		t.Errorf("Options.Style: the sheet's assertion not checked")
	}
	// A sheet file the map names, found through the host's Lookup.
	fsys := fstest.MapFS{"mine.toml": {Data: []byte("[style]\nextends = \"gridline\"\n[style.asserts]\nall = [\"labels:horizontal\"]\n")}}
	fileSrc := strings.Replace(mapSrc, `style = "gridline"`, `style = "mine.toml"`, 1)
	if r := draw(fileSrc, inqwire.Options{Lookup: style.FSLookup(fsys)}); !has(r, "labels:horizontal") || !has(r, "markers:station=dot") {
		t.Errorf("[map] style file: its and gridline's assertions not checked: %v", r.Assertions)
	}
	// A host's sheet wins over the source's.
	if r := draw(mapSrc, inqwire.Options{Style: own}); has(r, "markers:station=dot") || !has(r, "labels:horizontal") {
		t.Errorf("Options.Style does not replace [map] style: %v", r.Assertions)
	}
}

// The orthogonal and hexalinear angle sets run through the octilinear
// machinery: drawn in each, the metro maps' lines keep to the set.
func TestAngleSets(t *testing.T) {
	for _, set := range []string{"orthogonal", "hexalinear"} {
		src := "[style]\nname = \"t\"\n[style.asserts]\nall = [\"angles-in:" + set + ":not=ferry\"]\n[rule.\"*\"]\nangles = \"" + set + "\"\n"
		sh, err := style.Parse([]byte(src), nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{maps + "porto.toml", maps + "prague-metro.toml", maps + "lisbon-metro.toml"} {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			r, err := inqwire.Draw(context.Background(), b, inqwire.Options{Format: inqwire.Map, Style: sh})
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range r.Problems {
				if p.Code == check.CodeAssertFailed && strings.Contains(p.Message, "angles") {
					t.Errorf("%s in %s: %s", filepath.Base(f), set, p.Message)
				}
			}
		}
	}
}

package gv_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/gv"
)

// dot.NamedSheet, which reads tokens only, names the sheet Graphviz's
// own reading names (gv.Parse's StyleSheet): on every DOT fixture and
// on sources made to mislead it (a cluster's style, the name in a
// comment, a quoted string or an HTML label, graph [style = …], the
// style set twice, node and edge lists, # lines, joined strings).
func TestNamedSheetAgreesWithGraphviz(t *testing.T) {
	srcs := map[string]string{
		"root":           `digraph { style = "pocket-guide"; a -> b }`,
		"graph list":     `digraph G { graph [rankdir=LR, style="technical"]; a -> b }`,
		"twice":          `digraph { style = "a.toml"; a; style = "technical" }`,
		"list then stmt": `digraph { graph [style="a.toml"]; style=technical }`,
		"cluster":        `digraph { subgraph cluster_x { style = "dependencies"; a } b }`,
		"cluster list":   `digraph { subgraph cluster_x { graph [style = "dependencies"] a } b }`,
		"anonymous":      `digraph { { style = technical; a } b }`,
		"graphviz words": `digraph { style = "filled,rounded"; subgraph cluster_x { a } }`,
		"node list":      `digraph { node [style=filled]; edge [style="pocket-guide"]; a [style=technical] }`,
		"edge attr":      `digraph { a -> b [style = "technical"] }`,
		"comment":        "digraph {\n // style = technical\n /* style = \"pocket-guide\" */ a }",
		"hash line":      "digraph {\n# style = technical\n a }",
		"quoted":         `digraph { a [label="style = technical"]; b }`,
		"html":           `digraph { a [label=<<b>style = technical</b>>]; b }`,
		"joined":         `digraph { style = "pocket-" + "guide"; a }`,
		"escaped quote":  `digraph { a [label="x\" style=technical"]; style = "schematic" }`,
		"strict named":   `strict graph "my graph" { style = mainline; a -- b }`,
		"keyword case":   `DiGraph { Graph [style = "technical"] a }`,
		"after subgraph": `digraph { subgraph s { a } style = "a/b.toml" }`,
		"edge subgraph":  `digraph { a -> { b c } [style = "technical"]; d }`,
		"numbers":        `digraph { a [width=-1.5]; style = .5; b }`,
		"none":           `graph { a -- b }`,
	}
	files, _ := filepath.Glob("testdata/diagrams/*.dot")
	files = append(files, "testdata/flow.dot")
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		srcs[filepath.Base(f)] = string(b)
	}
	for name, src := range srcs {
		s, err := gv.Parse(context.Background(), []byte(src))
		if err != nil {
			t.Errorf("%s: Graphviz: %v", name, err)
			continue
		}
		got, err := dot.NamedSheet([]byte(src))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got != s.StyleSheet {
			t.Errorf("%s: NamedSheet %q, Graphviz reads %q", name, got, s.StyleSheet)
		}
	}
	if _, err := dot.NamedSheet([]byte("[map]\ntitle = \"x\"\n")); err == nil {
		t.Error("a map read as DOT")
	}
}

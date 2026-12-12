package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
)

func TestRender(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "g.dot")
	if err := os.WriteFile(in, []byte(`digraph g { a -> b [label="x"] }`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"render", in, "-o", filepath.Join(dir, "g.svg")}, nil, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	b, err := os.ReadFile(filepath.Join(dir, "g.svg"))
	if err != nil || !bytes.Contains(b, []byte(">x</text>")) {
		t.Errorf("svg not written or lacks the label: %v", err)
	}
	if code := run([]string{"render", "-", "-o", "-"}, strings.NewReader(`graph g { a -- b }`), &out, &errb); code != 0 || !bytes.Contains(out.Bytes(), []byte("<svg")) {
		t.Errorf("stdin to stdout: exit %d", code)
	}
	out.Reset()
	if code := run([]string{"render", in, "-o", filepath.Join(dir, "out.dot")}, nil, &out, &errb); code != 0 {
		t.Fatalf("dot out: exit %d", code)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "out.dot")); !bytes.Contains(b, []byte("pos=")) {
		t.Error("laid-out DOT has no positions")
	}
}

func TestCheck(t *testing.T) {
	var out, errb bytes.Buffer
	good := `graph g { assert="exists:a"; a -- b }`
	if code := run([]string{"check", "-"}, strings.NewReader(good), &out, &errb); code != 0 {
		t.Errorf("good graph: exit %d: %s%s", code, out.String(), errb.String())
	}
	out.Reset()
	bad := `graph g { assert="exists:zz"; a -- b }`
	if code := run([]string{"check", "--json", "-"}, strings.NewReader(bad), &out, &errb); code != 1 {
		t.Errorf("bad graph: exit %d, want 1", code)
	}
	var ps []check.Problem
	if err := json.Unmarshal(out.Bytes(), &ps); err != nil || len(ps) == 0 || ps[0].Code != check.CodeAssertFailed {
		t.Errorf("json: %v %v", err, ps)
	}
	if code := run([]string{"check", "-"}, strings.NewReader("graph {"), &out, &errb); code != 2 {
		t.Errorf("broken input: exit %d, want 2", code)
	}
	if code := run([]string{"frob"}, nil, &out, &errb); code != 2 {
		t.Errorf("unknown command: exit %d", code)
	}
}

func TestMaps(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "m.toml")
	src := `
[map]
assert = ["exists:B", "terminus:x:C"]
[station.a]
name = "A"
at = [-9.0, 38.0]
[station.b]
name = "B"
at = [-8.9, 38.05]
[station.c]
name = "C"
at = [-8.8, 38.0]
[line.x]
stations = ["a", "b", "c"]
`
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errb bytes.Buffer
	if code := run([]string{"render", in}, nil, &out, &errb); code != 0 {
		t.Fatalf("render: exit %d: %s", code, errb.String())
	}
	if b, err := os.ReadFile(filepath.Join(dir, "m.svg")); err != nil || !bytes.Contains(b, []byte(">B</text>")) {
		t.Errorf("map svg not written or lacks a station name: %v", err)
	}
	if code := run([]string{"render", in, "-o", filepath.Join(dir, "back.toml")}, nil, &out, &errb); code != 0 {
		t.Fatalf("toml out: exit %d: %s", code, errb.String())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "back.toml")); !bytes.Contains(b, []byte("[line.x]")) {
		t.Error("the map written back lacks its line")
	}
	if code := run([]string{"check", in}, nil, &out, &errb); code != 0 {
		t.Errorf("check: exit %d: %s", code, out.String())
	}
	out.Reset()
	bad := strings.Replace(src, "terminus:x:C", "terminus:x:B", 1)
	if code := run([]string{"check", "--format", "map", "-"}, strings.NewReader(bad), &out, &errb); code != 1 || !strings.Contains(out.String(), "assert_failed") {
		t.Errorf("bad map from stdin: exit %d: %s", code, out.String())
	}
	if code := run([]string{"render", "--format", "svg", in}, nil, &out, &errb); code != 2 {
		t.Errorf("unknown format: exit %d, want 2", code)
	}
}

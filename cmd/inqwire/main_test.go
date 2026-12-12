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

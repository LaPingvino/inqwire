package inqwire_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The core packages must not pull in Graphviz (or anything outside the
// standard library and this module); only gv and the command may.
func TestCoreStaysLight(t *testing.T) {
	core := []string{"./geom", "./scene", "./text", "./label", "./check", "./svg", "./dot", "./metro"}
	out, err := exec.Command("go", append([]string{"list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}"}, core...)...).Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, p := range strings.Fields(string(out)) {
		if !strings.HasPrefix(p, "github.com/LaPingvino/inqwire/") {
			t.Errorf("core depends on %s", p)
		}
	}
}

// The map language adds one dependency, a TOML parser (pure Go).
func TestMaplangDeps(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./maplang").Output()
	if err != nil {
		t.Skipf("go list: %v", err)
	}
	for _, p := range strings.Fields(string(out)) {
		if !strings.HasPrefix(p, "github.com/LaPingvino/inqwire/") && !strings.HasPrefix(p, "github.com/BurntSushi/toml") {
			t.Errorf("maplang depends on %s", p)
		}
	}
}

package inqwire_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The core packages must not pull in Graphviz (or anything outside the
// standard library and this module); only gv and the command may.
func TestCoreStaysLight(t *testing.T) {
	core := []string{"./geom", "./scene", "./text", "./label", "./check", "./svg", "./dot"}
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

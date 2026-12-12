package maplang_test

import (
	"bytes"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/maplang"
)

func readFixture(t *testing.T) []byte {
	t.Helper()
	src, err := os.ReadFile("testdata/lisbon.toml")
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// Reading what Write writes gives the same scene and options, and
// writing that again gives the same bytes.
func TestRoundTrip(t *testing.T) {
	m1, err := maplang.Read(readFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	out1 := maplang.Write(m1)
	m2, err := maplang.Read(out1)
	if err != nil {
		t.Fatalf("reading the written map: %v\n%s", err, out1)
	}
	if !reflect.DeepEqual(m1.Scene, m2.Scene) {
		t.Error("the scene changed in a round trip")
		for i := range m1.Scene.Nodes {
			if i < len(m2.Scene.Nodes) && !reflect.DeepEqual(m1.Scene.Nodes[i], m2.Scene.Nodes[i]) {
				t.Errorf("node %s: %+v vs %+v", m1.Scene.Nodes[i].ID, *m1.Scene.Nodes[i], *m2.Scene.Nodes[i])
				break
			}
		}
		if !reflect.DeepEqual(m1.Scene.Assertions, m2.Scene.Assertions) {
			t.Errorf("assertions: %v vs %v", m1.Scene.Assertions, m2.Scene.Assertions)
		}
	}
	if !reflect.DeepEqual(m1.Layout, m2.Layout) {
		t.Errorf("layout options changed: %+v vs %+v", m1.Layout, m2.Layout)
	}
	if out2 := maplang.Write(m2); !bytes.Equal(out1, out2) {
		t.Error("writing twice gives different bytes")
	}
}

func TestReadErrors(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"[stations.a]\n", "unknown section"},
		{"[station.a]\nat = [-9, 38]\ncolor = \"red\"\nfoo = 1\n", "station.a.foo: unknown key"},
		{"[station.a]\nat = [-9]\n", "station.a.at"},
		{"[station.a]\nat = [200, 38]\n", "longitude, latitude"},
		{"[line.x]\nstations = [\"a\"]\n", "at least two stations"},
		{"[line.x]\nstations = [\"a\", \"a\"]\n", "follows itself"},
		{"[hub.h]\nstations = [\"a\", \"b\"]\n", "no station"},
		{"[map]\nexpand = { centre = \"Nowhere\" }\n", "no station \"Nowhere\""},
		{"[map]\nlayout = \"wobbly\"\n", "map.layout"},
		{"[water.w]\nname = \"W\"\n", "needs a ring"},
		{"[station.a]\nname = \"A\\nB\"\n", "one line"},
		{"[line.x]\ndash = \"a b\"\nstations = [\"p\", \"q\"]\n", "dash pattern"},
	} {
		_, err := maplang.Read([]byte(c.src))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want an error with %q", c.src, err, c.want)
		}
	}
}

func TestReadScopesAndLookups(t *testing.T) {
	m, err := maplang.Read(readFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	s := m.Scene
	has := map[string]bool{}
	for _, a := range s.Assertions {
		has[a.Source] = true
	}
	for _, want := range []string{"not-via:fertagus:Rossio", "only:cacilhas:mts,ferry", "connects:pragal",
		"terminus:azambuja:Azambuja", "water:Mar da Palha", "legend"} {
		if !has[want] {
			t.Errorf("assertion %q missing", want)
		}
	}
	if l := s.Line("alges"); l == nil || l.Mode != "ferry" || l.Class != "trial" {
		t.Errorf("the Algés boat should be a ferry in class trial: %+v", l)
	}
	if n := s.Node("pragal"); n == nil || n.XLabel != nil {
		t.Error("a hub member without a name has no label of its own")
	}
	if n := s.Node("cacilhas"); n == nil || n.XLabel.Text != "Cacilhas\nferry · MTS only" || len(n.XLabel.Hint.Prefer) != 2 {
		t.Errorf("Cacilhas' label: %+v", n.XLabel)
	}
	if n := s.Node("oriente"); !strings.Contains(n.Class, "interchange") {
		t.Error("Oriente, on three lines, is an interchange")
	}
	var features []string
	for _, a := range s.Areas {
		if a.Part == "tejo" {
			features = append(features, a.Name)
		}
	}
	if strings.Join(features, "|") != "Mar da Palha|Baía do Seixal|Atlantic Ocean|Barreiro peninsula" {
		t.Errorf("features out of file order: %v", features)
	}
}

// A station without a position is put between its neighbours; a line
// may name stations by name, creating them.
func TestImplicitStations(t *testing.T) {
	m, err := maplang.Read([]byte(`
[station.a]
at = [-9.0, 38.0]
[station.c]
at = [-8.0, 38.0]
[line.x]
stations = ["a", "Bee Halt", "c"]
`))
	if err != nil {
		t.Fatal(err)
	}
	if n := m.Scene.Node("bee-halt"); n == nil || n.XLabel.Text != "Bee Halt" {
		t.Fatalf("implicit station: %+v", n)
	}
	d, err := maplang.DrawMap(m, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := d.Scene.Node("a").Pos, d.Scene.Node("bee-halt").Pos, d.Scene.Node("c").Pos
	if !(a.X < b.X && b.X < c.X) {
		t.Errorf("Bee Halt should lie between a and c: %v %v %v", a, b, c)
	}
}

package maplang_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/maplang"
)

// validMap is a small map with a station that can be moved and a water
// ring that can be replaced.
func validMap(odd, ring string) []byte {
	var b strings.Builder
	b.WriteString("[map]\ntitle = \"V\"\n")
	var ids []string
	for i := 0; i < 6; i++ {
		fmt.Fprintf(&b, "[station.s%d]\nname = \"S%d\"\nat = [%.3f, %.3f]\n", i, i, 9.70+float64(i)*0.01, 47.55+float64(i%2)*0.01)
		ids = append(ids, fmt.Sprintf("%q", fmt.Sprintf("s%d", i)))
	}
	fmt.Fprintf(&b, "[station.odd]\nname = \"Odd\"\nat = %s\n", odd)
	ids = append(ids, `"odd"`)
	fmt.Fprintf(&b, "[line.l]\nname = \"L\"\ncolour = \"#0057A8\"\nstations = [%s]\n", strings.Join(ids, ", "))
	if ring != "" {
		fmt.Fprintf(&b, "[water.lake]\nname = \"Lake\"\nring = %s\n", ring)
	}
	return []byte(b.String())
}

func problemCodes(t *testing.T, src []byte) map[string]string {
	t.Helper()
	d, err := maplang.Draw(src, maplang.Options{})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, p := range d.Problems {
		out[p.Code] = p.Message
	}
	return out
}

func TestValidateInput(t *testing.T) {
	if got := problemCodes(t, validMap("[9.76, 47.56]", "[[9.60, 47.40], [9.65, 47.40], [9.65, 47.45], [9.60, 47.45]]")); got[check.CodeGeoSwapped] != "" ||
		got[check.CodeStationFarOut] != "" || got[check.CodeRingSelfCross] != "" || got[check.CodeRingSelfTouch] != "" {
		t.Errorf("a clean map: %v", got)
	}
	if m := problemCodes(t, validMap("[47.56, 9.76]", ""))[check.CodeGeoSwapped]; !strings.Contains(m, "at = [9.76, 47.56]") {
		t.Errorf("swapped: %q", m)
	}
	if m := problemCodes(t, validMap("[11.5, 48.1]", ""))[check.CodeStationFarOut]; m == "" {
		t.Error("a station 150 km off passed")
	}
	if m := problemCodes(t, validMap("[9.76, 47.56]", "[[9.60, 47.40], [9.65, 47.45], [9.65, 47.40], [9.60, 47.45]]"))[check.CodeRingSelfCross]; m == "" {
		t.Error("a bow-tie ring passed")
	}
	if m := problemCodes(t, validMap("[9.76, 47.56]", "[[9.60, 47.40], [9.70, 47.40], [9.65, 47.40], [9.65, 47.45]]"))[check.CodeRingSelfTouch]; m == "" {
		t.Error("a ring back along its own edge passed")
	}
	if m := problemCodes(t, validMap("[9.76, 47.56]", "[[9.60, 47.40], [9.65, 47.40], [9.60, 47.40]]"))[check.CodeRingDegenerate]; m == "" {
		t.Error("a ring of two points passed")
	}
	if m := problemCodes(t, validMap("[9.76, 47.56]", "[[9.6, 47.5], [9.9, 47.5], [9.9, 47.7], [9.6, 47.7]]"))[check.CodeRingCoversStations]; m == "" {
		t.Error("a lake over the whole town passed")
	}
	if _, err := maplang.Read(validMap("[47.56, 99.76]", "")); err == nil || !strings.Contains(err.Error(), "[99.76, 47.56] is") {
		t.Errorf("off the globe: %v", err)
	}
}

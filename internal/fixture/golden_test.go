package fixture

import "testing"

func TestSameSVG(t *testing.T) {
	a := []byte(`<path d="M1.25,3 L4.5,6"/>`)
	for _, c := range []struct {
		b    string
		same bool
	}{
		{`<path d="M1.25,3 L4.5,6"/>`, true},
		{`<path d="M1.26,3 L4.49,6"/>`, true}, // last digit: another FPU
		{`<path d="M1.5,3 L4.5,6"/>`, false},
		{`<path d="M1.25,3 L4.5,6 L7,8"/>`, false},
		{`<rect d="M1.25,3 L4.5,6"/>`, false},
	} {
		if got := SameSVG(a, []byte(c.b)); got != c.same {
			t.Errorf("%s: %v", c.b, got)
		}
	}
}

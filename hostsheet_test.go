package inqwire_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
)

func parseSheet(t *testing.T, src string) *style.Sheet {
	t.Helper()
	sh, err := style.Parse([]byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	return sh
}

// The host's fit wins over the sheet's: a sheet that fits by width
// takes the target's height as its most (a frame takes it as its box)
// unless the host says frame (and the reverse), and Result.Sheet says
// the fit taken.
func TestHostFitWins(t *testing.T) {
	src, err := os.ReadFile(dots + "tcp-states.dot")
	if err != nil {
		t.Fatal(err)
	}
	byWidth := parseSheet(t, "[style]\nname = \"w\"\n[style.fit]\nfit = \"width\"\n")
	box := scene.Target{Width: 300, Height: 120, Class: scene.Pocket}
	draw := func(fit string, sh *style.Sheet, t0 scene.Target) *inqwire.Result {
		t.Helper()
		r, err := inqwire.Draw(context.Background(), src, inqwire.Options{DOT: gv.Engine{}, Target: t0, Style: sh, Fit: fit})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := draw("", byWidth, box); r.Size.PrintHeight > 120+1e-9 || r.Fit.MaxHeight != 120 || r.Sheet.Fit != inqwire.FitWidth {
		t.Errorf("the sheet's fit: %v × %v pt, fit %q, %v", r.Size.PrintWidth, r.Size.PrintHeight, r.Sheet.Fit, r.Fit)
	}
	if r := draw(inqwire.FitFrame, byWidth, box); r.Size.PrintHeight > 120+1e-9 || r.Fit.MaxHeight != 0 || r.Sheet.Fit != inqwire.FitFrame {
		t.Errorf("the host's frame: %v × %v pt, fit %q", r.Size.PrintWidth, r.Size.PrintHeight, r.Sheet.Fit)
	}
	free := box
	free.Height = 0
	if r := draw(inqwire.FitWidth, nil, free); r.Size.PrintHeight <= 120+1e-9 || r.Fit.MaxHeight != 0 {
		t.Errorf("the host's width, no height: %v × %v pt", r.Size.PrintWidth, r.Size.PrintHeight)
	}
	if _, err := inqwire.Draw(context.Background(), src, inqwire.Options{DOT: gv.Engine{}, Fit: "sideways"}); err == nil {
		t.Error("an unknown fit was taken")
	}
}

// A default sheet applies only when the source names none and the host
// gives no sheet: the source's own wins over it, the host's over both;
// SheetFor says the same before drawing. A sheet the source names that
// cannot be found draws in none, with style_unresolved, not the
// default.
func TestDefaultStyle(t *testing.T) {
	ctx := context.Background()
	house := parseSheet(t, "[style]\nname = \"house\"\n[style.asserts]\nall = [\"min-type:4.25\"]\n")
	host := parseSheet(t, "[style]\nname = \"host\"\n")
	named := strings.Replace(smallMap, "[map]\n", "[map]\nstyle = \"gridline\"\n", 1)
	missing := strings.Replace(smallMap, "[map]\n", "[map]\nstyle = \"nosuch\"\n", 1)
	for _, c := range []struct {
		name, src string
		opt       inqwire.Options
		from      string
		sheet     string
		err       bool
	}{
		{"none named", smallMap, inqwire.Options{DefaultStyle: house}, inqwire.SheetDefault, "house", false},
		{"named", named, inqwire.Options{DefaultStyle: house}, inqwire.SheetSpec, "gridline", false},
		{"host", named, inqwire.Options{DefaultStyle: house, Style: host}, inqwire.SheetHost, "host", false},
		{"missing", missing, inqwire.Options{DefaultStyle: house}, "", "", true},
		{"nothing", smallMap, inqwire.Options{}, "", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := inqwire.Draw(ctx, []byte(c.src), c.opt)
			if err != nil {
				t.Fatal(err)
			}
			u, err := inqwire.SheetFor(ctx, []byte(c.src), c.opt)
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range []inqwire.SheetUse{r.Sheet, u} {
				name := ""
				if x.Sheet != nil {
					name = x.Sheet.Name
				}
				if x.From != c.from || name != c.sheet || (x.Err != nil) != c.err {
					t.Errorf("%+v", x)
				}
			}
			unresolved := false
			for _, p := range r.Problems {
				unresolved = unresolved || p.Code == check.CodeStyleUnresolved
			}
			if unresolved != c.err {
				t.Errorf("style_unresolved %v: %v", unresolved, r.Problems)
			}
			usedHouse := false
			for _, o := range r.Assertions {
				usedHouse = usedHouse || o.Source == "min-type:4.25"
			}
			if usedHouse != (c.from == inqwire.SheetDefault) {
				t.Errorf("the house sheet's assertion checked: %v", usedHouse)
			}
		})
	}
}

// Each assertion outcome says whose it is: the source's, the sheet's or
// the host's, also when they state the same assertion.
func TestAssertionOrigins(t *testing.T) {
	sh := parseSheet(t, "[style]\nname = \"s\"\n[style.asserts]\nall = [\"legend:r\", \"labels:horizontal\"]\n")
	r, err := inqwire.Draw(context.Background(), []byte(smallMap), inqwire.Options{Style: sh, Assert: []string{"legend:r"}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range r.Assertions {
		got = append(got, o.Origin+" "+o.Source)
	}
	want := "spec legend:r, sheet legend:r, sheet labels:horizontal, host legend:r"
	if strings.Join(got, ", ") != want {
		t.Errorf("origins %q, want %q", strings.Join(got, ", "), want)
	}
	if more := r.Assert("legend:r"); len(more) != 1 || more[0].Origin != scene.OriginHost {
		t.Errorf("Result.Assert: %+v", more)
	}
}

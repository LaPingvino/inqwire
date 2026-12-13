// Command sheet draws every fixture, maps and DOT diagrams, and puts
// them side by side on one contact sheet, so a change to a layout or
// labelling rule is judged on the whole set, not on one drawing:
//
//	go run ./internal/sheet -o DIR                  # pocket: 300 pt, DIR/NAME.svg, DIR/sheet.svg
//	go run ./internal/sheet -o DIR -w 800 -size page -cols 3
//	go run ./internal/sheet -o DIR -size none       # as written, scaled to the cell
//	go run ./internal/sheet -o DIR -style pocket-guide   # every drawing in a style sheet
//	go run ./internal/sheet -o DIR -w 252 -h 391 -fit frame   # fitted to a column's box
//	go run ./internal/sheet -o DIR -each-style -cols 6 maplang/testdata/maps/porto.toml
//	                                                # one map in every shipped sheet
//	rsvg-convert DIR/sheet.svg -o sheet.png
//
// Each drawing is made for its cell (inqwire.Options.Target, width -w
// and class -size): a map is laid out at that size with the class's
// type, a diagram scaled into it; it is shown at the size it prints,
// in a dashed cell.
//
// It also prints each map's problems (code and subject), the same list
// the set test keeps in maplang/testdata/maps/problems.txt, and its
// crowded centre's metrics (check.CentreOf).
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
	"github.com/LaPingvino/inqwire/svg"
)

func main() {
	out := flag.String("o", "sheet", "output folder")
	width := flag.Float64("w", 300, "width of each map on the sheet, in pixels")
	cols := flag.Int("cols", 5, "maps per row")
	class := flag.String("size", "pocket", "size class drawn for: pocket, page, poster, or none for the source's own size")
	sheetName := flag.String("style", "", "draw in this shipped style sheet")
	each := flag.Bool("each-style", false, "draw each file in no sheet and in every shipped sheet")
	why := flag.Bool("why", false, "print the message of every error")
	router := flag.String("router", "", "edge-router for DOT diagrams: graphviz, inqwire or repair (on top of -style)")
	routing := flag.String("routing", "", "edge-routing for DOT diagrams: spline, polyline, orthogonal (on top of -style)")
	bundle := flag.Bool("bundle", false, "edge-bundle for DOT diagrams (on top of -style)")
	rule := flag.String("rule", "", "a property line for every drawing, e.g. 'label-rule = \"along\"' (on top of -style)")
	height := flag.Float64("h", 0, "height of the frame each drawing is fitted to, in points (0: none); with -fit width, the most it may take")
	fit := flag.String("fit", "", "fit: frame, width or content (inqwire.Options.Fit; \"\" the sheet's)")
	flag.Parse()
	files := flag.Args()
	if len(files) == 0 {
		files = fixtures()
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	type cell struct {
		name  string
		inner []byte
		vb    [4]float64
		w, h  float64 // as shown
		probs []check.Problem
	}
	var cells []cell
	seen := map[string]bool{}
	type job struct{ file, sheet string }
	var jobs []job
	for _, f := range files {
		if *each {
			jobs = append(jobs, job{f, ""})
			for _, n := range style.Names() {
				if n != "base" {
					jobs = append(jobs, job{f, n})
				}
			}
			continue
		}
		jobs = append(jobs, job{f, *sheetName})
	}
	for _, j := range jobs {
		f := j.file
		src, err := os.ReadFile(f)
		if err != nil {
			fail(err)
		}
		var target scene.Target
		if *class != "none" {
			target = scene.Target{Width: *width, Height: *height, Class: scene.SizeClass(*class)}
		}
		var sh *style.Sheet
		if j.sheet != "" {
			if sh, err = style.Resolve(j.sheet, nil); err != nil {
				fail(err)
			}
		}
		if *router != "" || *routing != "" || *bundle || *rule != "" {
			if sh, err = routingSheet(j.sheet, *router, *routing, *bundle, *rule); err != nil {
				fail(err)
			}
		}
		sc, probs, err := draw(f, src, target, sh, *fit)
		if err != nil {
			fail(fmt.Errorf("%s: %w", f, err))
		}
		name := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(f), ".toml"), ".dot")
		if *each {
			name += "-" + orNone(j.sheet)
		}
		if seen[name] {
			name = filepath.Base(filepath.Dir(f)) + "-" + name
		}
		seen[name] = true
		b := svg.Bytes(sc, svg.Options{Background: "white"})
		if err := os.WriteFile(filepath.Join(*out, name+".svg"), b, 0o644); err != nil {
			fail(err)
		}
		vb := size(b)
		pw, ph := printed(b)
		if pw <= 0 || pw > *width {
			pw, ph = *width, vb[3]**width/vb[2]
		}
		cells = append(cells, cell{name, b, vb, pw, ph, probs})
		fmt.Printf("== %s\n", name)
		fmt.Printf("  crossings %d\n", check.Crossings(sc))
		fmt.Printf("  centre %s\n", check.CentreOf(sc, check.Options{}))
		for _, p := range probs {
			if p.Code == check.CodeFit || (*why && p.Severity == check.Error) {
				fmt.Printf("  %s %s %s: %s\n", p.Severity, p.Code, p.Subject, p.Message)
				continue
			}
			fmt.Printf("  %s %s %s\n", p.Severity, p.Code, p.Subject)
		}
	}
	// The sheet: each drawing at its printed size (the SVG's root width
	// and height), scaled down to the cell when larger, a caption under
	// it.
	const gap, capH = 12.0, 16.0
	var buf bytes.Buffer
	rowH := map[int]float64{}
	for i, c := range cells {
		r := i / *cols
		rowH[r] = max(rowH[r], c.h)
	}
	totalH := gap
	rows := (len(cells) + *cols - 1) / *cols
	for r := 0; r < rows; r++ {
		totalH += rowH[r] + capH + gap
	}
	totalW := gap + float64(*cols)*(*width+gap)
	fmt.Fprintf(&buf, `<svg xmlns="http://www.w3.org/2000/svg" width="%.0f" height="%.0f" viewBox="0 0 %.0f %.0f">`+"\n", totalW, totalH, totalW, totalH)
	fmt.Fprintf(&buf, `<rect width="100%%" height="100%%" fill="#eee"/>`+"\n")
	y := gap
	for r := 0; r < rows; r++ {
		for k := 0; k < *cols; k++ {
			i := r**cols + k
			if i >= len(cells) {
				break
			}
			c := cells[i]
			x := gap + float64(k)*(*width+gap)
			fmt.Fprintf(&buf, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="none" stroke="#bbb" stroke-dasharray="2 2"/>`, x, y, *width, rowH[r])
			fmt.Fprintf(&buf, `<svg x="%.1f" y="%.1f" width="%.1f" height="%.1f" viewBox="%g %g %g %g">`, x, y, c.w, c.h, c.vb[0], c.vb[1], c.vb[2], c.vb[3])
			buf.Write(prefixIDs(body(c.inner), c.name+"-"))
			buf.WriteString("</svg>\n")
			warn, errs := 0, 0
			for _, p := range c.probs {
				switch p.Severity {
				case check.Error:
					errs++
				case check.Warning:
					warn++
				}
			}
			fmt.Fprintf(&buf, `<text x="%.1f" y="%.1f" font-family="sans-serif" font-size="11">%s: %d errors, %d warnings</text>`+"\n",
				x, y+rowH[r]+capH-4, c.name, errs, warn)
		}
		y += rowH[r] + capH + gap
	}
	buf.WriteString("</svg>\n")
	if err := os.WriteFile(filepath.Join(*out, "sheet.svg"), buf.Bytes(), 0o644); err != nil {
		fail(err)
	}
}

// draw runs a map (.toml) or a DOT diagram through the embedding API,
// as a host would.
func orNone(s string) string {
	if s == "" {
		return "no-sheet"
	}
	return s
}

func draw(f string, src []byte, t scene.Target, sh *style.Sheet, fit string) (*scene.Scene, []check.Problem, error) {
	format := inqwire.Map
	if strings.EqualFold(filepath.Ext(f), ".dot") || strings.EqualFold(filepath.Ext(f), ".gv") {
		format = inqwire.DOT
	}
	r, err := inqwire.Draw(context.Background(), src, inqwire.Options{Format: format, Target: t, DOT: gv.Engine{}, Style: sh, Fit: fit,
		Lookup: style.FSLookup(os.DirFS(filepath.Dir(f)))})
	if err != nil {
		return nil, nil, err
	}
	return r.Scene, r.Problems, nil
}

// fixtures are the real fixtures: every map in maplang/testdata/maps
// and every diagram in gv/testdata/diagrams, then the synthetic maps
// of maplang/testdata and the area diagrams of maplang/testdata/areas,
// each folder sorted.
func fixtures() []string {
	var out []string
	for _, glob := range []string{"maplang/testdata/maps/*.toml", "gv/testdata/diagrams/*.dot", "maplang/testdata/*.toml", "maplang/testdata/areas/*.toml"} {
		m, _ := filepath.Glob(glob)
		sort.Strings(m)
		out = append(out, m...)
	}
	return out
}

var viewBox = regexp.MustCompile(`viewBox="([-0-9.]+) ([-0-9.]+) ([0-9.]+) ([0-9.]+)"`)

// size is a drawing's viewBox.
func size(b []byte) [4]float64 {
	m := viewBox.FindSubmatch(b)
	if m == nil {
		return [4]float64{0, 0, 100, 100}
	}
	var vb [4]float64
	for i := range vb {
		vb[i], _ = strconv.ParseFloat(string(m[i+1]), 64)
	}
	return vb
}

var rootWH = regexp.MustCompile(`<svg[^>]* width="([0-9.]+)" height="([0-9.]+)"`)

// printed is a drawing's printed size: its root width and height.
func printed(b []byte) (w, h float64) {
	m := rootWH.FindSubmatch(b)
	if m == nil {
		return 0, 0
	}
	w, _ = strconv.ParseFloat(string(m[1]), 64)
	h, _ = strconv.ParseFloat(string(m[2]), 64)
	return w, h
}

// body is what lies inside a drawing's outer <svg> element.
func body(b []byte) []byte {
	i := bytes.Index(b, []byte("<svg"))
	if i < 0 {
		return nil
	}
	j := bytes.IndexByte(b[i:], '>')
	k := bytes.LastIndex(b, []byte("</svg>"))
	if j < 0 || k < 0 {
		return nil
	}
	return b[i+j+1 : k]
}

// prefixIDs gives a drawing's IDs a prefix, so the drawings on one
// sheet do not share a clip path called "canvas".
func prefixIDs(b []byte, p string) []byte {
	for _, r := range [][2]string{{`id="`, `id="` + p}, {`url(#`, `url(#` + p}, {`href="#`, `href="#` + p}} {
		b = bytes.ReplaceAll(b, []byte(r[0]), []byte(r[1]))
	}
	return b
}

// routingSheet is a sheet extending base (or the sheet named) with the
// routing properties given and one more property line.
func routingSheet(base, router, routing string, bundle bool, rule string) (*style.Sheet, error) {
	if base == "" {
		base = "base"
	}
	src := fmt.Sprintf("[style]\nname = \"sheet-routing\"\nextends = %q\n[rule.\"*\"]\n", base)
	if router != "" {
		src += fmt.Sprintf("edge-router = %q\n", router)
	}
	if routing != "" {
		src += fmt.Sprintf("edge-routing = %q\n", routing)
	}
	if bundle {
		src += "edge-bundle = true\n"
	}
	if rule != "" {
		src += rule + "\n"
	}
	return style.Parse([]byte(src), nil)
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "sheet:", err)
	os.Exit(1)
}

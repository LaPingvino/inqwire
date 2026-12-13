// Command inqwire draws and checks diagrams.
//
//	inqwire render in.dot -o out.svg   lay out, place labels, write SVG (or laid-out DOT for .dot/.gv)
//	inqwire render map.toml -o out.svg a map: schematic layout, labels, SVG (or the map back as .toml)
//	inqwire check in.dot [--json]      lay out, place labels, report problems; exit 1 on errors
//	inqwire codes [--json]             list the problem codes
//	inqwire styles                     list the shipped style sheets and every style property
//
// --style NAME|FILE.toml draws in a style sheet (docs/STYLES.md): a
// shipped one by name, or a sheet file; it replaces the one the source
// names ([map] style, a DOT graph's style). Sheet files a source or a
// sheet names are found beside the input.
//
// The input's format comes from its extension (.toml is a map, anything
// else DOT) or from --format map|dot, which standard input needs for a
// map. --engine picks the Graphviz engine for DOT (dot, neato, fdp,
// sfdp, circo, twopi, osage, patchwork). "-" reads standard input or
// writes standard output.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LaPingvino/inqwire"
	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/style"
	"github.com/LaPingvino/inqwire/svg"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `usage:
  inqwire render IN [-o OUT] [--format map|dot] [--engine E]
  inqwire check IN [--json] [--format map|dot] [--engine E]
  inqwire codes [--json]
  inqwire styles
  (render and check take --style NAME|FILE.toml)
`

// run is the whole program; it returns the exit status: 0 fine, 1 the
// check found errors, 2 bad usage or unreadable input.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(stderr)
	out := fs.String("o", "", "output file (default: IN with .svg, or - for standard output)")
	engine := fs.String("engine", "", "Graphviz layout engine")
	asJSON := fs.Bool("json", false, "write problems as JSON")
	format := fs.String("format", "", "input format: map or dot (default: from the extension)")
	sheet := fs.String("style", "", "style sheet: a shipped one's name, or a sheet file (.toml)")
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return 2
		}
		if fs.NArg() == 0 {
			break
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
	switch cmd {
	case "codes":
		if *asJSON {
			return writeJSON(stdout, stderr, check.Codes)
		}
		for _, c := range check.Codes {
			_, _ = fmt.Fprintf(stdout, "%-20s %-8s %s\n", c.Code, c.Severity, c.Means)
		}
		return 0
	case "styles":
		_, _ = fmt.Fprintf(stdout, "shipped sheets: %s\n\n", strings.Join(style.Names(), ", "))
		for _, p := range style.Table() {
			_, _ = fmt.Fprintf(stdout, "%-30s %-6s %-28s %s\n", p.Name, p.Kind, strings.Join(p.On, ","), p.Doc)
		}
		return 0
	case "render", "check":
	case "help", "-h", "--help":
		_, _ = fmt.Fprint(stdout, usage)
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "inqwire: unknown command %q\n%s", cmd, usage)
		return 2
	}
	if len(pos) != 1 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	in := pos[0]
	var src []byte
	var err error
	if in == "-" {
		src, err = io.ReadAll(stdin)
	} else {
		src, err = os.ReadFile(in)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
		return 2
	}
	isMap := *format == "map" || (*format == "" && strings.EqualFold(filepath.Ext(in), ".toml"))
	if *format != "" && *format != "map" && *format != "dot" {
		_, _ = fmt.Fprintf(stderr, "inqwire: unknown format %q (map or dot)\n", *format)
		return 2
	}
	dir := "."
	if in != "-" {
		dir = filepath.Dir(in)
	}
	opt := inqwire.Options{Format: inqwire.DOT, DOT: gv.Engine{Name: *engine}, Lookup: style.FSLookup(os.DirFS(dir))}
	if isMap {
		opt.Format = inqwire.Map
	}
	if *sheet != "" {
		var sh *style.Sheet
		if strings.HasSuffix(*sheet, ".toml") {
			b, err := os.ReadFile(*sheet)
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
				return 2
			}
			sh, err = style.Parse(b, style.FSLookup(os.DirFS(filepath.Dir(*sheet))))
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
				return 2
			}
		} else if sh, err = style.Resolve(*sheet, nil); err != nil {
			_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
			return 2
		}
		opt.Style = sh
	}
	r, err := inqwire.Draw(context.Background(), src, opt)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
		return 2
	}
	d := drawing{scene: r.Scene, problems: r.Problems, isMap: isMap}
	if cmd == "check" {
		if *asJSON {
			ps := d.problems
			if ps == nil {
				ps = []check.Problem{}
			}
			if code := writeJSON(stdout, stderr, ps); code != 0 {
				return code
			}
		} else {
			for _, p := range d.problems {
				_, _ = fmt.Fprintf(stdout, "%s: %s\n", in, p)
			}
		}
		if check.Failed(d.problems) {
			return 1
		}
		return 0
	}

	target := *out
	if target == "" {
		if in == "-" {
			target = "-"
		} else {
			target = strings.TrimSuffix(in, filepath.Ext(in)) + ".svg"
		}
	}
	var data []byte
	switch strings.ToLower(filepath.Ext(target)) {
	case ".dot", ".gv":
		data = dot.Bytes(d.scene, dot.Options{Positions: true})
	case ".toml":
		if !d.isMap {
			_, _ = fmt.Fprintln(stderr, "inqwire: only a map can be written as .toml")
			return 2
		}
		// The map as read, not as laid out.
		m, err := maplang.ReadWith(src, style.FSLookup(os.DirFS(filepath.Dir(in))))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
			return 2
		}
		data = maplang.Write(m)
	default:
		data = svg.Bytes(d.scene, svg.Options{Background: "white"})
	}
	for _, p := range d.problems {
		if p.Code == check.CodeLabelUnplaced {
			_, _ = fmt.Fprintf(stderr, "%s: %s: %s\n", in, p.Subject, p.Message)
		}
	}
	if target == "-" {
		_, err = stdout.Write(data)
	} else {
		err = os.WriteFile(target, data, 0o644)
	}
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
		return 2
	}
	return 0
}

// drawing is what render and check need from either pipeline.
type drawing struct {
	scene    *scene.Scene
	problems []check.Problem
	isMap    bool
}

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
		return 2
	}
	return 0
}

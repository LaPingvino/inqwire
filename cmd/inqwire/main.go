// Command inqwire draws and checks diagrams.
//
//	inqwire render in.dot -o out.svg   lay out, place labels, write SVG (or laid-out DOT for .dot/.gv)
//	inqwire render map.toml -o out.svg a map: schematic layout, labels, SVG (or the map back as .toml)
//	inqwire check in.dot [--json]      lay out, place labels, report problems; exit 1 on errors
//	inqwire codes [--json]             list the problem codes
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

	"github.com/LaPingvino/inqwire/check"
	"github.com/LaPingvino/inqwire/dot"
	"github.com/LaPingvino/inqwire/gv"
	"github.com/LaPingvino/inqwire/label"
	"github.com/LaPingvino/inqwire/maplang"
	"github.com/LaPingvino/inqwire/scene"
	"github.com/LaPingvino/inqwire/svg"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `usage:
  inqwire render IN [-o OUT] [--format map|dot] [--engine E]
  inqwire check IN [--json] [--format map|dot] [--engine E]
  inqwire codes [--json]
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
	var d drawing
	if isMap {
		md, err := maplang.Draw(src, maplang.Options{})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
			return 2
		}
		d = drawing{scene: md.Scene, problems: md.Problems, unplaced: md.Solve.Unplaced, isMap: true}
	} else {
		gd, err := gv.Draw(context.Background(), src, gv.Options{Engine: *engine})
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
			return 2
		}
		d = drawing{scene: gd.Scene, problems: gd.Problems, unplaced: gd.Solve.Unplaced}
	}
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
		m, err := maplang.Read(src)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
			return 2
		}
		data = maplang.Write(m)
	default:
		data = svg.Bytes(d.scene, svg.Options{Background: "white"})
	}
	for _, u := range d.unplaced {
		_, _ = fmt.Fprintf(stderr, "%s: %s: no free position (still collides with %s)\n", in, u.Name, u.Reason)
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
	unplaced []label.Unplaced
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

// Command inqwire draws and checks diagrams.
//
//	inqwire render in.dot -o out.svg   lay out, place labels, write SVG (or laid-out DOT for .dot/.gv)
//	inqwire check in.dot [--json]      lay out, place labels, report problems; exit 1 on errors
//	inqwire codes [--json]             list the problem codes
//
// Both take --engine (dot, neato, fdp, sfdp, circo, twopi, osage,
// patchwork). "-" reads standard input or writes standard output.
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
	"github.com/LaPingvino/inqwire/svg"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `usage:
  inqwire render IN [-o OUT] [--engine E]
  inqwire check IN [--json] [--engine E]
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
	d, err := gv.Draw(context.Background(), src, gv.Options{Engine: *engine})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %s: %v\n", in, err)
		return 2
	}
	if cmd == "check" {
		if *asJSON {
			ps := d.Problems
			if ps == nil {
				ps = []check.Problem{}
			}
			if code := writeJSON(stdout, stderr, ps); code != 0 {
				return code
			}
		} else {
			for _, p := range d.Problems {
				_, _ = fmt.Fprintf(stdout, "%s: %s\n", in, p)
			}
		}
		if check.Failed(d.Problems) {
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
		data = dot.Bytes(d.Scene, dot.Options{Positions: true})
	default:
		data = svg.Bytes(d.Scene, svg.Options{Background: "white"})
	}
	for _, u := range d.Solve.Unplaced {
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

func writeJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		_, _ = fmt.Fprintf(stderr, "inqwire: %v\n", err)
		return 2
	}
	return 0
}

# InqWire

A diagram and map library in Go. One format-neutral scene model, layout
through Graphviz (compiled to WebAssembly, so no system install), a label
solver shared by every engine, geometric checks and assertions that run in
CI, and deterministic SVG with real `<text>`.

It is built to sit beside [InQuire](https://github.com/LaPingvino/inquire),
which passes in its own font metrics so label boxes match the printed
page, but it does not depend on it.

## Command line

```sh
go install github.com/LaPingvino/inqwire/cmd/inqwire@latest

inqwire render flow.dot -o flow.svg   # lay out, place labels, write SVG
inqwire render flow.dot -o laid.dot   # or DOT with positions
inqwire check flow.dot                # problems; exit 1 if any is an error
inqwire check --json flow.dot
inqwire codes                         # every problem code
```

`--engine` picks the Graphviz engine: `dot` (default), `neato`, `fdp`,
`sfdp`, `circo`, `twopi`, `osage`, `patchwork`.

## DOT, plus a few attributes of InqWire's own

```dot
digraph flow {
    assert="exists:parse; on:main:check; not-via:main:report; connects:cluster_front";
    legend="Legend";
    subgraph cluster_front { label="Front end"; read -> parse [line=main]; }
    parse -> check [label="tokens", line=main];
    done [shape=point, xlabel="done", labeldir=e];
}
```

- `assert` (graph): assertions checked on every draw —
  `exists:NODE`, `on:LINE:NODE`, `not-via:LINE:NODE`, `not-via:NODE`,
  `connects:GROUP`. Nodes are found by ID or by label text; LINE is a
  `line` name or an edge ID (`a->b`).
- `line` (edge): the edge is a piece of a named line (a route, a flow).
- `legend` (graph): `true` or a title; `legendpos=se|sw|ne|nw`.
- `labeldir` (node): the preferred side for its `xlabel`.
- A `label` on a `shape=point` node is drawn beside it, as an xlabel.

## Library

```go
d, err := gv.Draw(ctx, src, gv.Options{Measurer: myFonts})
// d.Scene: the laid-out scene; d.Solve: how the label solver did;
// d.Problems: []check.Problem{Severity, Code, Subject, Message}
err = svg.Render(w, d.Scene, svg.Options{})
```

Or build a `scene.Scene` yourself (fixed positions, areas, lines) and call
`label.Solve`, `check.Run` and `svg.Render`; only package `gv` carries
Graphviz.

`text.Measurer` is one method, `Measure(s string, f text.Font) text.Extent`
(width, ascent, descent). Without one, `text.Rough` estimates from
character classes.

## Packages

| Package | |
|---|---|
| `scene` | the model: nodes, edges, lines, groups, areas, layers, styles, legend, hints, assertions |
| `label` | measuring and the label solver |
| `check` | geometric checks and assertions, with stable codes |
| `svg` | SVG writer |
| `dot` | DOT writer |
| `gv` | DOT reader and Graphviz layout |
| `geom`, `text` | geometry; text measurement |

## Status

Phase 1 of [docs/DESIGN.md](docs/DESIGN.md): the model, SVG, DOT with
Graphviz layout, the solver, checks. Next: a map language with a schematic
(45°) layout, then draw.io and Mermaid, then Visio.

## Licence

MIT.

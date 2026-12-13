# InqWire

A diagram and map library in Go. One format-neutral scene model, layout
through Graphviz (compiled to WebAssembly, so no system install), a map
language with a schematic (45°) layout of its own, a label solver shared
by every engine, geometric checks and assertions that run in CI, and
deterministic SVG with real `<text>`.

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
inqwire render map.toml               # a map: schematic layout, labels, SVG
inqwire check map.toml                # failed assertions, overlaps, …
inqwire check --format map - < map.toml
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
  `connects:GROUP`, `terminus:LINE:NODE`, `only:NODE:A,B`, `legend`
  (and, for maps, `water:NAME`, `area:NAME`). Nodes are found by ID or
  by label text; LINE is a `line` name or an edge ID (`a->b`).
- `line` (edge): the edge is a piece of a named line (a route, a flow).
- `legend` (graph): `true` or a title; `legendpos=se|sw|ne|nw`.
- `labeldir` (node): the preferred side for its `xlabel`.
- `importance` (node, edge): `minor`, `normal`, `major` or `key` for its
  label: what may give way first when the diagram is fitted to a size.
- A `label` on a `shape=point` node is drawn beside it, as an xlabel.

## Maps

An excerpt (the whole map is maplang/testdata/lisbon.toml):

```toml
[map]
expand = { centre = "Rossio", factor = 3, radius = 5 }   # km

[station.cacilhas]
name = "Cacilhas"
at = [-9.148, 38.687]                 # longitude, latitude
label = { prefer = ["e", "se"], sublabel = "ferry · MTS only" }
assert = ["only:mts,ferry"]

[line.fertagus]
colour = "#8e0045"
stations = ["roma-areeiro", "entrecampos", "sete-rios", "campolide", "pragal"]
assert = ["not-via:Rossio", "terminus:Roma-Areeiro"]

[ferry.cacilhas]
stations = ["cais-do-sodre", "cacilhas"]

[water.tejo]
name = "Rio Tejo"
ring = [[-9.3, 38.69], [-9.1, 38.70], [-9.1, 38.66], [-9.3, 38.66]]
[water.tejo.feature.mar-da-palha]
name = "Mar da Palha"
at = [-9.02, 38.76]
```

Lines are drawn at multiples of 45° with the stations' order and the
network's topology kept and the geography never straightened away; the
centre can be enlarged as on the London map; coastlines are simplified
but recognisable; shared track is drawn side by side; hubs are capsules;
ferries are dashed; a two-stop context line runs beside the corridor
it shares (or becomes a badge). [docs/MAPS.md](docs/MAPS.md) is the
reference; maplang/testdata/mts.toml is a real map (the MTS light metro,
contributed by Muĉjo) and lisbon.toml a larger synthetic one.

## Library

One call reads a map or DOT, lays it out for the host's page and fonts,
fits it, and returns everything a host renderer or test needs:

```go
r, err := inqwire.Draw(ctx, src, inqwire.Options{
    Measurer: myFonts,                                    // nil: InqWire's metrics
    Family:   "Source Sans 3, sans-serif",                // the house font
    Target:   scene.Target{Width: 300, Class: scene.Pocket},
    DOT:      gv.Engine{},                                // only if DOT is wanted
    Knobs:    map[string]float64{"fit.grow": 1},          // never larger than written
    Assert:   []string{"terminus:a:Depot"},               // a host's own tests
})
// r.Scene for svg.Render or the host's renderer; r.Problems with stable
// codes; r.Assertions with their source text; r.Fit: class, scale, type
// size, the printed size (margin included), what gave way, how a DOT
// diagram was reflowed and every name left out; r.Nodes, r.Labels,
// r.Lines (stops in drawn order), r.Areas, r.Legend.
r.ShrinkTo(roomW, roomH) // shrunk by the host after all: the report says so

n, err := inqwire.Ask(ctx, src, opts) // before settling a frame:
// n.Steps: the smallest frame it fits in with nothing given, and
// after each give step, with the type it prints at there.
```

A DOT diagram drawn for a target is scaled into it; when its layout as
written prints its type too small there, InqWire lays it out again (the
other rank direction, wide ranks of leaves staggered) and keeps what
prints largest, and says so.

The root package does not import Graphviz: a host links it only by
passing `gv.Engine`. Style properties (`Options.Knobs`, listed in
`scene.Properties`) set type sizes, floors and the solver's ladder.
The packages can also be used one by one:

```go
d, err := gv.Draw(ctx, src, gv.Options{Measurer: myFonts})
// d.Scene: the laid-out scene; d.Solve: how the label solver did;
// d.Problems: []check.Problem{Severity, Code, Subject, Message}
err = svg.Render(w, d.Scene, svg.Options{})

m, err := maplang.Draw(src, maplang.Options{Measurer: myFonts}) // a map
```

Or build a `scene.Scene` yourself (fixed positions, areas, lines) and call
`label.Solve`, `check.Run` and `svg.Render`; only package `gv` carries
Graphviz.

`text.Measurer` is one method, `Measure(s string, f text.Font) text.Extent`
(width, ascent, descent). Without one, `text.Metrics` measures with the
real widths of Jost, Arial/Helvetica (Liberation Sans), DejaVu Sans and
Noto Sans, and for a family list takes the widest font the renderer may
end up using, so a substituted font never runs labels together.

Go 1.23 or newer.

## Packages

| Package | |
|---|---|
| `scene` | the model: nodes, edges, lines, groups, areas, layers, styles, legend, hints, assertions |
| `label` | measuring and the label solver |
| `check` | geometric checks and assertions, with stable codes |
| `svg` | SVG writer |
| `dot` | DOT writer |
| `gv` | DOT reader and Graphviz layout |
| `metro` | map layout: projection, enlarged centre, schematic lines, coastlines |
| `maplang` | the map language: read, write, draw |
| `geom`, `text` | geometry; text measurement |

## Status

Phases 1 and 2 of [docs/DESIGN.md](docs/DESIGN.md): the model, SVG, DOT
with Graphviz layout, the solver, checks; the map language with its
schematic layout and map assertions; drawing for a size, with fitting,
and an embedding API. Next: draw.io and Mermaid, then
Visio.

## Licence

MIT.

Some test fixtures are built from OpenStreetMap data (the OSM networks in `maplang/testdata/maps`
and the municipalities in `maplang/testdata/areas`; each file's header says so). That data is
© OpenStreetMap contributors, available under the Open Database Licence (ODbL 1.0,
<https://opendatacommons.org/licenses/odbl/>), not under MIT.

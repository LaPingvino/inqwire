# InqWire: a diagram and map library beside InQuire

Status: phase 1 built (2026-12-12); see "Phase 1 as built" below. Name: InqWire (Joop).

## Why

Muĉjo's transit guide (findings 093) put its maps together in 350 lines of hand-placed Python. Every
label overlap and every wrong route was caught by eye, then fixed by hand. A declarative model with a
label solver and checks catches that whole class of problem. The same engine serves ordinary
diagrams: boxes and arrows, org charts, flows and corridor charts.

## Shape

- **A separate Go module with its own repo,** MIT like InQuire. It never imports InQuire. InQuire
  imports it, as it imports any library, and embeds what it draws.
- **One scene model:**
  - *Nodes:* shape, label, ports, an optional geographic position.
  - *Edges:* route, style, labels, dash pattern.
  - *Groups and containers:* swimlanes, hub capsules, regions.
  - *Areas:* water and land polygons.
  - *Layers,* plus a legend generated from the styles used.
  - *Hints and assertions* (see below).

  Every format reads into this model and writes from it.
- **Text measurement through an interface.** InQuire passes in its own font engine, so label sizes
  match the printed page. A rough fallback lets the library run on its own.

## Formats (in and out)

| Format | In | Out | Notes |
|---|---|---|---|
| DOT (Graphviz) | yes | yes | Parsed and laid out with go-graphviz: Graphviz compiled to WebAssembly, pure Go, no system install. All engines: dot, neato, fdp, circo, twopi. |
| Visio `.vsdx` | yes | yes | An OOXML package (pages, shapes, masters, connects). Same approach as InQuire's office zip code (written here, not imported). Unknown ShapeSheet cells are kept for the round trip (principle 7). Old binary `.vsd` comes later, if at all. |
| draw.io / diagrams.net (`.drawio`, mxGraph XML) | yes | yes | Widely used and free; also found embedded in SVG and PNG. |
| Mermaid flowchart | yes | no | Common in Markdown; read only. |
| The map language (TOML) | yes | yes | Muĉjo's sketch: stations, lines, water, hubs, ferries, rules = "tfl". |
| SVG | no | yes | The main output: real `<text>`, so InQuire's SVG renderer and its overlap checks see the labels. |

## Layout engines

- **Graphviz, through WebAssembly:** for general graphs. Its positions come back into the scene model.
- **Schematic or metro layout, our own:** lines bend only at 45°, the relative positions of stations
  are kept, the centre can be expanded (as on the TfL map), and coastlines are simplified but stay
  recognisable. The rule is "never over-straightened".
- **Fixed positions,** kept as given: coordinates from Visio, draw.io or the user.

## The label solver (shared by every engine)

- Each label gets candidate positions (the 8 compass points, plus along a line for edge labels), with
  preferences.
- Each candidate is scored on overlap with other labels, lines, areas and the canvas edge, on its
  distance to its anchor, and on whether its offset is consistent with its neighbours'.
- A greedy pass places the labels, then a local search improves them. Hand-placed offsets become
  hints, not fixed positions.
- A label that can't be placed is reported by name: "Cacilhas: no free position", not as pixels.

## Assertions and checks

- **Assertions written in the source,** run whenever the diagram is drawn, so they work in CI:
  - a station is on its line;
  - a line doesn't run via a given station (`not-via:Rossio`);
  - a terminus is anchored;
  - a hub connects its nodes;
  - a named water feature is present;
  - the legend is complete.
- **Geometric checks:** labels that overlap or are clipped, a label too far from its anchor, an edge
  crossing a label.
- **Codes that fit InQuire's.** `inquire check` and `inquire test` pass them on with page and picture,
  and `[check]` profiles can raise or silence them.

## InQuire integration

- **Fenced blocks in `.dj`:** `dot`, `map` and `diagram` become SVG at render time, laid out with
  InQuire's fonts.
- **Pictures:** `.vsdx` and `.drawio` files used as pictures are drawn as vectors. When written to DOCX
  or ODT they go out as pictures; an editable Visio OLE object comes later.
- **Diagrams as source:** a diagram stays source in the bundle, and the SVG is only its rendering. A
  change to the text re-lays it out.

## Phases

1. The scene model, SVG output, DOT with Graphviz layout, the label solver and the geometric checks.
   Then the `dot` block in InQuire. **Built**; the `dot` block is InQuire's side.
2. The map language and the schematic layout, with assertions. Muĉjo's Lisbon maps are the test case:
   his make_maps_geo.py and test_guide.py are the yardstick.
3. draw.io read and write, and Mermaid read.
4. Visio `.vsdx`, read and write: low priority, there for completeness like the other formats. A
   real-file corpus is needed (public sample files).

## Phase 1 as built

### Packages

| Package | What | Imports |
|---|---|---|
| `geom` | points, rects, polylines, polygons, cubic Béziers; y down, points | stdlib |
| `scene` | the model: Scene, Node, Edge, Line, Group, Area, Layer, Style, Label, Legend, Assertion | geom |
| `text` | `Measurer` interface, `Rough` fallback (character classes, CJK wide, marks zero) | stdlib |
| `label` | measuring, fixed label placement, legend layout, the solver | scene, text |
| `check` | geometric checks, assertions, `Problem`, the `Codes` registry | scene, label |
| `svg` | deterministic SVG with real `<text>` | scene, label |
| `dot` | DOT writer (also the input `gv` sends to Graphviz) | scene |
| `gv` | DOT reader and Graphviz layout via go-graphviz; `Draw` runs the whole pipeline | everything + go-graphviz |
| `cmd/inqwire` | `render`, `check`, `codes` | gv, svg, dot, check |

A test (`deps_test.go`) fails if anything but `gv` and the command pulls in a non-module dependency.

### The model, and how later formats fit

- Every element has `Extra` (`scene.Props`), keyed `format:name` (`dot:penwidth`). Readers put there
  what the model has no field for; writers give it back. Visio ShapeSheet cells and draw.io style
  keys go here in phases 3–4.
- **Lines** are first-class: an ID, a legend label, a style and ordered stops; edges carry `Line`.
  "On the line" and "not via" mean the same for a DOT edge chain and a metro line in the map language.
- **Positions:** `Pos`/`Size` (drawing), `Positioned`, `Pinned` (fixed positions from the user,
  Visio or draw.io; layouts keep them), and `Geo` (lat/lon, input to the phase-2 map layout).
- **Ports** have a compass side and an optional relative position (Visio connection points).
- **Labels:** `Label` (inside, centred, an obstacle) and `XLabel` on nodes; `Label`, `HeadLabel`,
  `TailLabel` on edges; group titles; area names. A `LabelHint` (side, offset) guides the solver but
  never pins a label. Measured size and placed box live on the label, so solver, checks and SVG read
  one truth.
- **Styles:** inline per element over named classes over the scene default. The legend lists lines
  with a label, then named styles with `Legend` text that something uses.
- **Areas** have rings (even–odd) and a `LabelCost` (negative attracts labels, as a river name on water).
- **Canvas:** `CanvasFixed` for a map page (clipping is then an error); otherwise the SVG grows.

### DOT

Parsed by Graphviz itself (go-graphviz), so anything Graphviz reads is read the same. Mapped: shapes
(box, rounded, ellipse, circle, doublecircle, point, diamond, plaintext; records become boxes with
ports), labels and their escapes (`\n \l \r \N \G \T \H \E`), colour, fill, penwidth,
dashed/dotted/bold/invis, fonts, arrowheads and `dir`, ports, clusters (nested), anonymous
subgraphs (kept invisible), `class`, `layer`, user `width`/`height`/`fixedsize`, pinned `pos`.
InqWire's own attributes:

- graph `assert="on:red:Rossio; not-via:red:Cais; exists:Cacilhas; connects:cluster_hub"`
- graph `legend=true` or `legend="Title"`, `legendpos=se|sw|ne|nw`
- node `labeldir=ne` (preferred side of its xlabel); a `label` on a `shape=point` node becomes its xlabel
- edge `line=red` (the edge is a piece of line `red`)

Layout: `gv` measures every label with the caller's `Measurer`, sizes nodes from that (sent as
`fixedsize`), writes DOT with an `iw_id` per edge and group (Graphviz moves edges into clusters, so
order cannot be trusted), renders to Graphviz's `dot` format and reads `pos`, `width`, `height`, `bb`
and `lp` back through cgraph. y is flipped to point down. Graphviz's `lp` becomes the edge label's
hint; xlabels are not sent at all: the solver places them.

DOT that already carries a layout (a `bb` on the graph, as `inqwire render -o out.dot` writes) is
read with its positions, routes and cluster boxes, so it can be drawn or checked without a new
layout.

Not yet: HTML-like labels are read as plain text; edge `xlabel` is kept in Extra only; a graph-level
`label` is kept in Extra but not drawn (Graphviz still leaves room for it); several splines per edge
(`concentrate`) keep the first.

### The label solver

Candidates: for a label beside a node, the 8 compass points on three rings (gap, gap + 0.6 h,
gap + 1.4 h), plus the hinted offset; for an edge label, both sides of the route at 7 points along
it (3 near the end for head and tail labels), offset by the label's support distance so the box
clears the line, plus Graphviz's `lp`. Side preference for node labels: E, NE, SE, W, NW, SW, N, S;
a hinted side goes first.

Costs, scale-free (overlaps as a fraction of the label's area, distances in font sizes):
other labels and fixed labels 100, nodes 80, the legend 100, an edge through the label 12 + 2 per
label height inside, areas 3 per covered fraction (or the area's `LabelCost`), a fixed canvas 200
(growable: 4), distance 1.5 per ring step, preference 0.4 per step, hint distance 1, side
consistency between labels of joined nodes 1.5 per 180°, and **ambiguity** 30: a node label that is
no nearer its own node's centre than some other node's centre, which a reader would misattribute.

Search: greedy, hardest label first (fewest candidates free of fixed obstacles, then most crowded),
then passes of single moves and pair moves (every label still in conflict against each label that
could share its space, all candidate combinations) until nothing improves. No randomness:
deterministic by construction.

A label is **unplaced** when its final spot still collides hard (a node, a fixed label, the legend,
a fixed canvas edge, ambiguity, or more than 2 % overlap with another label). Of two overlapping
labels only one is named: the one also hitting something fixed, else the one with fewer free
candidates. Unplaced labels are still drawn at their best spot (nothing vanishes silently) and
reported: `Cacilhas: no free position (still collides with nearer to node Romeira)`.

### Checks

`check.Problem{Severity, Code, Subject, Message}`, severities `error`/`warning`/`info` as InQuire's.
InQuire's field is `Address`; InqWire's `Subject` is the name inside the picture (a label's text, a
node or edge ID) and InQuire prefixes page and picture. Codes (`inqwire codes`): `label_overlap`,
`label_over_node`, `label_overflow`, `label_clipped`, `label_far`, `label_unplaced`,
`edge_through_label`, `edge_through_node`, `node_overlap`, `node_clipped`, `not_laid_out`,
`assert_failed`, `assert_unknown`, `assert_invalid`.

Assertions: `exists:NODE`, `on:LINE:NODE`, `not-via:LINE:NODE`, `not-via:NODE`, `connects:GROUP`.
Nodes are found by ID or label text; LINE is a line or an edge ID. Each checks topology and, once
laid out, geometry (the drawn route reaches / does not cross the node; members inside the group box).

## Open for Joop

- Nothing blocking. Phase 2 needs the map-language sketch and the Lisbon test data.

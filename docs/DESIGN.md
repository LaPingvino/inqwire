# InqWire: a diagram and map library beside InQuire

Status: phases 1 and 2 built (2026-12-12), then tuned on the first real map; see "Phase 1 as
built", "Phase 2 as built" and "The MTS trial" below.
Name: InqWire (Joop).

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
   his make_maps_geo.py and test_guide.py are the yardstick. **Built**, on a synthetic Lisbon-like
   fixture; his real data is still to come.
3. draw.io read and write, and Mermaid read.
4. Visio `.vsdx`, read and write: low priority, there for completeness like the other formats. A
   real-file corpus is needed (public sample files).

## Phase 1 as built

### Packages

| Package | What | Imports |
|---|---|---|
| `geom` | points, rects, polylines, polygons, cubic Béziers; y down, points | stdlib |
| `scene` | the model: Scene, Node, Edge, Line, Group, Area, Layer, Style, Label, Legend, Assertion | geom |
| `text` | `Measurer` interface; `Metrics`, the default (real advance widths of a few fonts, the widest a family list may resolve to); `Rough` (character classes, CJK wide, marks zero) | stdlib |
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
reported: `Cacilhas: no free position (still collides with the room of node Romeira (nearer to it than to its own))`.

### Checks

`check.Problem{Severity, Code, Subject, Message}`, severities `error`/`warning`/`info` as InQuire's.
InQuire's field is `Address`; InqWire's `Subject` is the name inside the picture (a label's text, a
node or edge ID) and InQuire prefixes page and picture. Codes (`inqwire codes`): `label_overlap`,
`label_over_node`, `label_overflow`, `label_clipped`, `label_far`, `label_unplaced`,
`edge_through_label`, `edge_through_node`, `node_overlap`, `node_clipped`, `not_laid_out`,
`assert_failed`, `assert_unknown`, `assert_invalid`. Added after the MTS trial: `label_gap`,
`line_loops_back`, `junction_off_trunk`, `line_detour`, `water_over_station`, `water_over_label`,
`position_untangled`.

Assertions: `exists:NODE`, `on:LINE:NODE`, `not-via:LINE:NODE`, `not-via:NODE`, `connects:GROUP`.
Nodes are found by ID or label text; LINE is a line or an edge ID. Each checks topology and, once
laid out, geometry (the drawn route reaches / does not cross the node; members inside the group box).

## Phase 2 as built

### Packages

| Package | What | Imports |
|---|---|---|
| `metro` | projection, centre expansion, schematic layout, routing, bundling, coastlines | geom, scene |
| `maplang` | the TOML map language: `Read`, `Write`, `Draw` (read, lay out, label, check) | everything core + BurntSushi/toml |

`metro` is core (stdlib only, in `deps_test.go`); `maplang` adds one pure-Go dependency, the TOML
parser InQuire already uses. docs/MAPS.md is the language reference; a test reads, round-trips and
draws its complete example.

### Model additions

`Node.Modes` (services not drawn as lines), `Line.Mode` (a line takes the style named after its mode,
as an area takes the one named after its kind: `LineStyle`, `AreaStyle`), `Group.Orient` (hub
capsules), `Area.Part`/`Anchor`/`GeoRings`/`GeoAnchor` (named features, possibly without rings),
`Label.Wrap` (the text as drawn when the solver broke it; `Text` stays the source's), and
`LabelHint.Prefer` (an order of sides). Hub names (`GroupOutside`) and area names are now placed by
the solver. Legend rows with the same text and stroke are listed once (several ferries called
"Ferry").

### The map language

Muĉjo's sketch, made valid TOML and filled in: `[map]` (canvas, layout, grid, expand, font, legend,
assert), `[style.N]`, `[station.ID]` (`at` as [lon, lat], `pos`/`pin`, modes, label preferences and
sublabel), `[line.ID]`/`[ferry.ID]` (stations by ID or name, colour, width, dash, mode, assert),
`[hub.ID]`, `[water.ID]` with `[water.ID.feature.F]`, `[area.ID]`. Unknown keys and sections are
errors that name the key. Tables keep file order (from the decoder's metadata). Assertions inside a
line, station or hub leave out its ID (`not-via:Rossio`), and the writer puts them back there. A
station named only in a line is made up, placed between its neighbours and reported
(`station_undefined`), so a typo does not pass silently. MAPS.md lists where the language departs
from the sketch.

### The schematic layout

1. **Projection:** equirectangular around the stations' mean latitude, in kilometres.
2. **Expansion** (TfL): within the radius distances grow by the factor; beyond it everything moves
   out by the same amount, so directions from the centre and order are kept.
3. **Fit** into the canvas less the margin. Hub members collapse into one place for the layout.
4. **Grid snap,** pinned stations first, then nearest-first.
5. **Hill climbing** (after Stott and Rodgers): each station, and each chain of two-link stations as
   a whole, tries the grid points around it and takes the one that lowers one total cost: links at
   multiples of 45° (sin²4θ), link direction and length near the geography, straight lines through
   stations, displacement from the projected place and its smoothness between near stations, and a
   heavy cost for a station on a link it is not on. Hard rules: a link turns at most 60° from its
   geographic direction, the cyclic order of links at every station is kept, no crossing is added
   (a link through a station counts as one), stations stay a grid step apart, pins stay. Each term
   is counted once, so the climb ends (the fixture: 3 rounds, 17 bends → 5).
6. **Routing:** a link at 45° multiples is straight; any other gets one corner (diagonal-first or
   straight-first), chosen so its lines turn least at both ends, it passes no station and it does
   not leave a station along another link. Ferries go straight. Corners are rounded (cubic Béziers;
   straight pieces are degenerate cubics). Lines sharing a link are drawn side by side, ordered by
   where they lie on links already drawn, else by the side they come from; stations widen to cover
   the bundle. Hub members sit along the capsule in geographic order, joined to their lines at 45°.
7. **Coastlines:** projected and expanded like the stations, moved by the stations' displacement
   (inverse-distance weighting), simplified (Douglas–Peucker within a third of the grid) and drawn
   at multiples of 45° with the corner on the original shore's side. Features' anchors move the same
   way.

"Never over-straightened" is held by the displacement weight and tested: no station strays more
than 2.5 grid steps (mean under 1), and every line's first-to-last direction stays within 30° of
the geographic one. A test also checks that no station crosses the shore (none does in the
fixture).

### The solver, additions

- **Two-line variants** for names beside stations and hubs and for area names: broken at the space
  or hyphen that gives the most even lines, a small cost (1.2) against one line.
- **Sliding candidates:** above or below a station, a third of the width either way; beside it,
  half the height up or down. Measured (`TestSearchMeasure`, which fails if this stops paying):
  crowded fixture 166 → 134 with three unplaced → two; Lisbon fixture 102 → 88.
- **Clearance:** labels nearer than half a font size (`label.GapEm`) cost, the more the nearer
  (they read as one); the check `label_gap` uses the same measure.
- **Area names:** near the anchor when there is one, else at interior points where the whole name
  fits, the roomiest first; a water name costs per fraction off its water, a land feature's per
  fraction on the water around it.
- **Hubs:** names placed around the capsule; capsules are obstacles; the ambiguity rule counts the
  hub's members as its own.
- Tried and dropped: ejection chains (move a conflicted label, let the labels it now hits re-place
  themselves): no gain on either fixture.

### Assertions, additions

`terminus:LINE:NODE` (an end of the line, the drawn route ends there, the name sits near it),
`only:NODE:A,B` (every line stopping there and every declared mode is one of A, B, matched by line
ID, mode or class), `water:NAME` and `area:NAME` (drawn on the canvas, the feature's place still on
its side of the drawn shore, the name placed on the water, or for land off it), `legend` and
`legend:LINE` (shown, inside the canvas, covering no station, every drawn line listed). A hub's name
stands for its stations in every assertion; `connects` on a hub means the capsule holds its
stations and no other. test_guide.py's map checks map onto these: Fertagus not via Rossio/Cais
(`not-via`), Cacilhas MTS only (`only`), Azambuja anchored (`terminus`), Sintra through-running and
CP connections (`on`, `terminus`), estuary and Barreiro peninsula (`water`, `area`), the Algés boat
(`on` on the ferry), no overlaps, inside the canvas, names near their stations (the geometric
checks). Mutation tests break each one in the fixture and expect it to fail.

### Fixture

maplang/testdata/lisbon.toml: Lisbon-like, rough and partly invented coordinates, 43 stations, seven
lines, five ferries, two hubs, the estuary with four named features, 21 assertions; golden SVG in
lisbon.svg. It draws with no errors and two warnings: the Seixal ferry runs through the name
Cacilhas, the Barreiro ferry through Cais do Sodré (both leave from the crowded centre).

## The MTS trial

Muĉjo tried InqWire on a real map, the MTS light metro in Almada (his spec and coordinates are
maplang/testdata/mts.toml), and did not adopt it yet: `inqwire check` passed while the render was
well below his hand-tuned map at pocket size. What it found, and what changed:

1. **Labels ran together while the solver saw no overlap.** The rough Helvetica estimate measured
   narrower than the font the renderer put in place of Jost; and a label's lines were tspans of
   one `<text>`, which extracted text glues together ("Cacilhasferry · MTS only"). librsvg ignores
   both `@font-face` and `textLength`, so the SVG cannot force a font: the fix is on the measuring
   side. `text.Metrics` (the default) holds the advance widths of Jost, Liberation Sans (= Arial,
   Helvetica), DejaVu Sans and Noto Sans, generated by internal/fontgen, and measures a family
   list as the widest font it may resolve to, a generic family standing for the usual fallbacks.
   "Jost, sans-serif" therefore measures up to a fifth wider than Jost: room that a renderer without
   Jost needs; "Jost" alone measures Jost exactly. Labels keep half a font size apart
   (`label.GapEm`, check `label_gap`); a sublabel is its own smaller, grey line set apart from the
   name; every line is a `<text>` of its own.
2. **The junction left its trunk.** Cova da Piedade lies a few hundred metres south of Pragal in
   the given positions, so line 1 ran Cova → Pragal → Parque da Paz as a hairpin. At map scale a
   short link's direction is noise, so before the schematic layout the stop at the end of a short
   link (under two grid steps) where a line turns back 130° or more is moved on along the line;
   topology and every long link stay, pinned stations are never moved, and each move is reported
   (`position_untangled`, a warning: the tool overrules its input, and the positions or the stop
   lists may be wrong). The climb may not add a hairpin.
   Checks `line_loops_back` and `junction_off_trunk` catch the drawn shapes.
3. **The Tagus was a slab.** His ring was 13 hand-made points closing across Almada. The fixture
   now has the real estuary ring; rings are clipped to the canvas before simplifying, the
   simplification and the octilinear corners may not move the shore across a station or a
   feature's place (more shore is kept where they would), a station still left on the wrong side
   has the shore pushed back, the shore follows nearby stations more closely, and its corners are
   rounded. Checks `water_over_station`, `water_over_label` (info).
4. **Fertagus invented a route.** A two-stop line whose stops other lines already join is a
   context line (`context`): drawn beside that corridor, past its bundle, on the side of its own
   straight way, beside the stations it does not serve; or, with `context = "badge"`, not drawn
   but a badge on its stations' names. Check `line_detour`. `legend = false` now satisfies the
   `legend` assertion.
5. `only:` with a network name ("mts") is `assert_invalid` with the mode suggested.
6. The title (and `subtitle`) head the legend box; legend swatches are as wide as the map's lines;
   termini and hubs stand out; map names get a white halo.
7. go.mod asks for Go 1.23 (go-graphviz's floor), CI runs on Linux, macOS and Windows.

Open question for the map itself: Portuguese Wikipedia describes the real network as a Y with a
central triangle, each line using two of the three arms. The spec sends all three lines through
Cova da Piedade → Pragal (Ramalha before Cova da Piedade), and Pragal, which he marks as exact,
lies behind Cova da Piedade: either the stop lists or the intermediate positions do not match the
real network. InqWire draws the spec as a Y and says so (`position_untangled`); it does not
rewrite his lines. mts-trial.toml is his spec exactly, hand-made water ring included: that ring
still draws as given, since no check can tell a wrong ring from a right one.

Limits that remain: the untangling only repairs what a short link can explain; the hub capsule's member order does not yet follow the
lines' sides (Fertagus leaves Pragal's right-hand member and crosses to the bundle's left);
measuring for fallbacks costs room when the named font is present.

## The guide round

Muĉjo redrew all nine maps of a transit guide in InqWire, adopted five
and kept four drawn by hand. The round's rule: no change for one map.

### The set

maplang/testdata/maps holds his nine specs as he wrote them, and two
outside networks of other shapes from OpenStreetMap (ODbL): the Prague
metro (radial, three lines crossing in a triangle) and the Toronto
streetcar (a grid of ten lines). TestSet draws them all and keeps the
problems in problems.txt; `go run ./internal/sheet -o DIR` draws a
contact sheet at pocket size (cells 300 px wide). Every change below was
judged on the sheet before and after. At the start the eleven maps had
8 errors and 20 warnings; now 5 errors and 11 warnings, all in the two
outside networks, which nobody tuned. Part of the drop is a new
measure, not a better map: of the 13 `edge_through_label` warnings 7
remain and 8 grazes are now the note `edge_touches_label`, and
`label_far` (2) is gone because names are no longer placed far (the new
`label_ambiguous` warns twice). Really fixed: three errors (the
assertion, two unplaced names), three label gaps, and his nine maps
clean (Muzeum and Českomoravská in Prague, the
Broadview/Kingston Road knot in Toronto, are dense at 300 px).

### What changed, and why it is general

- **One measure for "a line through a name".** The check and the solver
  both use the ink box (the label box less the room above capitals and,
  without descenders, below the baseline) and the line's centre: a
  centre through the letters is a warning and costs the solver as a
  crossing; a stroke grazing them is a note and costs a little. Before,
  the solver judged boxes and the check judged ink, and a parallel line
  offset by its stroke tripped the check where the solver saw nothing
  (Ermesinde).
- **Nearer rings, no far fallback.** Candidates sit at 0.6, 1.4 and 2.2
  font sizes from the station, never past 2.4, whatever the label's
  height; `label_ambiguous` warns when a name is nearer another
  station. Far placements were what made the dense cores unreadable.
- **The centre grows when crowded.** An expanded centre is tried at
  1.25, 1.5 and 1.8 times its factor; the fewest problems win, ties to
  the smaller. This is a budget the map spends only when it must: the
  clean maps draw as written. Measured on the set, a fixed larger factor
  helps Lisbon suburban and hurts the Lisbon metro.
- **Offsets are honoured unless they collide**, and a moved one says why.
- **The legend is placed** like a label against stations, lines, hubs,
  boxes and names, the best few places tried with a full solve; its
  overlap is checked on every map.
- **Style legend entries** count lines by mode and class even when the
  lines themselves are left out of the legend.
- **Corridors only when straight-ish** (at most 1.3 times the straight
  way), so a triangle draws three straight sides.
- **Casing for light lines** (`casing = "auto"`), with a note on lines
  under 1.8:1 contrast on white.
- **Hubs draw one capsule**, not the capsule and the members' rings.
- **Notes, footnotes and boxes** let coverage diagrams say what they
  mean, with `in:` to assert it.

### Floating point

New comparisons that pick between candidates (legend places, growth
factors) compare with an epsilon and break ties by a fixed rule (place
order, the smaller factor), so a fused multiply-add on arm64 cannot pick
differently.

That was not enough: after the general round the set drew differently
on arm64 (macOS CI) for Berlin, Helsinki and Lindau. The schematic
layout put a few stations one grid step apart: grid points were
`origin + i*g`, which arm64 fuses into one multiply-add, and the
crossing test's cross products then came out exactly zero on one
machine and not on the other. The rules now, so that every platform
makes identical choices:

- **No fused products where they decide anything.** Every product that
  feeds a sum in geom, metro and the solver's predicates is rounded on
  its own (an explicit `float64()` conversion, which the Go spec says
  prevents fusion): `Point.Scale`, `Rect.Area`, `SegmentDist`, polygon
  containment, Bézier flattening, grid points, cross and dot products.
- **Lengths with `math.Sqrt`,** exact everywhere, not `math.Hypot`,
  which has its own assembly on amd64.
- **The label solver snaps** node positions, edge paths, candidate and
  legend boxes to 1/1024 pt (exact binary fractions, so overlaps and
  gaps between them are exact), and **quantises every cost** to whole
  units of 1/4096: sums are exact whatever their order, so the costs it
  keeps as labels move equal fresh ones exactly (a test holds that) and
  agree across machines (label/det.go).
- **Checked under emulation:** the arm64 test binary run with
  qemu-aarch64 on an amd64 machine reproduced the macOS difference
  exactly, and draws the set as amd64 does after the fix. CI runs
  ubuntu-24.04-arm as well as macOS, and on a mismatch uploads the
  problems.txt it drew (INQWIRE_GOLDEN_OUT).

### Not done

The MTS north-west water slab is his ring: its first point lies on its
own west edge, closing a northern lobe from 38.72° to 38.76° that
covers the north bank (Lisbon) as water, and the south shore has
thirteen points. A ring along the north bank would draw land there; no
rule should second-guess a ring. The Universidade arm is long and flat because the line is
(2.3 km west, 300 m from level); `expand.outer` shortens outskirts for a
map that wants it, but no rule bends a straight line for looks. His
hand maps use 21 pt type on a 760 pt page; his specs 9 to 10 pt, so at
pocket size the dense cores are still small type, readable but busy.

## Stable under additions

Muĉjo added the Seixal and Montijo ferries to his Lisbon suburban map
(handover 101) and `area:Barreiro peninsula` failed: the name lay
mostly on the water until he moved the feature's point south. The
failure said nothing about why. His spec is now in the set as
`lisbon-suburban-ferries.toml`.

### The cause

It reproduces at v0.1.0, the version he drew with; at v0.2.0 the
peninsula held by luck and Baía do Seixal was pushed a third off its
water instead. The addition was not far: the Seixal pier lies a
kilometre from both features' points. Its name took the one spot by the
peninsula's point that was all land (the station's name gained 1.75 by
sitting there; the peninsula's name lost 21 by moving). Two weaknesses
let that stand:

- **An anchored name had only the ring round its point**, within 2.4
  font sizes; for a feature on the shore most of the ring is water.
- **The pair search never came back to it.** It looks only at labels
  in conflict, a collision or an overlap; a name pushed half off its
  feature was neither, so no one asked the station's name, which had
  thirty other places, to step aside. Which name won depended on which
  the greedy pass placed first.

And one global channel: the projection's `lat0` was the mean latitude
of the stations, so any station added anywhere moved every position by
a hundredth of a point, enough to flip a sampled cover or a near tie.

### The fix

- An area name more than a fifth off its own area (`offConflict`, well
  before the assertions' "mostly") is a conflict for the pair search.
- An anchored name is also offered places wholly on its own area within
  four font sizes of its point (`AreaReachEm`, inside `label_far` for
  area names), the nearest first, at a cost per font size of distance.
- `lat0` is the middle of the stations' latitudes: a station added
  inside the map leaves the projection as it was.
- One measure of "on the area" for the solver and the checks
  (`label.Cover`, 6×6 samples; `label.OffArea`).
- **Why:** the solver keeps each candidate's own cost (side, distance,
  offset, wrapping, ground, canvas) apart from what is in the way.
  A label placed away from its candidate of least own cost is reported
  (`Result.Displaced`) with what is in the way there, and the checks
  about its place say so; `area_label_off` notes a feature's name off
  its feature when no assertion asks.

On the set: no problem added or removed; every anchored feature name
now lies wholly on its feature (Lisbon suburban's Baía do Seixal was
22% off, the peninsula 14%), except the Vltava, drawn thinner than its
name is high.

### Tests

`TestFeatureNameKeepsItsLand` (label): a station's name on a
peninsula name's only dry spot; fails without the pair-search change.
`TestLabelsStableUnderAddition` (maplang): every map of the set gets a
station with a name in six roomy places in turn, relabelled each time;
no label six font sizes or more from it may move more than half a
point. `TestGeographicStableUnderAddition`: on the geographic maps the
station is added by its `at`, far from everything and inside the map;
no station may move by a hair and no label by half a point (with the
old `lat0` it fails on every geographic map; on `aml` a station added
in an empty corner that way moved the names Área 1 and Área 2 by 30 pt). `TestFeatureNamesOnTheirFeatures` and
`TestFerriesKeepThePeninsula` (his spec with the point where it was).

### Not done

The schematic layout is a search over the whole map: a station added
anywhere can change its outcome. On `cp` a station added in an empty
inland spot moves nine stations by a grid step; on the Lisbon metro the
water's anchor moves 7 pt, because the coast is warped by every
station's displacement, weighted by distance but never zero. The
schematic maps are therefore probed for the label solver alone. Making
the climb's neighbourhoods and the warp local is a layout change for
another round.

Two choices are made on whole-map scores: the factor a crowded centre
grows by (`GrowFactors`, by problem count) and the legend's place (by
total cost). An addition that adds a problem anywhere can change
either and so move everything; the probes add none, so they do not
exercise this. (A station pinned by `pos` in Toronto's enlarged centre
moved the factor from 3.6 to 2.5.)

Names in a dense core still give way in chains: a station added half a
font size from other names moves names up to 100 pt away in Prague and
Toronto, each moved by the one before it. The probes keep three font
sizes of room, where nothing moves beyond six; with less room they
fail, which is how they were seen to bite.

With his ferries, Cacilhas's name moved 50 pt (the line through it is
now `fertagus.5`, not `ferry-seixal.1`), and on the set the anchored
area names of `aml`, `interurban` and Toronto moved (15 to 62 pt) to
places now offered wholly on their areas; three names in `mts` moved 7
to 9 pt with the new `lat0`. The problems are the same. His tenth map
draws with three warnings, all lines through names (Barreiro, Cacilhas,
Cais do Sodré): the dense centre he reported himself.

## The general round: size, fitting, crowding, input, embedding

### Evidence

The set grew to four OpenStreetMap networks of different shapes (Berlin
U-Bahn: a dense core; Helsinki tram: a mesh; Lindau buses: a small town
with a lake; Norway rail: long thin lines) beside the guide maps, Prague
and Toronto, and six DOT diagrams (state machine, organisation chart,
package graph, timeline, a large import graph, a dependency tree) in
gv/testdata/diagrams with their own problems.txt. Every change was
judged on the whole set at pocket (300 px) and page (800 px) sizes with
the contact sheet (internal/sheet, `-size pocket|page|poster|none`).

### Which layer each feature lives in

| Feature | Layer | |
|---|---|---|
| Size classes, Target, Importance, style properties, Fit and FitReport | scene | general: any drawing |
| Leaving names out, leader lines, legend columns, legend place, group titles off edges, kept costs | label | general: DOT names use them as map names do |
| Codes `label_dropped`, `text_too_small`, `fit`, `fit_floor`; assertion outcomes (Evaluate, Assert) | check | general |
| Fitting pass, `[map] size/give/min-type`, importance by role, automatic centre, source checks | maplang | maps |
| `importance` attribute, fitting by minor-labels only | gv, root | DOT |
| Draw, Result | root package `inqwire` | both |

### Embedding API

`inqwire.Draw(ctx, src, Options)` reads a spec (the map language or DOT,
sniffed or given) and runs the pipeline: read, lay out, place labels,
fit, check. It reads no files. The host gives:

- `Measurer`: its own font metrics (default InqWire's);
- `Target`: the box in points and a size class;
- `Knobs` and `Give`: style properties and the give order (below);
- `DOT`: a `DOTEngine`. Package gv's `gv.Engine` runs Graphviz compiled
  to WebAssembly; the root package does not import gv, so a host that
  never passes it links no Graphviz (deps_test.go holds that);
- `Assert`: extra assertions, run on the laid-out drawing as if the
  source had them, without editing it; `Result.Assert` runs more later.

The `Result` is plain exported data: the scene for a renderer (package
svg, or the host's own), problems with stable codes (check.Codes), every
assertion's outcome with its source text, the size (class, canvas,
scale, printed type size), the fit report, nodes with their labels,
each label placed or left out with its box, side, leader and what
displaced it, edges, lines with their stops in drawn order, areas and
boxes with what they contain, groups, and legend entries. Maps are the
first use: the result speaks of nodes, edges, groups and labels, and map
concepts (lines, stops, areas) are layered on top.

### Fitting

Dropping is part of fitting (docs/STYLES.md): there is no separate level
of detail. A drawing with a target is drawn with nothing given up, then
gives in the order of `fit.give`, stopping as soon as every name has a
place: `minor-labels` (names up to `fit.labels-importance` may be left
out where the solver finds leaving one out cheaper than its best place,
minor before normal by cost), `detail` (names of stops up to
`fit.detail-importance` go wholesale), `spacing` (gap and margin to
`fit.spacing`), `type` (by `fit.type-step` down to `fit.min-type`, a hard
floor). Major and key names never go: a leader line first, then an
error. The pass keeps the attempt with the fewest errors (names without
a place, clipped or overlapping, the legend over the map, failed
assertions), then the fewest names without a place, the earlier on a
tie: steps after it are undone and reported as such
(`FitReport.Undone`), so a map that cannot fit does not end with its
type at the floor for nothing, and a name left out and reported beats
one drawn unreadable (the steady round). The outcome is always reported
(`scene.FitReport`, the note `fit`), success included; `fit_floor` when
names still have no place, or a DOT diagram's scaled type prints under
the floor. `gv.Draw` itself does not fit; `inqwire.Draw` does. A
drawing without a target is not fitted and leaves no name out. A DOT
diagram is laid out by Graphviz and scaled into the target, so only
`minor-labels` applies to it; its type size is reported as printed.

Each step is a fresh draw from the source. Maps that also try centre
enlargements (`expand.grow`, the automatic centre) compare them on a
first draw each with nothing given (a probe) and fit only the winner.

### Style properties

Every knob of this round is a named property with a default, read in
one place, `Scene.Knob(name)`, from `Scene.Knobs` (the list is
`scene.Properties`, each with its doc). The house-style layer to come
sets the same names; until then a host sets them through
`Options.Knobs` (an unknown name is an error), a map through `[map]
min-type` and `give`.

| Property | Default | |
|---|---|---|
| `size.{pocket,page,poster}.font` | 7, 8.5, 14 | ordinary label size per class |
| `size.{pocket,page,poster}.min-font` | 5.5, 6.5, 10 | smallest printed text; `text_too_small` below it |
| `size.{pocket,page,poster}.max-width` | 400, 1000, 0 | the class of a target given by width only |
| `fit.give` (`Scene.GiveOrder`) | minor-labels, detail, spacing, type | a list, not a number |
| `fit.min-type` | 0 (the class's min-font) | the type floor |
| `fit.labels-importance` | 0 (normal) | what minor-labels may leave out |
| `fit.detail-importance` | -1 (minor) | whose names detail takes |
| `fit.spacing` | 0.6 | spacing's share of gap and margin |
| `fit.type-step` | 0.5 | points per type step |
| `label.leaders` | 1 | leader lines allowed |
| `label.leader-cost`, `label.drop-minor-cost`, `label.drop-normal-cost` | 30, 18, 28 | the ladder's weights |
| `label.title-dodge` | 1 | group titles step aside from edges |
| `legend.columns-min`, `-max`, `legend.tall-share`, `legend.columns-share`, `legend.columns-share-crowded` | 6, 3, 0.3, 0.6, 1 | legend columns |
| `legend.band` | 1 | a band of its own for a legend that covers something everywhere on a width-fitted map |
| `expand.auto`, `-radius`, `-share`, `-density` | 1, 1/8, 0.2, 3 | the automatic centre |
| `check.far-out-factor`, `check.far-out-km` | 8, 5 | `station_far_out` |

Casing stays `Scene.Casing` and `[map] casing` as before.

### Crowded labels

- **Leader lines** are the last resort: offered, in a second search after
  the first has settled, only to names beside a node still in hard
  conflict (offered to all, every name became everyone's neighbour and
  the search took minutes). A leader costs `label.leader-cost`, more
  than leaving a normal name out on a fitted drawing, so normal names
  give way before leaders crowd the map; major and key names get them.
- **The legend's place** is chosen by what lies under it (the fewest
  names left with no free place, then the least share of places taken),
  no longer by three whole solves: one name more or less placed anywhere
  could flip the choice and move every label (Helsinki failed the
  stability test that way). It is also three solves fewer.
- **Kept costs.** The local search keeps every candidate's cost against
  the others as placed, updated as labels move (`setCur`), refreshed each
  pass; a test compares them with fresh costs after every pass. Together
  with an axis early-out in the pair cost and searching only labels whose
  neighbourhood changed, Berlin went from over a minute to seconds and
  the maplang tests from over ten minutes to two.

### Not done

- Labels along a curved feature (a river too thin for a straight name):
  a start exists outside the tree; it needs turned labels through the
  scene, the ink checks, `OffArea` and the SVG, a round of its own.
- `detail` takes minor stops' names, not the stops themselves, and minor
  branches do not go: removing stops changes the lines' geometry.
- Toronto at pocket size: its ten-entry legend finds no free place on a
  300 × 225 pt canvas even in columns; a taller target fixes it.
- Fitting a crowded map is slow: every step is a full draw (Berlin at
  pocket size takes about half a minute).
- Not style properties yet: the enlargements tried (`AutoFactors`), the
  automatic centre's 20-station minimum, and the role rules that rank
  names (`rank` in maplang).

## The host round: what InQuire asked of the API, and DOT layout

InQuire 0.19.0 embeds InqWire (its diagram package). Its author listed
what it had to work around; each is closed in the scene's general
terms, not for InQuire alone.

### House font

`Options.Family` is the family text prints in when the source names
none. It is set on the scene's default style after parsing and before
layout, so nodes are sized and names measured in it and a host's
Measurer is asked for it by name; a map gets it in `drawPlain`, the one
place every fitting step and every enlargement passes, since each is a
fresh read of the source. A host no longer string-matches
`label.DefaultFamily` and patches styles after Draw.

### Sizes: growth, margin, print size

- **One measure of type.** The fit reported a DOT diagram's type from
  the 14 pt default, not its labels: tcp-states said 7.9 pt where its
  nodes printed at 5.7. `label.TypeSizes` gives the ordinary size (the
  one most labels are set in) and the smallest; the fit, `Size.Font`
  and `text_too_small` all use it, and `text_too_small` judges against
  the floor (`fit.min-type`) as the fit does. Fits is judged on the
  ordinary type; smaller text under the floor is the warning.
- **Growth.** Each size class has a `max-font` (pocket 10, page 12,
  poster 20 pt), symmetric to `min-font`; `fit.max-type` overrides it
  (0: the class's), `fit.grow` caps the scale itself (1: never larger
  than written). `FitReport.Held` names the limit that held. For a map
  max-type caps the class's type.
- **Margin and print size.** The SVG's margin was 4 canvas points on
  top of the target, and 0 meant 4. It is now the style property
  `fit.margin`, in printed points (0 is none), counted inside the
  target: `Scene.View` is the part that prints (the canvas when fixed,
  else the drawing with the margin), `Scene.PrintSize` its printed size,
  and the SVG writer writes that as the root's width and height (the
  viewBox stays in canvas points). `Size` and `FitReport` carry
  `PrintWidth`/`PrintHeight`. A map's canvas is fixed and is the target;
  its own layout margin lies inside it.
- **A target with no height** still means any height. Reflow compares
  layouts as if it were `fit.tall-aspect` (√2) times as tall as wide,
  else a long strip would win by its width alone; capping the print too
  was tried and dropped: it put net/http under the floor at 800 pt for
  a host that had asked for no limit.

### The host's own scale

`Result.ScaleBy(k)` records a scale the host applies afterwards (shrunk
into its room after all): the scene's Scale, `Size`, the report
(`HostScale`, scale, type sizes, print size, Fits) and the problems
`fit`, `fit_floor` and `text_too_small` (`check.TextSize` alone) then
speak of the drawing as printed. A drawing made without a target (a
host's fit=content) gets a report there, judged at the size class its
printed width falls in. `ShrinkTo(w, h)` works out the scale
for a room, margin kept.

### Asking first

`inqwire.Ask` is the other half of STYLES.md's negotiation: before a
host settles a frame, the smallest frame (printed, margin included) a
drawing fits in with nothing given and after each give step, with the
type it prints at there. A DOT diagram is laid out once as Draw would
for the target (reflow included) and once with tight spacing; since it
is scaled, its needs follow by arithmetic. A map is laid out for the
size it is drawn at, so Ask draws it at a range of widths and reports,
for each give prefix, the smallest that fitted having given no more. A
step that changes nothing is not listed. (How the widths are chosen
changed in the asks round, below.)

### DOT layout for the page

Graphviz orders ranks; InqWire owns fitting the page. Measured on the
six diagrams at 300 and 800 pt (gv/testdata/diagrams/fitted.txt keeps
the outcome), the bad ones were bad for a reason dot cannot see: the
timeline is a left-to-right chain (a strip at 2.7 pt type in a pocket
column), the UN chart a tree with thirty leaves in one rank (1.6 pt).

- **Reflow** (`reflow.go`): when the layout as written prints its
  ordinary type under the class's size, the diagram is laid out again
  with the other rank direction (TB and LR swap, BT and RL swap), the
  sinks under each node staggered over two or three ranks (minlen 1, 2,
  3 in turn on their edges in, `newrank=true` so clusters do not ignore
  it; Graphviz's unflatten does this for leaves), and both. Candidates
  are judged in the target's box (no height: `fit.tall-aspect`) by the
  scale they would print at, held by the growth limits; the layout as
  written wins unless another gains 10%, in a fixed order. The note
  `reflow` says what changed; `fit.reflow = 0` or `reflow=false` on the
  graph keep it as written. A fixed few candidates, not a search: each
  is a Graphviz run.
- **Spacing** is now a give step for DOT: `nodesep` and `ranksep` at
  `fit.spacing` of theirs, kept when the diagram prints larger with no
  more names unplaced. Type is not a step for DOT: the scale is the type.
- **Straight edges** for dense diagrams (`fit.polyline` edges per node,
  default 2) printed under the class's size, when the source names no
  `splines`: Graphviz's polyline routes, straight segments through the
  same channels, read where curves around the whole graph tangle. Kept
  only when they draw with no more problems than the curves (an error
  ten warnings): on inqwire-packages they crossed a node and are not.

| Diagram | pocket 300 pt, before → after | page 800 pt, before → after |
|---|---|---|
| go-timeline | 2.7 pt (300 × 19) → 10 pt (max-type), TB | 7.1 → 12 pt (max-type), TB |
| un-system | 1.6 → 5.8 pt, LR, leaves staggered | 4.3 → 12 pt (max-type) |
| inqwire-packages | 3.5 → 5.4 pt, RL | 9.3 → 9.2 pt (margin counted) |
| tcp-states | 4.6 → 5.0 pt (spacing) | 12.1 → 12 pt |
| go-nethttp | 3.0 → 3.3 pt (spacing, straight edges) | 8.1 → 8.0 pt (straight edges) |
| arch-git-deps | 1.0 → 1.3 pt | 2.6 → 3.5 pt |

Before is the old scale times the labels' own size (the old report said
14 pt type). The maps' drawings are byte-identical at both sizes.

### Not done

- **Dense graphs stay small.** net/http (40 packages, 190 imports) and
  the git dependency tree (70, 190) are as wide as their edges: dot's
  width there is long edges' virtual nodes, not wide ranks, so wrapping
  wide ranks (tried: pushing every other node of a wide rank down by
  minlen) made nothing narrower and is not kept. `ratio=compress` did
  nothing either. They are not untangled: dense still reads as dense.
  They need about 1300 pt (git) or 490 × 1200 pt (net/http) at the
  pocket floor, which Ask now says, so a host can give them a page; at
  300 pt they report `fit_floor`.
- **Orthogonal or bundled edges are not offered** (done in the routing round, below). Graphviz's
  `splines=ortho` in this build ends some edges away from their head.
  `concentrate=true` gives an edge several route pieces; gv now joins
  them (it read the first only, and drew the arrowhead as a wedge to
  the far tip), so a source that asks for it draws, but the joins cross
  nodes: arch-git-deps drew with 64 warnings bundled against 2, so
  reflow does not choose it. An orthogonal router or edge bundler of
  InqWire's own over Graphviz's positions would be the way.
- Group titles crossed by edges after a change of rank direction
  (inqwire-packages and the UN chart turned left to right):
  `label.title-dodge` moves titles along their band, which edges now
  cross (done in the routing round: the router avoids title bands).
- Folding a long chain into rows (a snake) is not tried: the other
  rank direction already turns a strip into a column.

## The styles round: sheets, paint that moves nothing, the pocket guide

Built from docs/STYLES.md as revised with the first user's feedback; that document is now the
reference, this the reasoning.

- **Package `style`.** Sheets in TOML (`[style]`, `[style.fit]`, `[style.asserts]`,
  `[rule.SELECTOR]`), resolved by name (shipped sheets embedded from `style/sheets`) or file
  (`Lookup`), `extends` chained with cycle detection. The cascade is CSS's: specificity (id,
  classes, type), then rule order as written (TOML's key order from the decoder's metadata, not a
  map's). A bare word that is not a type is a class, so `station` reads as a map's stations.
- **Two phases enforce the split.** `Sheet.Apply(s, PhaseLayout)` runs before layout and writes
  only layout-kind properties; `PhasePaint` runs after `label.Solve`, before the checks and the
  SVG. Each element carries a `Sheet` style layer merged on top of its resolved style, holding only
  what the source left unset (`Scene.Given`: the source's `[style.X]` tables and `[map] font`), so
  the source wins without the sheet needing to know the source's syntax. Drawing-level knobs go to
  `Scene.SheetKnobs` and `SheetGive`, between the defaults and the host's `Knobs`/`GiveOrder`.
- **Which properties are layout-shaping** was decided by what they move, not by habit: line width
  (parallel lines take its room, markers widen), type family, size, weight and slant (names are
  measured before they are placed), marker kind and size, arrows (Graphviz shortens edges by
  them). Paint is colour, fill, text colour, dash, casing, outline width, halo and halo width, and
  the background. The legend is frozen when it is measured (`Scene.FreezeLegend`): its rows were
  grouped by line colour, so a paint colour applied later would have regrouped and resized it.
- **The test is the contract.** `TestPaintMovesNothing` draws every fixture once per paint
  property (taken from `style.Props`, so new ones are covered) and compares an exact fingerprint
  of the layout; `TestPaintInvisibleToLayout` holds that the layout phase writes nothing paint.
  Graphviz's WebAssembly module is not safe for concurrent layouts, so DOT draws are
  serialised (since the asks round by package gv's own lock, for every host).
- **min-type as a hard floor.** On a map fitted to its target, `Scene.TypeFloor` (fit.min-type or
  fit.shrink, else the class's min-font) holds every text at or above it: label styles in
  `Scene.Labels`, sublabels and badges in `label.measureBlock`, legend and note fonts. A scaled DOT
  diagram is judged after scaling as before. At pocket the crowded maps pay for it (Berlin,
  Helsinki, Toronto: 17 errors more, their sublabels larger); the guide maps do not. The first user's probe ("type 7 pt
  (smallest 5.95 pt) … nothing had to give") is a test now.
- **Ask agrees with Draw by construction.** A map's Ask drew a 15% ladder, so its nothing-given
  need could sit a step above a frame Draw fitted (319 against 306 pt). It now draws the target's
  own width too, and bisects each step's bound three times between the smallest fitting width and
  the next smaller one drawn (about 2%), each width drawn once.
- **Pocket fixes, judged on the set.** A name above or beside a station at the rim of a fixed
  canvas gets one more candidate, slid back onto the canvas by up to half its size: Reboleira
  (lisbon-metro at pocket), Hönow, Fauske, Oberhochsteg and Roncesvalles & Howard Park no longer
  clip, and the set has three errors fewer (Berlin and Toronto trade a few names). Boxes flowed
  over the canvas leave the legend room at its side when centring would put it over them
  (aml-boxes). Tried and dropped: widening the margin when a name runs past the edge (a re-solve
  of the whole map for a 1–3 pt overhang: it moved maps with no error and fixed neither), and
  clamping a water feature's place onto the canvas (Mar da Palha: it cost Rio Tejo its place).
- **label.reach** caps the solver's rings (2.4 font sizes, label_far's distance). pocket-guide
  first asserted `label-distance:1.5em` with `label.reach = 1.5`; on the guide maps that left more
  names unplaced or dropped (lisbon-metro, lisbon-suburban) than it gained in closeness, so the
  sheet holds the solver's own limit, 2.4em.

## The routing round: InqWire's own edges, names along lines, angle sets

Graphviz orders the ranks and places the nodes; InqWire now owns the edges between them
when a style says so (package `route`, below `scene`, before the label solver).

### The router

A grid of candidate lines from the obstacles' edges (each node box and group title grown by
`Clear` = 4 pt), the ports' stubs and the midlines between neighbours; A* over it with whole-unit
costs (length, a bend, a crossing of an edge already routed, a group frame, a nearby obstacle, and
a pull towards Graphviz's own route on the rank lines, so the channels dot chose are kept). Ports
are spread along a node's side in the order of the far ends; a side holding more than fits at
`minPort` spills onto its neighbours. Edges are routed shortest first, then ripped up and
rerouted twice, worst first; parallel runs in one channel are moved apart (`nudge`), polylines
pulled taut past the obstacles, splines given rounded corners. Bundling gives edges sharing an end
one port and lets their routes share cells at no crossing cost. Self-loops and named ports keep
Graphviz's routes. All costs are integers; positions are snapped to 1/1024 pt (Floating point).

`repair`, the default, keeps every Graphviz route except those through a node that is not one of
its ends or through a group's title, and reroutes those over the same grid with the kept routes
as crossable obstacles. On the DOT set it changes nothing in five drawings at 800 pt and removes
every title crossing of the UN chart and inqwire-packages (6 `edge_through_label` lines at
800 pt, 13 at 300), at +5 crossings on the UN chart (39 → 44) and +8 on packages at 300 pt.

The full router wins clearly only on the UN chart (39 → 15 crossings at both sizes). At 300 pt it
also wins on net/http (1416 → 1372) and packages (43 → 40), but at 800 pt it loses on both
(1439 → 1452, 43 → 55) and leaves one tcp-states name unplaced, and it loses on the git tree at
both (328 → 571): dot's crossing minimisation over virtual nodes beats a greedy router on a
dense DAG. Bundled, the UN
chart has 2 crossings and net/http 1132, but a trunk reads as one edge, which a reader of a
dependency graph does not always want. So both are offered, neither is the default. Tried and not
kept: grid lines along group frames (routes rode the frames), a guide cost on every row
(staircases), a spline as a pulled polyline rounded (diagonals through the ranks).

### Names along a line

`Label.Angle` turns a name about its centre, in 5° steps from a table of sines (no `math.Sin` in
a decision). `Label.Box` is the turned text's bounding box, so code that knows nothing of angles
stays conservative; the solver and checks decide on the turned rectangle itself (polygon overlap,
lines and ink in the label's frame, turned cover of an area). An area's name gets places centred
across its feature, walking along it from its anchor (up to `AreaReachEm`), turned to the local
direction of the feature, never steeper than 60°. Edge names are turned only at
`label-rule = "along"`. Paint moves nothing: the angle is part of the paint test's fingerprint.
A name is turned as a whole; letters set one by one round a curve are not done.

### Angle sets

`metro.Options.Angles` is the step (45, 90, 60); the schematic cost, the straight test, the
one-corner routes (the set's two directions either side of a link) and coastline simplification
take it. The octilinear code path is unchanged, so octilinear maps draw as before.

### Not done

- The router does not change Graphviz's node order; a crossing-poor order for a dense DAG is
  dot's job, and dot does it better than routing after.
- Bundles are not drawn with a visible split marker.
- tcp-states with the full router at 800 pt leaves one edge name unplaced (`rcv ACK of FIN`).

## The asks round: what InQuire 0.21 asked of Ask, sheets and errors

InQuire 0.21.0 embeds 0.5.0 with style sheets; its author listed nine gaps. Each is closed in the
general layer it belongs to.

### Ask: cost

Ask was the main cost of a nine-map pocket guide. It drew a 15% ladder from twice the target's
width down, one width at a time, then bisected each step's bound; it drew the target's width that
the host's Draw had just drawn; for maps it never looked at its context; its bounds were package
globals. Now:

- **A grid and a search per step.** Widths lie on a grid 2% apart (`AskOptions.Step`) from a
  quarter to twice the target's (`Min`, `Max`), the target's own at index 0; the grid is made by
  repeated products each rounded on its own, so every platform has the same widths. Every width
  is drawn with the whole give order, and the drawing says how many steps of it the map gave to
  fit (`fitAt`). Step k fits at a width when `fitAt <= k`.
- **Down from the target, or up to a boundary.** When the target fits having given k steps,
  the need is where the run of fitting widths that holds the target ends below; else it is a
  boundary between the target and the widest found by probing (the lowest width seen to fit above
  the highest seen not to), the widest drawn first, so a map that fits nowhere (Berlin at
  pocket) is answered after one drawing. Each round draws `Probes` (4) widths evenly between the
  widths known to fit and not to fit nearest that boundary; a width drawn for an earlier step
  counts without drawing.
- **Parallel, deterministic.** A round's widths are fixed from what earlier rounds found, drawn on
  up to `Workers` goroutines and recorded by index, so the answer depends on `Probes`, `Min`, `Max`
  and `Step`, never on scheduling (a test compares one worker with eight; `-race` is clean).
- **A prior Draw.** `AskOptions.Prior` takes the host's `Draw` result for the target: Draw keeps a
  copy of its fit report and print size and a key of the source (SHA-256) and options, so a later
  `ScaleBy` does not matter and a result of another source, target, give order, knobs, family,
  fit or host sheet is ignored.
- **Cancellable.** `maplang.DrawContext` checks its context before each layout and after the
  layout and the label search; `label.Options.Done` and `metro.Options.Done` end the solver's
  passes and the schematic's rounds early. A cancelled Ask or Draw returns the context's error,
  never a drawing made in part.

Measured with `INQWIRE_ASKBENCH` (askbench_test.go), pocket-guide in a 252 pt pocket column, the
host's Draw handed in as Prior, on the 8-core VPS:

| | before | after |
|---|---|---|
| Ask, the nine guide maps in all | 39.9 s | 14.3 s |
| lisbon-metro | 13.2 s | 4.2 s |
| mts | 5.9 s | 2.8 s |
| Berlin (fits at no width) | 172.5 s | 27.2 s (one drawing, at twice the width) |
| the nine, one width at a time (`Workers = 1`) | 39.9 s | 33.5 s (prior left out: 36.6 s) |
| the nine asked at once, as InQuire's Ahead does (wall) | | 10.2 s (`Workers = 1`: 13.8 s) |

Most of the gain on the guide is parallelism: drawn one at a time, the grid search costs about
what the ladder did (lisbon-metro 14 widths, 9.7 s against 13.2 s), and the prior saves one width
a map. The real savings in work are the prior and a map that fits nowhere (Berlin). Each Ask
draws up to 4 widths at once on top of a host's own parallelism; a host with its own pool passes
`Workers = 1`, and its Measurer must be safe for concurrent use.

### Ask: one answer whatever the give order

Ask with `Give = {}` and the first step of a full Ask disagreed (the author's mts: 309.85 against
230.97 pt; here, at a 200 pt target with min-type 7: 289 against 272.75). Fitting is not monotone
in width: mts fits at 272.75 pt with nothing given and not at some width above it. The old ladder
stopped at the first width where everything given failed, which with `Give = {}` is the first
failure of any kind, and each step's answer was the smallest over every width drawn, including
those drawn to refine other steps. So the answer depended on which other steps were searched.
Neither number was "right"; the order of the search decided. Now each step reads only its own
predicate on widths chosen from it alone, so a shorter give order's needs are a longer one's
first by construction (`TestAskPrefixAgrees`, which also draws a frame of each need's width and
finds it fitted having given no more, at that size and type). The price of a non-monotone map is
explicit: its need is a width that fits beside one that does not, found from the target, not the
smallest lucky width anywhere. Several guide needs moved for that reason. lisbon-metro with nothing
given (drawn with `Give = {}`): 295 pt does not fit, 301–320 pt fit, 332–346 pt do not, 353 pt
fits; the old ladder answered 309.51, the new search, whose probes at 289 and 332 pt failed and
at 362 pt fitted, answers 352.86 and steps over the run at 301–320. cp went from 207.89 to 247.06
pt the other way: the run of fitting widths holding the 252 pt target ends at 247.

### Graphviz lock

go-graphviz runs one WebAssembly module per process. Package gv holds a mutex around every call
into it (`Parse`, `Layout`, hence `Engine`, `Draw`), checking the context before and after
waiting; the tests' own lock is gone and a test draws from eight goroutines at once.

### Sheets: the host's fit, a house sheet, origins

- `Options.Fit` is the host's fit and wins over `[style.fit] fit`; Draw and Ask both apply it.
- `Options.DefaultStyle` is used only when the host gives no sheet and the source names none. A
  sheet the source names that cannot be used is not replaced by the house sheet (the author asked
  for that one): the drawing is drawn in none with `style_unresolved`, an error, instead of Draw
  failing as before: a missing sheet is a problem with the drawing, not an unreadable source.
- `Result.Sheet` and `SheetFor` say which sheet, from where, and the fit, so a host need not
  parse specs (InQuire parsed DOT with Graphviz for this).
- Assertions carry `Origin` from where they are made: the reader's are the spec's, a sheet's are
  marked as appended, `Options.Assert` and `Result.Assert` are the host's. The same text from a
  spec and a sheet stays two outcomes with two origins.

### Errors with a place

The TOML decoder gives a place only for syntax errors, and puts an error at a line's end on the
next line; the place is recounted from its byte offset. A key the reader rejects has none from the
decoder, so `internal/tomlpos` finds the line that writes the key path (table headers, dotted and
quoted keys, multi-line strings skipped), or the longest written part of it. `style.Error` and
`maplang.Error` carry `Line` and `Col`.

### extends

A sheet file's extends is relative to its own folder, then from the top (what 0.6 did, kept so
existing bundles work), `/name` from the top only; cycles are detected on resolved paths.

### The pocket guide at 252 pt

pocket-guide's `legend-clear` failed on interurban and cp-porto in a 252 pt column: the legend
keeps its type while the map narrows, and no place along the edge was free. A legend on a canvas
that is not fixed already goes below the drawing; a map fitted to a width has a free height too,
so when the best edge place still covers a station, hub or line, the canvas grows by a band for
the legend below the map (above for a north corner; `legend.band = 0` keeps it on the map). The
set's problems.txt is unchanged (its maps are drawn as written, mostly with heights or clear
legends); TestFamily's crowded case now turns the band off to keep testing fitting. Shipped sheets
are tested at 252 and 300 pt.

### min-type above the class's type; counts that reconcile

The first user's MTS at 306 pt with min-type 12 printed every name at 12 pt (the hard floor) but
was laid out for the class's 7 pt, so names collided, and the report said "type 7 pt … under the
12 pt floor" with fit_floor, while Ask answered at 7 pt. A floor above the class's type is now the
type the map is laid out at from the start (`fitPass` starts with `Fit.Font` at the floor, so
line widths and markers scale with it); type cannot give below it, the other steps give as usual,
and Ask's needs are at 12 pt. The fit note named "4 left out" while fit_floor said "1 names find
no place": different counts with one word. Now the note says "N left out by giving way: …" and
"N still without a place: …" (`FitReport.Unplaced`), and fit_floor names the unplaced and adds how
many were left out besides; a test holds the count to the label_unplaced lines.

### The band on the whole set

At pocket widths with the set drawn by width (no sheet), the band takes errors at 252 pt from 248
to 97 and legend problems from 88 to 3, at 300 pt errors from 132 to 69 and legend problems from 34
to 1, warnings 672 → 539 and 362 → 380. What remains (norway-rail at 252 pt, three; Helsinki at 300
pt, one) is not looked into yet. The band is used only when every edge place
covers something, not only the cheapest.

### Not done

- Ask still draws whole fitting passes; a pass that could resume from the state another width
  reached would cost less.
- A non-monotone map's needs depend on the grid; a host that wants a frame robust to nearby widths
  should still draw at the frame it settles.
- tomlpos finds keys written on their own line; a key inside a multi-line inline table is placed
  at the line of its table.

## The dense round: what makes a dense directed graph readable

The routing round showed that net/http and the git tree are tiny and tangled because of their
layout, not their routes: dot's width is long edges' virtual nodes. This round asked what the
long edges are. Two new real graphs joined the set to judge on more than two (provenance in each
header): `go-types.dot`, the standard-library packages go/types depends on (38, 180 imports), and
`cmd-go.dot`, the go command's own packages (47, 246), both from `go list -deps -f`.

### Transitive reduction (graph.reduce, the reduce property)

In an import graph most edges are implied by longer paths: net/http imports errors, and so do
bufio, io and strconv, which net/http imports too. Of net/http's 194 edges 123 are implied, of
the git tree's 186 73, of go/types' 180 and cmd/go's 246 most. Those edges are exactly the long
ones: they run from the top rank to the bottom past everything between. `scene.Reduce` leaves
them out (the transitive reduction: what reaches what is unchanged), moving them to
`Scene.Omitted` with the node a longer path runs through. It never leaves out an edge that says
more than its ends (a name, a port, a line, a look other than most edges have, Extra such as
minlen), a self-loop, an edge on a cycle (both ends in one strongly connected part), or anything
in an undirected scene; edges are judged in scene order with bitset reachability, integers only,
and the outcome does not depend on node order (a test on random graphs holds reachability and
order independence).

Losing data only when there is no other way decides the default, `needed`: drawDOT first
searches reflow's layouts with every edge; only when the best still prints its type under the
size class's size does it search them again reduced, and keeps the reduced layout when it prints
the type at least `reflowGain` (10%) larger. The variant carries `reduce`, so Ask lays out what
Draw kept. `always` is for a dependency graph, where reachability is the point; `reduce=true` or
`false` on the graph override. What is lost is said: `edges_omitted` (info) names how many of how
many edges, three by example ("net/http → errors via bufio"), and the switch that draws them; the
fit report's reflow says "implied edges left out"; the DOT written back keeps them as edges with
`iw_omitted=implied`, read back as left out. The topology an assertion reads (`connects`) still
sees them.

| Diagram | pocket 300 pt: type, crossings | page 800 pt: type, crossings |
|---|---|---|
| go-nethttp | 3.33 → 4.24 pt, 1416 → 47 | 8.01 → 10.01 pt, 1439 → 54 |
| arch-git-deps | 1.27 → 2.03 pt, 328 → 68 | 3.45 → 5.51 pt, 328 → 68 |
| go-types | 2.28 → 5.35 pt, 1047 → 39 | 6.19 → 11.57 pt, 1047 → 45 |
| cmd-go | 1.85 → 4.75 pt, 2307 → 7 | 5.01 → 10.48 pt, 2307 → 12 |
| inqwire-packages | 5.36 → 6.40 pt, 51 → 4 | 9.19 pt, as written (fits) |
| tcp-states, un-system, go-timeline | unchanged (nothing implied) | unchanged |

At 800 pt two dense graphs that were under the 6.5 pt floor (go/types, cmd/go) now print at 10
pt and more, and net/http, which fitted at 8 pt, at 10 pt with a twenty-sixth of its crossings.
No warning was added anywhere; the maps never pass through it (their problems.txt is unchanged).

**The default's cost.** `needed` fires on reflow's trigger, the size class's size (8.5 pt at
page), not the floor (6.5 pt). So net/http at 800 pt, which fitted at 8 pt with nothing given,
now leaves out 123 of its 194 edges. That is chosen on purpose: at 8 pt with 1439 crossings it
fitted by type and did not read; type is not the only measure of a readable dependency graph.
A floor-triggered default would keep those edges there (Open for Joop).

An edge's Extra counts as part of its look, as its paint does: tool-written DOT with
`edge [weight=2]` gives every edge the same attributes, and the edge with an attribute of its own
(a minlen) stays.

### Hubs (graph.hub), off by default

After reduction the git tree still has glibc with 19 edges in from every rank. `scene.Hubs`
treats a node at least `graph.hub` of the nodes point to (and at least `HubMin`, 6) as a hub: the
edges into it go to Omitted and its name gets a second line ("18 more edges in", `Label.Sub`); an
edge that is its tail's only one stays, so nothing floats. On the git tree at 0.2: crossings 68 →
31 (25 in the dependencies sheet), type 5.51 → 6.06 pt at 800. It loses more than reduction
does (which packages link the hub directly), gains little type and, on inqwire-packages at 0.2,
takes the edges into geom and scene that are the point of an architecture diagram, so it is no
default; the dependencies sheet sets it. Stub nodes (a small copy of the hub under each user)
were tried by rewriting the DOT: 34 crossings but type 5.0 pt at 800 and 19 more boxes; not kept.

### Tried and not kept, with numbers

Each was prototyped by rewriting the reduced DOT (graph.reduce = 0 so nothing else moved) before
any code, judged at 300 and 800 pt:

- **Folding to the target's aspect** (a width-bounded layering, Coffman–Graham style, given to
  dot as `rank=same` groups, widths 4, 6, 8): no gain anywhere (at 300 pt git 1.8–1.9 pt against
  2.2, go/types 3.9–4.3 against 5.35; at 800 pt git 4.9–5.3 against 5.9, net/http 8.7–8.9
  against 10.7, go/types 8.7–9.5 against 11.6). Bounding a rank's nodes does not bound its virtual
  nodes; after reduction too, width is long edges, and reflow's other rank direction is the fold
  that works.
- **Clusters by package path prefix:** net/http 4.72 → 3.50 pt and crossings 47 → 100 at 300,
  go/types 5.35 → 4.13 pt; clusters constrain dot's ordering. (One cluster round all of cmd/go's
  internal packages printed it larger, 6.5 pt at 300, an artefact of how dot ranks a cluster,
  not a rule.)
- **Rank assignment that shortens long edges** (network simplex weights): dot already minimises
  weighted edge length, so weights only move which edges are short. Weight 1 + the head's
  in-degree, or 1 + in-degree × the tail's out-degree, both lost at both sizes (800 pt: git 5.1
  against 5.9 pt, cmd/go 9.3 and 7.4 against 10.5, go/types 10.8 against 11.6; crossings about
  level). What made edges long was that they were implied.
- **Edge concentration:** on the reduced graphs InqWire's router (`edge-router = "inqwire"`) now
  beats Graphviz on crossings (net/http 54 → 33, git 68 → 52, go/types 45 → 32, cmd/go 12 → 5 at
  800 pt), and bundled (`edge-bundle`) more (23, 44, 27, 0), with no `edge_through_*`, the
  reverse of the full graphs in the routing round. It wins on numbers and is not adopted: on the
  contact sheet its runs hug node frames (container/list and unicode/utf8 drawn as if doubly
  framed), and a trunk splits at a bus where a reader cannot tell which tail reaches which head
  (net/http's fan-out), which is the question a dependency graph answers. Both stay options.
- **Nodes no larger than their labels** (no 54 × 36 pt Graphviz minimum): +2–12 % type, git
  still under the floor, un-system's crossings 44 → 66.

### Cluster titles where Graphviz kept room

A diagram ranked bottom to top (inqwire-packages) has its cluster titles at the foot of the box,
where Graphviz kept room; InqWire drew them at the top, over the top rank (six warnings at 800 pt,
and at 300 pt once reduction let it print as written). gv now reads the cluster's `lp` and puts
the title in the half Graphviz chose; inqwire-packages draws with no warnings at either size.

### The dependencies sheet

`dependencies` extends `technical` with `reduce = "always"` and `graph.hub = 0.2`. On the set at
800 pt: git 6.09 pt with 25 crossings, cmd/go 1 crossing, inqwire-packages 12 pt with 5; the
diagrams without implied edges draw as in `technical`. It earns its place as the one name a host
gives a `go list` or package-manager graph.

### Not done (limits)

- **Pocket width is still too small for the dense four.** At 300 pt net/http prints at 4.2 pt,
  go/types 5.35, cmd/go 4.75 and the git tree 2.0–2.2 (floor 5.5); they report `fit_floor`, and
  Ask says the frame they need. The git tree is a 73-package tree of depth 23 whose breadth is
  real (seventeen leaves under curl, gnutls, krb5 and pam); no layered drawing found here puts it
  at the floor in 300 or 800 pt (6.1 pt with hubs, floor 6.5). Ask's needs, everything given:
  git 798 pt wide at 5.5 pt (942 pt at the page's 6.5), net/http 386, cmd/go 346, go/types 308
  (was about 1300 pt for git and 490 × 1200 for net/http).
- go/types at 300 pt misses the floor by 0.15 pt.
- Hubs on a graph where the hub is not a base library (an architecture diagram's core package)
  hide what matters; the property is a choice, not a detector.
- DOT written back keeps a hub's edges as `iw_omitted=hub` and the hub's second line is not
  written, so read back the note says the name carries the count while it does not; the
  layout-carrying round trip of hubs is not done.
- inqwire-packages at 800 pt: its foot title "core (standard library only)" is ringed by edges
  the repair router took round it; no warning, but busy.

## The pocket round: what InQuire 0.22 found adopting 0.7

InQuire 0.22 embeds 0.7 and its pocket guide (nine maps, a 105 × 148 mm page, columns 189.64 ×
294.48 pt) showed what the API still lacked. Judged on the whole set (maps and DOT) at 252, 300
and 800 pt (internal/sheet), and on the guide maps in pocket-guide at 252 × 391 and 300 × 466
(`-h`, `-fit`), against a frame fit at those boxes (what InQuire did with a map too tall for its
column).

### A width fit with a height cap

A width fit drops the height; InQuire redrew a map too tall for its column as a frame, which has
no legend band, so the legend sat on the map (legend-clear on cp, interurban, cp-porto). Now a
width fit takes `Target.Height` as the most it may print. A map is drawn at the width; taller than
the cap, it is drawn again narrower with its height still free (`drawMap`): a map prints as tall
as its canvas, a fixed share of its width, plus what does not scale (band, margin), so the first
width tried is where that line meets the cap; then the line through the narrowest too tall and the
widest that fits; at most four more drawings, stopping within 2 pt or 1% of the cap, widths
rounded down to 1/100 pt (deterministic). Each is fitted afresh in the class asked. On the pocket
column cp narrows to 155.92 pt (291.94 tall), interurban to 157.57 (294.48), porto to 151.88,
cp-porto to 175.48; all keep their band. A DOT diagram is scaled into width × cap. Kept as a
width fit (not a new fit name): a width fit that overflows the box it was given was never what a
host wanted, and `Target.Height` stays 0 inside, so everything keyed on a free height (the band,
reflow's judged box, the report) works unchanged. Ask draws the target's own width capped (a
Prior must be drawn with the same cap, `drawnFor.cap`) and the other widths free: capped, every
wider width narrowed back to about the same drawing at up to five drawings each, and the needs of
maps that never fit at the target (mts, amp) turned into "no frame holds it".

Narrowed widths are arbitrary ones, so a name set flush with the edge showed what was always
there: the solver let 0.01 pt² lie past the canvas, the check none ("runs 0.0 pt past"). Both now
take `label.OffCanvasSlack`.

A narrowed map can lose its band: cp-porto's legend (its longest entry "Braga, Guimarães, Marco de
Canaveses, Aveiro") was wider than the narrowed canvas, so the band was refused and the legend
covered Aveiro. A one-column legend wider than its canvas now breaks long entries at word gaps
(`Legend.Wrapped`, drawn line under line).

### Content keeps its class; no sheet; Ask that already fits

- A content fit with a class is the drawing at its own size judged in the class: a map is fitted
  to its own `[map]` size (else its canvas) with the class's type, which is exactly a frame of its
  own size in the class (a test holds that); a DOT diagram as laid out, scaled so its type prints
  at the class's size (pocket 7 pt, poster larger), with a fit report in the class. InQuire's workaround (a frame with the class alone) drew a pocket map at the
  class's 400 pt instead, which is not its own size.
- `Options.NoStyle`: no sheet, said (`SheetNone`), where InQuire handed an empty sheet.
- `AskOptions.NotBelow`: a step that fits at the target is the target's own drawing; with a
  Prior that fits, no drawing at all. A mode, not the default, so needs and notes elsewhere do not
  move. On InQuire's A4 guide with it in its flow: `check` 13.4 s → 7.9 s (median of three, 8
  shared cores).

### node_clipped in pocket frames

The schematic snapped each station to its nearest free grid point with no bounds test; the grid is
at least 14 pt, and the give step spacing narrows the margin to half the type, so the nearest point
could lie half a cell off the canvas (fanzeres at x 190.15 on a 189.64 canvas), and the moves
tested only a station's centre (faro, 1.9 pt in with a 2.9 pt radius). Now snap takes the nearest
free point that keeps the whole marker on the canvas (within three rings; else as before), the
moves hold the marker, hub members spread along a capsule are moved onto the canvas together, and
a margin wider than half the canvas keeps the centre (at Ask's narrowest widths it mirrored the
map). The reach held is the marker as drawn: a station carrying two lines grows after placing
(sizeStations, 12 → 14 pt), which the first version missed (mts at 306 pt, min-type 12, Cacilhas
0.6 pt past in a 306 × 600 frame); the bundle's width is known before routing, so the schematic
takes the grown size. The set at its own size and at 800 pt is unchanged (what changed at 252 and
300 pt, with the legend changes below, is listed under "Not done").

### The band covers nothing

norway-rail at 252 pt: the band began at the old canvas edge, where a station brought there by the
narrowed margin sat. It now begins clear (`legendClearance`) of the lowest (highest, above) thing
drawn. Helsinki at 300 pt: a name with no free place was drawn under the band's legend; a band's
legend now costs a name as the canvas edge does (`LegendOverlap` 200), a legend on the map still
as a label. Tried first for every legend: Berlin at 300 pt then chose another auto-expand factor
(3 → 2.2) and drew 66 crossings, not 20. Berlin's auto-expand choice is chaotic under any change
to the solver's costs (it compares problem counts of probe drawings): with the band-only weight it
still flips at 300 pt (crossings 20 → 66, warnings 133 → 181) and gets better at 252 (errors 33 →
30); without it the reverse. Kept, as the rest of the set gains (totals below).

### DOT sheet files without Graphviz

`dot.NamedSheet` reads a DOT source's tokens (IDs, numerals, quoted strings joined by +, HTML
strings, comments, # lines) for the root body's `style =` and `graph [style = …]`, the last one
set, ignoring subgraphs, clusters, node and edge lists. A test compares it with Graphviz's own
reading on every DOT fixture and twenty sources made to mislead it. `SheetFor` and Draw use it.

### Not done

- **Ask passes resumable from another width's state.** Ask's grid is anchored at each target's
  width (index 0), so two targets share no widths and no samples. To resume, the grid would be one
  absolute ladder (widths 1.02^k pt, the target's width added as its own point so a Draw at the
  target still agrees with the need), `Needs` would carry the samples it drew (width → fits after
  k steps, printed size, type), and `AskOptions` would take them back, valid only for the same
  source, options and cap (the drawKey without the target). About a day; it changes every map's
  needs slightly (the grid moves).
- Berlin's auto-expand choice (above).
- The cap search is at most five drawings of a map. InQuire's pocket guide (with the changes the
  handover lists) checks in 26.7 s, not 19.9 (median of three): the narrowed maps cost their
  search in Draw and once more at Ask's target width. Sharing the search's drawings between Draw
  and Ask (keyed by width, never within one round, where finishing order would decide) would win
  most of that back.
- **On InQuire's guide** (a scratch copy with those changes, InqWire here): pocket page
  legend-clear 3 → 0, legend_overlap 7 → 0, node_clipped 2 → 0, errors 40 → 36, the last map still
  on page 17. The trade: porto narrowed to 152 pt leaves two names unplaced (was one) and four
  terminus assertions fail (names float off their ends); lisbon-suburban (narrowed to 164.5 pt)
  three names clipped and three more unplaced. A4: errors 1 → 0, warnings 21 → 23 (two label gaps
  on lisbon-suburban, 3.1 and 3.5 pt for 4.2), 13.4 s → 7.5 s.
- **Whole set** (252, 300 pt pocket; 800 pt page): 800 unchanged; errors 105 → 99 at 252, 71 → 70
  at 300. Moved: berlin (above), helsinki, norway-rail, lindau (+1 error at 252), prague (-2 errors
  at 300); every map at its own size unchanged (goldens).

## The steady round: the first user's cliffs, stable choices, Ask that resumes

The first user of 0.9 (InQuire's handover 109) found two regressions; they came first.

### The cap cliff

The MTS in a 306 pt column under a height cap drew 176 × 220 pt at a 220 pt cap with 6 errors,
and at 210 pt collapsed to 101 × 126 pt, far under the cap, its legend over every station (60
errors). The narrowing assumed a drawing's height falls smoothly with its width. It does not: the
legend keeps its type, so at some width its band no longer fits beside the map and is refused,
the legend lands on the map, and the height drops by the band's at once. The search, seeing
"fits", kept narrowing between that and the next width too tall. Traced at the 220 pt cap: 306 →
382.5 tall (band), 176 → 304 (band), 108.6 → 135.8 (band refused), 142.3 → 261.7 (band), 131.1 →
163.9 (band refused, kept).

Now, by construction:

- A narrowed drawing narrower than where the map without its band meets the cap, that fits only
  because its band was refused and whose legend covers something, is not kept; it bounds the
  search below and the next width is halfway back to the narrowest too tall.
- When no narrower width is kept, the map is drawn as a frame of the column's width and the cap
  (what 0.22 did, where the legend has the room beside the map), never shrunk under its type.
- When the widest width that fits still has errors, or its legend on the stations, the frame is
  drawn as well and the better kept: a legend clear of the map first (the narrowing exists for
  that), then the fit's own judgement below; the narrowed on a tie. `FitReport.Framed` says so.
- `FitReport.FreeHeight` is the height at the target's width when the cap bound it, for maps and
  DOT, and the note says it: "at most 294.48 pt tall (narrowed: 346.35 pt tall at 189.64 pt
  wide)", "(framed: 382.5 pt tall at its width; …)", "(the cap bound it: …)" for a diagram.

MTS at 306 pt, caps 300 to 180 in 10 pt steps (no sheet, min-type 7): every cap prints exactly
306 × cap, framed, with 0 or 1 errors (was 1, 3, …, 28 at 220, 51 at 210). porto, interurban, cp,
lisbon-suburban: every cap prints at the cap; cp narrows down to 260 pt and is framed below;
errors grow with a smaller cap without jumps (lisbon-suburban 2 at 300 to 51 at 180, a dense map
in a box a third its height). `TestCapNoCliff` holds the printed height and the floor on mts,
interurban and porto. In the pocket-guide column (189.64 × 294.48) porto is now framed (no names
off its ends; legend clear) and cp, interurban, cp-porto stay narrowed.

A DOT Ask takes a Prior drawn under another cap when that cap did not bind (`FreeHeight` 0),
the new one is not reached either, and the type was at the class's size: Draw's choices read the
cap only through a reflow search (made only for type under the class's) and the spacing step's
scale, which the cap did not hold. `TestDOTCapReport` (tcp-states at 600 pt: same needs, fewer
layouts; a prior whose cap bound is not taken).

### Give keeps fewer errors

With min-type 12 the first user's MTS gave minor-labels and spacing, which left as many names
without a place as nothing given, so both were undone though they drew with fewer errors (no name
clipped by 21.5 pt, no overlap, the terminus assertion held). The give pass compared names
without a place only. It now compares errors first (`maplang.Better`; the unplaced are errors
too), then names without a place, the earlier on a tie: a name left out and reported beats one
drawn clipped or over another. `TestGiveKeepsFewerErrors`.

A content fit the host scaled under the floor said "nothing had to give; type under the 7 pt
floor"; it now says "nothing had to give at the size it was fitted to; the host scaled it by
0.55: type 3.82 pt, under the 7 pt floor".

Measured on the whole set (both changes): 252 and 800 pt unchanged; 300 pt errors 70 → 69;
190 pt 241 → 231; 170 pt 421 → 376; 150 pt 849 → 814; the set in pocket-guide in the 189.64 ×
294.48 column 411 → 371 (porto 4 → 1, berlin 83 → 58), at 252 × 391 195 → 157 (norway-rail 62 →
24, legend problems 57 → 22). No map gained errors.

### Choices that hold still

A map's enlargement of a crowded centre (`expand.grow`'s `GrowFactors`, the automatic centre's
`AutoFactors`) is chosen on probe drawings, each with nothing given. Their problem counts move with
any small change to the solver's costs: Berlin at 300 pt flipped from 3 to 2.2 (crossings 20 →
66) on a cost change elsewhere last round. Dumped per factor, the probes' scores move by 2% for
one name a letter longer (Berlin at 252 pt: 2.2 from 5509 to 5624, its rival 3 at 5388), and on a
small map by two errors (lisbon-suburban at 300 pt: factor 1.25 from 53 to 74 for a 5% change to
the consistency weight, the plain map at 75). Comparing each candidate with a running best decided
by whichever noise came last.

Now:

- **Every candidate is scored, then one rule picks** (`steadyChoice`): the map as written (the
  plain map for the automatic centre) is kept unless another candidate is better by more than
  `ChoiceSlack` (3) or `ChoiceShare` (4%) of the best score, whichever is more, or draws with
  nothing left to fix while it does not; then the best wins, the smaller factor on a tie. The
  comparison no longer depends on the order the candidates came in.
- **Crossings count, as errors** (`choiceScore`: an error 10, a warning 1, a name left out 1, a
  crossing of lines 10). The candidates share the crossings the network makes anyway; what one adds
  is a knot of the layout, which no label cost or name moves. On Berlin they set the factors far
  apart, beyond the noise (at 300 pt crossings 264, 271, 129, 70 for 1, 1.6, 2.2, 3).
- **The legend's places are ordered strictly**: costs quantised (`Q`) and compared exactly, the
  fixed order on a tie, where an epsilon in the comparison was no order at all.
- `TestChoicesSteady` draws every map of the set as is, with the preference and consistency
  weights 5% off, and with one name a letter longer, at 300 pt (`INQWIRE_STABILITY=full`: 252, 300
  and 800 pt), and fails on any choice that differs.

Measured with the full test: the old rule flipped three choices (berlin at 300, lindau at 800,
toronto at 252). Tried: a margin alone (first within 4% of the best) flipped six, since it moves the
cliff and the noise is larger; with crossings counted one; with a slack of 25 none, but that kept
small maps plain whose growth is clearly better at their own size (lisbon-suburban 16 against 10,
lisbon 23 against 10: goldens and Muĉjo's clean maps broke), and cost 7 errors at 252 pt. Kept:
the rule above, which flips two, both small maps at 300 pt between the map as written and a grown
centre (lisbon-suburban, porto). Their probes move by two errors on these changes (lisbon-suburban's
factor 1.25 from 53 to 74 with the consistency weight 5% off, the map as written at 75); no margin
that lets a small map's clearly better factor win holds that. The test logs them as known.

On the whole set (against the drawings after the cap and give changes above): 300 pt errors 69 →
63, warnings 429 → 367, crossings 335 → 276 (Berlin 66 → 20, Helsinki 38 → 30); 800 pt errors 3 →
3, warnings 59 → 67 (three maps keep their factor as written, a warning or two each); 252 pt errors
99 → 106, all but one from toronto (grown → as written, 12 → 20; one of the old rule's flips, its
probes 46, 33, 41, 17 at its own size); 150–190 pt errors 1421 → 1413; the guide sheet 371 → 368 and
157 → 159. Goldens: every map at its own size draws as before (problems.txt unchanged; lisbon's
golden SVG unchanged).

### Ask resumes

Ask's grid was anchored at each target's width (index 0), so two targets shared no widths and no
drawing could be handed on. Now the widths other than the target's are the rungs of one ladder,
(1 + `Step`)^k pt rounded to 1/100 pt (made by repeated products, each rounded on its own and none
added: identical on every platform), from `Min` to `Max` times the target's; the target's own
width stays index 0, so a Draw at the target still agrees with the need. `Needs.Samples` carries
every width drawn free of a cap (whether it fits having given what, its printed size and type)
and those it was handed; `AskOptions.Samples` takes them back, `MergeSamples` joins several. They
are keyed by Draw's key without the target's width and height, with the size class and the
frame's proportions, so samples of other knobs, sheets, give orders or sources are ignored. A
Draw's own drawings free of a cap (the target's, the cap search's) come along with a Prior.

The samples are a cache, not knowledge: the search reads only what it asked for in its own
rounds, and a width found among the samples counts as drawn without a drawing. So the answer is
the same with or without them (a non-monotone map's need would otherwise depend on which targets
were asked before; InQuire asks several at once). `TestAskSamplesResume` holds that on cp-porto
in the pocket-guide sheet, 252 × 391 under a width fit: cold 11 drawings; the same Ask with its
samples 1 (the target's capped drawing, which is not a free sample); the same width under a 600 pt
cap 11 cold, 1 with the 391 pt samples (only the target's own capped drawing is new: the cap
search's other widths are reusable across caps); at 300 pt 11 either way (its search stays near
its own target and shares no rung with the 252 pt one; before the choices above changed cp-porto,
15 against 8).

Wall time of one cold Draw + Ask (askbench, median of three, on a shared VPS: noisy, runs within one
config vary by up to 1.8×), 0.9.0's code against this round: the guide maps at 189.64 × 294.48
26.6 → 24.0 s, at 252 × 391 41.2 → 18.4 s, at 300 × 466 17.6 → 20.6 s; Berlin at 252 pt 50.7 →
60.6 s. A cold Ask is not made faster by the samples, which pay off on the next Ask; the changes
here are within the noise but for 252 × 391 (the cap search no longer narrows below the width
that meets the cap).

The grid moved from widths relative to the target to the absolute ladder, so every map's needs
moved slightly (by under one 2% step).

Not done: snapping the cap search's widths to the ladder (so Ask's other widths could take them)
was tried and bought nothing on the guide (cp-porto with a Prior: 14 drawings either way; Ask's
probes are spread over its range and seldom land on the narrowed width), and it cost the narrowed
width up to 2%, so it is not kept. The target's own capped drawing is not rebuilt from samples:
it would need the frame's judgement (errors, the legend) in every sample.

## The curvy round: the crowded centre under flowline (handover 110)

The first user drew his Lisbon suburban map with ferries (lisbon-suburban-ferries) in a curvy
sheet and found the centre cramped beside his hand-drawn map: Cais do Sodré and Belém colliding,
label_far Entrecampos 30.1 pt, label_gap Belém / Belém pier 1.1 pt, lines through Cacilhas, Cais
do Sodré and Terreiro do Paço.

**What his render was.** Not this version's flowline: every link a straight cubic (collinear
controls), the ground white, the centre enlarged 2.6 times (not grown). It is not reproduced here:
this version in flowline grows the centre to 4.68 and draws without label_far or label_gap; in
the schematic sheet it keeps 2.6 and reports his gap and his three lines through names, but not
label_far, and its positions are close to his render's but not the same.

### Centre metrics

A crowded centre is now measured, not judged by eye (`check.CentreOf`, docs/MAPS.md
"Assertions"): the stations within `centre.reach` (1.5) times the enlarged centre's radius
(`Scene.Core`, set by maplang from `expand` or the automatic centre's place), else the densest
core (the automatic enlargement's radius, by geography when the stations have it, so every sheet
measures the same stations); their names' least gap to any name, overlaps, names far from their
station, names with a line through them, and the least spacing of named stations, gaps and
spacing in em of the type, so the numbers do not depend on the scale a map is printed at. The reach is
wider than the enlargement because the names just outside it crowd against it: at 1.0 the
reported Belém and Entrecampos (3.03 and 3.9 km from the middle of a 3 km enlargement) were
outside. The `centre-*` assertions hold a map or sheet to them; the contact sheet prints them.

**His hand map in numbers** (`internal/handmeasure`; the numbers only are kept, in
`maplang/testdata/maps/centre-targets.txt`): 9 stations and names in the centre; least gap
0.35 em (Liberation or Noto Sans Bold; in DejaVu Sans Bold, wider, Belém and Cais do Sodré overlap
by about 3 pt, so the measure depends on the face by that much); no name far; 3 names with a line
through; named stations at least 4.14 em apart. `TestCentreTargets` holds flowline to that at the
map's own size, his: gap 0.77 em, no overlap, none far, 2 through, spacing 4.18 em (1% over his,
on a grown factor the steady round calls noisy for this map). Drawn for the guide's frames it
falls short: 300 pt gap 0.62 em, spacing 3.48 em; 252 × 391 gap 0.31 em, spacing 2.92 em; 800 pt
gap 0.80 em, spacing 3.77 em. His map gives the centre more of the page than InqWire's layout of
the same geography does, at any scale.

### Why flowline's cores were worse than schematic's

At 300 pt the set drew in flowline with 89 crossings against schematic's 52, and more names with
a line through them in every crowded core (Berlin 13 → 15, Helsinki 8 → 10, Toronto 8 → 12).
On the six crowded maps (Berlin, Helsinki, Lindau, Prague, Toronto, lisbon-suburban-ferries)
flowline with `route-shape = "polyline"` drew with 57 crossings against flowline's 86: the
curves, not flowline's wider lines and markers or its enlargement choices, made most of the
difference. Each link was one cubic on its chord,
whose ends followed the line's direction through its stops: on a schematic layout that leaves the
track the layout chose for it, so lines that share a corridor on different links (Helsinki's
trunks) cross back and forth, and curves cut across names the layout had given room. Making the
lines side by side on a link share their ends' directions (so a bundle never crosses itself) was
not enough: Helsinki 41 → 40, Lindau 9 → 16.

**Now a smooth line keeps the layout's track.** On a schematic layout it is its octilinear route
with every corner rounded as far as its runs allow (half the shorter run): the corridors, the
bundles and the room the enlargement made are the schematic's, and every curve leaves and meets
its stops along the angle set (flowline passes `angles-in:octilinear` on Prague,
`TestSmoothKeepsTracks`). On a geographic layout, which has no tracks, it stays one cubic a link
through the stops, and lines side by side share their ends' directions: where they part at a stop
the curve leaves it in the link's own direction. A line still turns at a stop where its links meet
at an angle (hidden under the stop's dot); that is the cost of keeping to the track.

The set in flowline, errors / warnings / crossings, before → after:

| | 252 × 391 | 300 pt | 800 pt |
|---|---|---|---|
| all 16 maps | 103 / 466 / 212 → 106 / 502 / 144 | 77 / 360 / 89 → 63 / 322 / 58 | 6 / 77 / 45 → 7 / 67 / 23 |

Crowded cores at 300 pt: Berlin 30 / 135 / 31 → 24 / 131 / 16; Helsinki 29 / 115 / 41 → 27 / 89 /
29 (centre overlaps 3 → 0, through 10 → 7); Toronto 13 / 46 / 3 → 7 / 26 / 0; Lindau 4 / 27 / 9 →
3 / 24 / 7; Prague 1 / 4 / 0 → 1 / 6 / 0. Geographic maps (both Lisbon suburban maps) draw
with the same problems and centre numbers (only curves on links two lines share moved).
Worse: at 252 pt Berlin's warnings (179 → 224, with crossings 171 → 120), lisbon-metro
leaves Campo Grande without a place (1 → 2 errors), norway-rail 4 → 6 errors; norway-rail at 300
pt 0 → 1 error and 11 → 25 warnings, where its probes now pick the automatic factor 3 over 2.2 (329
against 367, where they were 342 against 333) and the fitted drawing at 3 is worse (the probe and
fit mismatch the steady round left open); Helsinki at 800 pt 2 → 3 errors. The schematic sheet and
drawings in no sheet draw as before: the schematic sheet's SVGs are byte for byte the same at
252/300/800 pt, and problems.txt and the goldens are unchanged.

**Route shape on lines.** `route-shape` applies to lines as well as the drawing
(`[rule."line.rail"] route-shape = "smooth"`, `scene.Line.RouteShape`); lines side by side on a
link keep one shape: the link is curved only when all of them are.

### Tried and not kept

- **Names of termini and interchanges in the centre kept clear of lines** (a line through such a
  name costing twice as much, `label.centre-key-cross = 2`): flowline errors 106 → 109, 63 → 67,
  7 → 9 at 252/300/800, and both Lisbon suburban maps at 300 pt flipped to a worse factor (centre
  gap 0.62 → 0.02 em). Termini (key) and interchanges (major) keep the protection they had: they
  are never left out.
- **Larger enlargement factors.** On a schematic layout the least spacing in the core is the grid
  step (2.2 em at pocket type) whatever the factor (Prague and Toronto at 300 pt, every factor),
  so more enlargement spreads the median link, not the shortest. On lisbon-suburban-ferries,
  geographic, it does spread the shortest: probes at 300 pt in flowline with the factor 2.6 to 8.32
  (`GrowFactors` with 2.2, 2.6 and 3.2 added) give spacing 1.72 → 3.52 em, still short of his 4.14,
  while the gap falls to 0 and names with a line through rise 3 → 4; at 800 pt the probes are at
  4.58 em already at 2.6. Not kept: no factor meets his centre at pocket size.
- **Protecting the names of termini and interchanges in the centre** further was asked for and is
  not delivered: the one form tried (above) cost errors.

### The adoption gate: not passed, the default not flipped

The owner asked that train lines default to curves like the metro, once flowline on
lisbon-suburban-ferries meets the hand map's centre with no regressions elsewhere. At the map's
own size (his size) the centre metrics pass, but "no regressions elsewhere" fails: the change to
smooth lines above, better on the set as a whole, regresses lisbon-metro and norway-rail at 252 pt,
norway-rail at 300 pt and Helsinki at 800 pt. At 252 pt the centre metrics fail as well (gap 0.31
against 0.35 em, spacing 2.92 against 4.14 em). This round leaves the reported map itself as it
was: both Lisbon suburban maps draw with the same problems and centre numbers before and after
in flowline at every size (only the curves on links two lines share moved). So
rail lines stay straight by default.
Measured for when it is taken up: drawing rail lines smooth in no sheet (a rail default in the
pipeline, `route-shape = "polyline"` in schematic and gridline) changes the no-sheet set at 252
and 800 pt by nothing in the totals and at 300 pt by two warnings (lisbon-suburban keeps Belém and
Algés pier, which it dropped, at 5.5 pt type instead of 6; centre gap 0 → 0.53 em, spacing 2.49 →
3.48 em). A sheet that wants it now writes `[rule."line.rail"] route-shape = "smooth"`.

### After the round: the enlargement choice judged as fitted

Three of the four regressions were one mismatch. An enlargement is chosen from probes drawn with
nothing given, and only the winner is fitted; under flowline the curves moved the probes' scores
so that a factor that probes slightly better fits worse. norway-rail at 252 pt probed
[1402 1273 1209 1169] and took ×3 (before the round ×2.2), which fitted with 6 errors against 4;
Helsinki at 800 pt probed [681 394 409 433] and took ×1.6.

Now, when the choice is fitted, the runner-up is fitted too if its probe is close to the winner's
(within the choice slack or a quarter of the winner's score, `ChoiceClose`), and it is kept only
when its fitted drawing has fewer errors and scores no worse. Errors, not the whole score: the
warnings move with the solver's weights, and judged on the score the fitted pair flipped lindau-bus
at 300 pt under a 5% change of one cost (`TestChoicesSteady`). The gate is a quarter, not less,
for the same reason: the probes' scores move with the weights too (lindau-bus's winner 730 → 677),
and at 15% the runner-up fell in and out of the gate. One more fitted drawing, on close calls only.

Flowline (errors / warnings / crossings), 0.11.0 → now: 252 pt 111/533/370 → 105/495/370,
300 pt 65/351/274 → 64/338/275, 800 pt 7/78/312 → 6/83/312; no sheet 252 pt 99/474/376 →
95/471/372, 300 pt 63/367/276 → 62/361/276, 800 pt unchanged (3/67/312). norway-rail is back:
252 pt 6 → 4 errors, and at 300 pt 0 errors (0.11.0: 1, an enlargement flip). Helsinki at 800 pt
3 → 2 errors (warnings 26 → 32). lisbon-metro's Campo Grande at 252 pt is not fixed by it (below).

Campo Grande is a cost tie, not a choice: its only places are ambiguous (nearer another
station, cost 30) or on a leader (cost 30), and the straight track removed the edge cost that
used to tip it onto the leader. Charging an ambiguous place the leader's cost once a name is
offered leaders places it, and Helsinki at 800 pt drops to 0 errors, but it moves the cap search
(porto in a 306 × 300 pt cap: a narrowed drawing whose band keeps the legend clear while it loses
eight names beats the frame with none, by the rule "a legend clear of the map first"). Not kept
that round; the cap rule needed a look first. The owner's answer, and what was done, is in "The
panels round".

## The areas round: zone maps, connections, shaping points, sectors (handover 113)

The first user's pocket transit guide needed a fare-zone map: the municipalities of a metro
area, grouped into zones, coloured by how many zones a ticket from the centre needs, with the
direct metro connections between zones labelled, and small maps of how a zone splits into its
numbered sectors. InqWire had no construct for any of it, so he drew it by hand with a script
(the owner: "good first try but ugly"). What his script had to do by hand, and what this round
gives instead:

| By hand | Now |
|---|---|
| no label solver: names at fixed points, colliding | area and group names through the solver, inside their polygon or on a leader |
| no fit or min-type | areas take part in the fit like any map (the canvas, the type, giving way) |
| a hand choropleth: colours picked per polygon, a legend drawn apart | `value` on areas and groups, one `[scale]`, the legend generated from it |
| polygons drawn one by one, every shared border twice, simplified apart (slivers) | a topology: every shared border one arc, simplified once |
| groups drawn as their members, the inner borders showing | a group drawn as one outline made of its members' outer arcs |
| connections as fixed-width pills on straight corridors | `[connection]` edges between areas, groups or stations, routed, their pills sized to the text and placed by the solver |
| ferry arcs bent by label-less stations with `marker = "none"` | shaping points in a line's stop list |
| sectors as hand-clipped polygons | `[sector]` seeds that split a parent area, clipped to it, the tiling asserted |
| panels laid out by hand | not done this round ("Not done") |

### Which layer each piece lives in

Areas are a diagram notion, not a map's: an org chart's departments and a floor plan's rooms are
areas as much as a municipality is, so the pieces live in geom, scene, label and check, and
maplang only reads them.

- **geom**: `Topology` (arcs from rings that share vertices, each arc simplified once, the
  rings rebuilt from the arcs), `Outline` (the arcs of a set of faces that border exactly one of
  them, joined into rings: a union with no boolean geometry), `PoleOfInaccessibility`, polygon
  area, half-plane clipping.
- **scene**: an `Area` gains `Region` (part of a whole), `Value`/`ValueMax`/`HasValue` (a value or
  a range), `In` (the group it is drawn in: then it is not drawn itself), `Members` (on a group),
  `SectorOf` (a sector's parent) and `Arcs` (the topology arcs its rings run along, for the
  checks); the scene gains `ValueScale` and `Attribution`; a `Node` can be an `Anchor` (a
  connection's hidden end) and an `Edge` carries `GeoVia` (shaping points).
- **metro** projects area rings with the stations (or alone: a map of areas only has none), and
  simplifies topology arcs, not rings.
- **label** places area and group names at their pole of inaccessibility on the area, and offers
  a name that does not fit inside a leader to that point, as a station's name is offered one.
- **check** holds the assertions; **svg** paints values, ranges, the scale legend and the
  attribution; **style** carries the scale's colours as paint.

### Areas from GeoJSON, and the topology

`[areas.ID] geojson = "file.geojson"` reads a FeatureCollection from the map's folder (looked up
like a sheet file: `inqwire.Options.Lookup`, the command's folder), one area per Polygon or
MultiPolygon feature: its ID from the property `id` names (default the feature's own id), its name
from `name` (default the property `name`), its kind `region` unless `kind` says otherwise. Inline
rings (`[area.ID] ring`/`rings`) are areas as before and may take every new key.

Neighbouring areas from one source share their border vertex for vertex (OpenStreetMap
boundaries are ways two relations share). Simplified ring by ring, a shared border is simplified
twice, differently, and leaves slivers and gaps. So the region areas of a map form one topology:
a vertex is a junction where the set of rings using the segment before it differs from the set
using the segment after it; rings are cut at junctions into arcs; an arc used twice (in either
direction) is kept once. After projection each arc is simplified once (Douglas–Peucker within
`simplify`, its ends fixed), and every ring is rebuilt from its arcs, so both neighbours draw the
same border. A ring without junctions (an island) is one closed arc, simplified keeping two
anchors so it cannot collapse.

Region areas keep their geographic shape in every layout: projected, moved with the stations
near them as shores are (metro "Areas"), simplified, but not set at multiples of 45° (that is
done ring by ring and would part shared borders). They count in the projection's extent: a map
of areas only is laid out from its areas.

### Groups

`[group.ID]` gathers areas drawn and named as one: `areas = [...]` (IDs or names) or `prefix =
"..."` (every region area whose ID begins with it), a `name`, a `value`. The group is a scene area
of its own whose rings are its members' arcs that border exactly one member, joined into rings
(`geom.Outline`): no boolean union, so every border it draws is a source border, and members that
touch only at a point stay separate rings. Its members are not drawn and not named; the group's
fill, outline and name stand for them.

### Values, the scale, the legend

An area or group takes `value = 3` or a range `value = [3, 4]`. The map's `[scale]` says how
values are painted: `title`, `steps` (the values in order; default every value used, sorted),
`labels` (the legend's text per step; default the value), `none` (the legend's text for areas
without a value). Colours are paint: the scale's `colours` in the map, else the sheet's
`scale-colours` on `legend` (a list), else a built-in sequential ramp; `none-colour` fills areas
without one. A range is drawn in stripes of its ends' colours. The legend lists the steps as
swatches under the scale's title, after the lines.

### Attribution

`[map] attribution` and each source's `attribution` (distinct, in file order, joined by " · ")
are drawn small as the legend box's last note when there is a legend box (measured and placed
with it), else at the foot of the canvas, a box the solver keeps names clear of. A first try drew
it at the canvas foot always; in a pocket frame the legend went into a band over it.

### Names inside, or on a leader

A region area or group without `at` is anchored at the pole of inaccessibility of its largest
ring (the point inside farthest from the border, found to a quarter point): the existing area-name
candidates spiral out from it on the area. A name that has no place wholly on its area (a small
municipality, a narrow one) is offered leader places round that point, as a station's name is:
the leader starts at the anchor, so it points into the area. A place more than a fifth off its
region (the solver's conflict line, `offConflict`) is charged a leader's cost on top of the
off-area cost: without it a small region's name sat beside it, costing less than a leader, and
read as its neighbour's.

### Assertions

- `groups-complete`: every region area is in exactly one group, and every member a group lists
  exists.
- `borders-source`: every border drawn (area or group outline) runs along the topology's arcs,
  and no arc between two members of one group is drawn as the group's border: no invented
  borders, none lost.
- `area-labels`: every region's, group's and sector's name is drawn inside it (no more than a
  fifth off it, by the solver's own measure `label.OffArea`, turned names included, and its
  conflict line `label.OffConflict`), or on a leader from a point inside it.
- `sectors-tile:AREA`: the sectors' areas sum to the parent's (to a millionth) and a point inside
  each lies in no other.

### Connections

`[connection.ID] from = A, to = B` (an area, a group or a station, by ID or name), `label =
"Z3"`, optional `via` (shaping points, below), `class` and drawing keys. Only the connections
listed are drawn: a connection is not a shared border. It is a line of mode `connection`
between two hidden anchor stations (an area's or group's at its pole of inaccessibility, a
station's at itself), so the existing router draws it (straight, through its shaping points,
smooth in flowline), and its label is an edge label the solver places along it, drawn on a pill
sized to its text (`scene.Label.Pill`: padded when measured, white on the line's colour). The
built-in style `connection` is a thin dark line, and the shipped sheets with wide lines give
`line.connection` a thin width: a connection is a link, not a track. The hidden anchors are no
obstacles to names and are not drawn.

### Shaping points

A line's stop list may hold `[lon, lat]` pairs between stations: points the line is drawn
through that are not stations. They have no marker and no name, are not listed, checked,
counted or asserted on as stations. They are projected and moved with the stations near them
like a shore; a schematic link through them bends on its angle set (one corner per piece where a
piece is off the set), a smooth line or a ferry flows through them in one curve. They replace label-less stations with `marker = "none"`.

### Sectors

`[sector.ID] in = PARENT, at = [lon, lat]` (with `name`, `value`): the sectors of one parent
(area or group) split it into the Voronoi cells of their `at` points, each clipped to the parent
(the parent's rings cut by the half-planes of the cell). The cells tile the parent by
construction; `sectors-tile:PARENT` asserts it (the sectors' areas sum to the parent's, no two
overlap). Sectors are drawn dashed and unfilled over their parent (filled only with a value of
their own); their borders are not source borders, so they are outside `borders-source`.

### Paint

Region fills are paint: a value's colour comes from the map's `[scale] colours`, else the sheet's
`scale-colours` on `legend`, else a built-in sequential ramp (light warm to dark violet, so more
reads as more and names stay readable); a class's `fill` on an area wins over all of them. Names
inside a dark fill are drawn white (`Scene.NameColour`, the better contrast of black and white).
Region borders are white hairlines, a group's heavier, a sector's dashed. `TestPaintMovesNothing`
and `TestPaintInvisibleToLayout` now run on the area fixtures too, with `scale-colours` among the
paint properties.

### Fixtures

- `maplang/testdata/areas/aml-zones.toml`: the 18 municipalities of the Lisbon metropolitan area
  from OpenStreetMap (ODbL; relation IDs and method in the GeoJSON's header members), grouped
  into seven illustrative zones (not any operator's fares), with values, two ranges, four
  connections (two with a shaping point), and the Arrábida group split into three sectors (a
  group of MultiPolygon members). The GeoJSON was made from the OSM API's relations by
  simplifying every OSM way once (15 m) before joining rings, so neighbours share borders vertex
  for vertex (157 KB, 7761 points).
- `maplang/testdata/areas/office-floor.toml`: a made-up floor plan in plane metres: rooms as
  regions sharing walls, departments as groups, access level as the value, doors as connections,
  the open office split into three desk sectors.

Both draw with no errors and every region assertion holding, and are pinned by SVG goldens
(`TestAreasGolden`, compared within 0.05 as the other goldens, so arm64's fused multiply-adds
pass and a changed decision fails). `TestRegionAssertionsFail` breaks each assertion on purpose (a
region in no group, a moved corner, a group drawn as its members, a name moved off) and holds
that it fails; `TestGroupByAndPrefix`, `TestConnectionPill`, `TestShapingPoints(OnTheSet)` and
`TestSmallRegionLeader` cover the rest. The existing set draws exactly as before: every map's
errors, warnings and crossings are unchanged in flowline and no sheet at 252, 300 and 800 pt, and
no golden moved.

Under the schematic and gridline sheets both fixtures fail the sheets' own
`angles-in:octilinear` assertion: they are geographic layouts, whose straight connections are not
on the set, as every geographic map in the set fails it under those sheets (interurban,
lisbon-suburban, …). A schematic map's connections are routed on its angles.

### Not done

- **Multi-panel figures** (item 5) and **sectors as insets** (item 4's second half): not built
  (built in the panels round, below).
  A sector set is drawn over its parent in the main drawing. What InQuire would need from a
  multi-panel figure: one `inqwire.Draw` result whose scene holds the main drawing and its panels
  as separate canvases with their own frames, one fit across all of them (the type floor met on
  the smallest panel), and one sheet; InQuire places it as one image, so only the API must expose
  the panels' boxes for captions. Building it means a scene of scenes (or a canvas per layer) and
  a fit that scales them together: a round of its own.
- **Land clipping.** OpenStreetMap's Portuguese municipalities reach into the Tagus estuary, so
  the AML zones cover water. A map can lay `[water]` over them; clipping regions to a coastline
  needs a coastline source and is not done. (Clipping by `[water]` was built in the panels round.)
- **Connections' ends.** A connection between areas runs from pole to pole, where the areas'
  names also want to be; the solver moves the names aside (within a fifth off their area).
  Ending connections at the border, or at a shared border's midpoint, would read more like a
  fare map; not done.
- **Leaders for region names** are offered only when no place on the area is free of hard
  conflicts, as for stations; small regions are mostly hidden in their groups in the fixtures, so
  this is exercised by tests, not the fixtures.

## The panels round: the cap rule, figures, insets, connections, land (handover 114)

### The cap rule and Campo Grande

The owner agreed to the rule proposed after the curvy round: a narrowed drawing that loses names
the frame places does not win by its clear legend. `betterFramed` now asks first whether the
narrowed drawing leaves a name without a place that the frame places (`losesNames`, by the
label's owner); if so, the two are compared by their errors, the unplaced names among them
(`maplang.Better`), and only otherwise does a clear legend come first. porto in a 306 × 300 pt
cap: the narrowed drawing (136 × 300 pt, 6 errors, 5 names without a place, legend clear) against
the frame (0 errors, its legend over a line): the frame is kept, 0 errors
(`TestCapNamesBeforeLegend`).

Then the candidate from the curvy round went in: an ambiguous place (nearer another station than
its own) costs a leader more once the name is offered leader places, and the names of stations a
`terminus` assertion names never go on a leader (`scene.Label.NoLeader`: the assertion holds them
by their station; a leader only traded a missing name for a failed assertion). Its enlargement
half had gone in already (`fittedChoice`).

One more change was needed for the cap sweep to hold, and it is a counting fix: porto at a
180 pt cap (a 405 pt tall map in a frame under half its height, its legend over the map) went
from 10 errors to 11 because a terminus name now stays under the legend instead of floating off
on a leader, and a name left without a place for the legend was counted twice, `label_unplaced`
and `legend_overlap`. It is one fault: `legend_overlap` is no longer reported for a name the
solver left unplaced for the legend. The 240 → 180 pt step is back within the sweep's bound.

The counting fix moves choices that read errors (enlargement probes, the give pass): flowline at
252 pt, the set's errors and warnings are 93/506 with it and 91/510 without; only lisbon-metro
differs (3 errors with it, 1 without, its enlargement chosen differently). Kept, because a fault
counted twice misleads every comparison that counts errors, and the cap sweep needs it.

Numbers, main → now (flowline at 252 and 800 pt; the pocket column 189.64 × 294.48, no sheet):
lisbon-metro at 252 pt 5 → 3 errors: Saldanha and Oriente are placed, and São Sebastião, a
terminus, is without a place where before it floated off on a leader and failed its terminus
assertion (one error either way). Campo Grande was not among the errors on main in this harness
any more (the areas round's changes had moved it); the candidate's own case is in its comment.
Helsinki at 800 pt 2 → 0 errors (DESIGN's harness: the contact sheet, pocket class). porto in the column framed 1 → 1 error (type 7 → 5.5 pt), cp narrowed 1 → 0,
interurban and cp-porto unchanged, no flip between framed and narrowed. The set with no target:
132 → 103 errors, 331 → 285 warnings (berlin 50 → 43, helsinki 44 → 37, lindau 22 → 13, norway
13 → 10, prague 2 → 0, toronto 1 → 0); no guide map gained an error. `TestChoicesSteady` and
`TestCapNoCliff` hold; the goldens `lisbon.svg` and `crowded.svg` moved (names onto leaders).

### Figures: panels on one sheet

A `[panel.ID]` table makes a map a figure (docs/MAPS.md). The decisions:

- **Where it is assembled: under `maplang.DrawMap`.** The cap search, Ask's samples,
  `ShrinkTo`, the drawn-for keys all assume one drawing with one print size, so a figure is one
  `Drawing` whose scene is the main drawing and whose `Figure` holds the panels. `View` (and so
  `PrintSize`, the SVG's size) is the whole figure; the main drawing's own canvas, checks and
  labels are unchanged. Everything above `DrawMap` (fit width with a cap, framing, Ask) sees one
  drawing and works on the figure as a whole.
- **A panel is the map again.** It is read from the map's own tables (kept when it was read),
  restricted on the scene (areas, the groups' members and the sectors of what it shows, water
  meeting its box, the stations in it, each line's longest run of kept stops, connections between
  kept ends), then written and read once more so it is a map like any other. It is drawn by
  `DrawMap` for its box, in the figure's size class: so it is fitted, enlarged, checked exactly
  as a map is, and its type is the class's. Its value scale is the main map's, so a value has one
  colour on the sheet. It has no title or legend of its own unless it asks.
- **One fit.** Every drawing is fitted alone; those whose type came out larger than the
  smallest are drawn again with `fit.max-type` at that size. Panels are drawn for their boxes,
  never scaled into them (`Panel.Scale` is 1), so no panel prints under the floor. The figure's
  `FitReport` is the main drawing's with the smallest type, `Fits` only if all fit, and every
  panel's dropped and unplaced names, prefixed with the panel's ID; the panels' problems join the
  main drawing's, prefixed alike, and `Solve.Unplaced` carries them (owners `panel ID …`), so the
  cap search's `losesNames` and `Better` count them.
- **Free space from geometry.** A panel placed `auto` goes into the largest free box of its
  proportions in the main canvas (`label.FreeBox`: a 2 pt grid, cells taken by land (any filled
  area but water), stations, lines, hubs, the attribution and keep-out boxes, each widened by
  half the margin; the largest box by halving on its height with a summed-area table; among the
  boxes of that size the one nearest what it enlarges). It reads only geometry, so it can be asked
  before names are placed: the main drawing is then drawn again with the box as a keep-out
  (`Scene.KeepOut`: names pay a label overlap for it, the legend avoids it), the layout
  unchanged. Too small (under six lines of type, or an inset enlarging less than 1.5 times), it
  goes beside instead: right of a wide figure, else below.
- **SVG.** The main drawing is drawn in its own canvas clip; each panel after it as a group
  translated (and scaled, 1 here) onto its box, on white, framed, with its caption, its ids and
  references prefixed `panel-ID-` so the document's ids stay unique. A drawing without panels
  writes exactly the bytes it did (every golden held).

The fixture `maplang/testdata/areas/aml-figure.toml` is aml-zones with two panels: Lisboa as an
inset in the Atlantic (found by `FreeBox`, linked by an outline and a leader) and Arrábida's
sectors below the map (`TestFigure`, `TestFigureRoundTrip`, `TestFigureResult`, an SVG golden, and
the paint tests). An Arrábida inset in the sea does not fit: the free sea is about as large as the
zone, which an inset must enlarge 1.5 times, so it goes below, as the rule says.

Contact sheet: `go run ./internal/sheet` draws it with the area fixtures; the figure at its own
size is `inqwire render maplang/testdata/areas/aml-figure.toml`.

### Insets

An inset is a panel with `of`: the area or group it enlarges. The main map leaves that area's
sectors to the panel (they are drawn once, large, where they can be read) and moves their
`sectors-tile` assertion to it; it draws a dashed outline round the area and a leader from the
outline to the panel (`link = "outline"`), between the nearest points of the two boxes along the
line joining their centres. Not done: a matching label instead of a leader (a key letter at the
area and on the caption), and keeping names clear of the outline and the leader: they are drawn
over the main drawing after its names are placed, so a neighbour's name can sit under the
outline's dashes (in the fixture, none does).

### Land: regions cut by the water

OpenStreetMap's Portuguese municipalities reach into the Tagus, so a zone map drew zones over the
estuary. A region's drawn shape is now its land part. The cut is `geom.Difference` (subject and
clip rings filled even-odd): every edge of either is cut where they meet, the subject's pieces
outside the clip and the clip's pieces inside the subject are kept (by their midpoints'
containment) and joined into rings. It runs in degrees on the rings as read, once, in
`resolveRegions`, before the topology, so:

- **neighbours cut alike.** A crossing is computed from the subject's segment with its ends in
  canonical order, so a border two regions share (the same segment, walked in opposite
  directions) is cut at the same point to the last bit; the cut borders still meet vertex for
  vertex and the topology joins them (`TestDifferenceNeighbours`). Products are rounded on their
  own, as everywhere in geom.
- **the assertions read the land part, unaffected.** The coast cut is a border of the region's
  rings like any other, so `borders-source` holds (every drawn border is a topology arc);
  `sectors-tile` tiles the cut parent; `area-labels` and the pole use the land part. Keeping the
  source rings for the assertions and a second drawn shape was considered and not done: it would
  have made the cut edge an "invented border" for `borders-source`, and sectors sum to a shape
  that is not drawn.
- **degenerate input by a rule.** An edge of the subject lying along the clip's is kept or not
  by its midpoint, and a ring that cannot be closed is dropped; a subject the clip does not meet
  is returned as it is.

`clip = false` on a source or region keeps the whole shape; a cut region is written with
`clip = false` (its rings are the land part). The reader now reads `[water]` before `[areas]`
sources (water under the regions, and the order `Write` gives back: a GeoJSON source's regions
are written as `[area]` tables after the water).

Fixture `maplang/testdata/areas/aml-land.toml`: aml-zones with Muĉjo's hand-drawn Tagus ring
from `maps/lisbon-suburban.toml` as `[water]` (no new data fetched). Land shares: Moita 0.51,
Vila Franca de Xira 0.57, Barreiro 0.67, Alcochete 0.71, Montijo 0.94, Seixal 0.95, Almada 0.99,
Lisboa 0.999, the rest 1 (Loures's OSM border does not reach the sketched river). Every region
assertion holds, no errors (`TestLandClip`, `TestLandClipPlane`, a golden). **Limit:** the ring is a
sketch, so the coast is coarse and Moita's half is partly the sketch cutting real land; a precise
coast needs a coastline source (OSM's coastline or water polygons), which is new data and was not
fetched this round.

## Open for Joop

- `reduce = "needed"` fires below the size class's size, not the floor: net/http at 800 pt fitted
  at 8 pt and now draws 71 of its 194 edges (a twenty-sixth of the crossings, 10 pt). A floor
  trigger would keep every edge there and still reduce where the type fails; the class trigger was
  chosen because 1439 crossings do not read at any type. Say if the floor is the rule you want.
- Curvy rail by default waits on the gate ("The curvy round"): the hand map's centre is met at
  its own size, not at the guide's sizes, and a few maps regress at 252 pt. Say if the own-size
  verdict is the one you want; the flip itself is measured and small.
- Nothing blocking. Muĉjo's Lisbon suburban map is a fixture twice now, as first written
  and with his ferries.

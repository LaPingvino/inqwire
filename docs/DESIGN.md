# InqWire: a diagram and map library beside InQuire

Status: phase 1 under way (2026-12-12). Name: InqWire (Joop).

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
| Visio `.vsdx` | yes | yes | An OOXML package (pages, shapes, masters, connects). Reuse InQuire's office zip code. Unknown ShapeSheet cells are kept for the round trip (principle 7). Old binary `.vsd` comes later, if at all. |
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
   Then the `dot` block in InQuire.
2. The map language and the schematic layout, with assertions. Muĉjo's Lisbon maps are the test case:
   his make_maps_geo.py and test_guide.py are the yardstick.
3. Visio `.vsdx`, read and write. A real-file corpus is needed (public sample files).
4. draw.io read and write, and Mermaid read.

## Open for Joop

- **The name.**
- **Whether Visio reading should take priority over phase 2,** if real `.vsdx` files are waiting
  somewhere.

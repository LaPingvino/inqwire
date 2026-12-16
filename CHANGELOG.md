# Changelog

All notable changes to InqWire are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions will
follow [Semantic Versioning](https://semver.org/) from the first tag.

## [Unreleased]

### Added

- **Figures with panels.** `[panel.ID]` draws parts of a map (`areas`, `extent`) beside the main
  drawing (`place = "right"`, …, `size`) or in a free part of it (`place = "auto"`, found from the
  geometry by `label.FreeBox`), on one sheet, in one size class, at one type size (min-type over
  the whole figure). One `Draw` result: `scene.Scene.Figure`, `inqwire.Result.Panels` (box and
  caption in printed points, rescaled by `ScaleBy`/`ShrinkTo`), panel problems prefixed with the
  panel's ID, `panel_covers` when a panel over the main drawing covers a station or name.
- **Insets.** A panel with `of = AREA` enlarges an area or group: its sectors move from the main
  map to the panel (with their `sectors-tile` assertion), and a dashed outline and a leader link
  it to its place (`link`).
- **Regions on land.** Regions are cut by the map's `[water]` rings (`geom.Difference`, a
  deterministic boolean difference of concave polygons) before the topology, so neighbours cut
  alike and every region assertion holds; `clip = false` keeps them whole. Fixture `aml-land`.
- `scene.Scene.KeepOut`: boxes over the canvas that names and the legend keep clear of.

### Changed

- **A capped fit keeps names before a clear legend.** Under a height cap a narrowed drawing whose
  legend is clear no longer beats the frame of the cap when it leaves names without a place that
  the frame places: then the two are compared by their errors, the unplaced names among them
  (porto in a 306 × 300 pt column: framed, 0 errors, not 136 pt wide losing names).
- **Ambiguous places cost what a leader does.** Once a name is offered leader places, each of its
  places nearer another station than its own costs a leader more, so a free leader place wins over
  a name read as its neighbour's (lisbon-metro at 252 pt in flowline: 5 errors → 3; Helsinki at 800 pt: 2 → 0; the set with
  no target: 132 errors → 103, 331 warnings → 285). The
  name of a station a `terminus` assertion names is never set on a leader (`scene.Label.NoLeader`).
- The reader takes `[water]` before `[areas]` sources, and `Write` writes water first, so a map
  of GeoJSON regions with water reads back in the same order.
- A name left without a place because of the legend is one error (`label_unplaced`), not two (no
  `legend_overlap` for the same name).

## [0.12.0] - 2026-12-13

### Added

- **Areas as regions: zone maps, floor plans, org charts.** `[areas.ID] geojson = "file"` reads
  Polygon and MultiPolygon features (through `Options.Lookup`, the command's folder); inline
  `[area.ID] kind = "region"` too. Regions form one topology: every shared border is one arc,
  simplified once, so neighbours never part. `[group.ID]` (`areas` or `prefix`, or `group-by` on a
  source, or `in` on a region) draws members as one outline of their outer arcs, with one fill and
  one name. `value = N` or `[lo, hi]` and `[scale]` colour regions and groups (ranges striped)
  and add the scale to the legend; paint `scale-colours` on `legend` gives a sheet's ramp. Names go
  at the pole of inaccessibility, through the solver, or on a leader from inside a region too
  small for them; white on dark fills. `attribution` (map and source) is drawn at the foot.
  `projection = "plane"` reads plane coordinates (floor plans). Assertions `groups-complete`,
  `borders-source`, `area-labels`, `sectors-tile:AREA` (docs/MAPS.md, "Regions, groups and
  values"; docs/DESIGN.md, "The areas round").
- **Connections.** `[connection.ID] from, to, label, via` draws a listed link between areas,
  groups, sectors or stations, routed like a line, its label on a pill sized to the text and
  placed by the solver (`scene.Label.Pill`).
- **Shaping points.** `[lon, lat]` pairs in a line's or connection's stop list bend it without a
  station: no marker, no name; the schematic bends on its angles there and smooth lines flow
  through them.
- **Sectors.** `[sector.ID] in, at` splits an area or group into the parts nearest each sector's
  point, clipped to it, drawn dashed.
- Fixtures `maplang/testdata/areas/`: the Lisbon metropolitan area's municipalities from
  OpenStreetMap (ODbL) in illustrative zones, and a floor plan with sectors; both in the contact
  sheet and the paint test.

### Fixed

- **Enlargement choices judged as fitted.** When a fitted map's enlargement choice is close
  (the runner-up's probe within the slack or a quarter of the winner's), both are fitted and the
  runner-up is kept only with fewer errors. Under flowline norway-rail is back to 4 errors at
  252 pt (0.11.0: 6) and 0 at 300 pt (an enlargement flip), Helsinki at 800 pt 3 → 2; flowline at
  252 pt 111 → 105 errors (docs/DESIGN.md, "After the round"). lisbon-metro's Campo Grande at
  252 pt stays open.

## [0.11.0] - 2026-12-13

### Changed

- **Smooth lines keep their tracks.** `route-shape = "smooth"` (the flowline sheet) on a schematic
  layout draws each line on its octilinear track, every corner rounded as far as its runs allow,
  instead of one cubic per link across it; on a geographic layout lines side by side share their
  ends' directions and no longer cross. The set in flowline at 300 pt: errors 77 → 63, warnings
  360 → 322, crossings 89 → 58 (Helsinki 41 → 29, Toronto errors 13 → 7); at 800 pt crossings 45 →
  23; at 252 pt crossings 212 → 144 but errors 103 → 106 (docs/DESIGN.md, "The curvy round").
  Train lines are not curved by default: the adoption gate did not pass.

### Added

- **Centre metrics.** `check.CentreOf` measures a drawing's crowded centre (the enlarged centre's
  circle, `Scene.Core`, widened by the style property `centre.reach`, else the densest core): the
  least gap between its names and any other (em and pt), overlaps, names far from their station,
  names with a line through them, and the least spacing of its named stations. The assertions
  `centre-gap:LENGTH`, `centre-overlaps:N`, `centre-far:N`, `centre-through:N` and
  `centre-spacing:LENGTH` hold a map or a sheet to them; the contact sheet prints them per drawing.
- `internal/handmeasure` measures a hand-drawn SVG of a map the same way, so a hand map can be a
  target in numbers; `maplang/testdata/maps/centre-targets.txt` (`TestCentreTargets`) holds
  lisbon-suburban-ferries in flowline to the numbers of the first user's hand map (only the numbers
  are kept).
- `route-shape` applies to lines too (`[rule."line.rail"] route-shape = "smooth"`):
  `scene.Line.RouteShape`, over the drawing's.

## [0.10.0] - 2026-12-13

### Changed

- **Steady enlargement choices.** `expand.grow` and the automatic centre score every candidate
  (problems, names left out, and crossings of lines as errors) and keep the map as written unless
  another is better by more than `ChoiceSlack` (3) or `ChoiceShare` (4%), or clean where it is
  not; then the best. On a 5% change to unrelated label weights or one name a letter longer, the
  set at 252/300/800 pt flips two choices (two small maps at 300 pt), not three
  (`TestChoicesSteady`). Berlin at 300 pt keeps 3 (20 crossings, not 66).
- The legend's places are ordered by quantised cost, compared exactly.
- **Ask's widths are one ladder** for every target ((1 + Step)^k pt, the target's own width
  added), so needs move slightly (under one step).

### Added

- **Resumable Ask**: `Needs.Samples` (every width drawn free of a cap), `AskOptions.Samples`
  takes them back, `MergeSamples`; a Prior brings Draw's free drawings. A cache only: answers are
  the same with or without. cp-porto at 252 pt asked again under another cap: 1 drawing, not 11.

## [0.9.1] - 2026-12-13

What the first user of 0.9 found, and the open items of the pocket round (docs/DESIGN.md, "The
steady round").

### Fixed

- **The height-cap cliff.** A width fit under a height cap no longer collapses far under the cap
  when a narrower width refuses the legend's band (MTS at a 210 pt cap: 101 × 126 pt with 60
  errors; now 306 × 210 with none). A narrowed drawing that fits only by losing its band, its
  legend over the map, is not kept; when nothing narrower is kept the map is drawn as a frame of
  the target's width and the cap, never shrunk under its type; when the narrowed drawing has
  errors the frame is drawn too and the better kept (a clear legend first, then fewer errors).
- **Give keeps the attempt with the fewest errors**, then the fewest names without a place: a
  step that leaves as many names unplaced but draws none clipped or overlapping is kept, not
  undone (MTS with min-type 12).
- A host-scaled drawing under the floor no longer reads "nothing had to give; type under the
  floor": "the host scaled it by 0.55: type 3.82 pt, under the 7 pt floor".

### Added

- `FitReport.FreeHeight` (the height at the target's width when the cap bound it, maps and DOT,
  in the fit note) and `FitReport.Framed`.
- DOT Ask takes a Prior drawn under a height cap that did not bind, asked under another cap it
  does not reach either, when its type was at the class's size (no reflow read the cap).
- `label.Result.Band` (the canvas grown for the legend's band) and `label.Result.LegendCovers`.
- `maplang.Better` and `maplang.Errors`: the fit's judgement between two drawings.
- askbench: `INQWIRE_ASKHEIGHT`, `INQWIRE_ASKFIT`.

## [0.9.0] - 2026-12-13

What InQuire 0.22's adoption of 0.7 asked for (docs/DESIGN.md, "The pocket round").

### Added

- **A width fit with a height cap.** Under `Options.Fit = "width"` (or a sheet's `fit = "width"`)
  `Target.Height` is now the most the drawing may print, not dropped. A map taller than the cap at
  the target's width is drawn again narrower, its height still free, so it keeps its proportions,
  its legend band and the rest of a width fit (a few drawings at most: the first width where its
  height, a share of its width plus the band and margin, meets the cap; then the line through the
  two nearest; within 2 pt or 1% of the cap). `FitReport.MaxHeight` and `FitReport.Narrowed` (the
  width asked) say so, and the fit note ("at most 294.48 pt tall (narrowed from 189.64 pt)"). A DOT
  diagram is scaled into width × cap. A map that cannot narrow enough is shrunk to the cap
  (`ShrinkTo`). Ask draws the target's own width capped as Draw does (the other widths free); a
  Prior drawn with the cap is taken, one drawn without it is not. A one-column legend wider than a
  fixed canvas breaks its long entries at word gaps (`Legend.Wrapped`), so a narrowed map keeps
  its band (cp-porto in a pocket column).
- `Options.NoStyle`: draw in no sheet at all (not `Style`, not the source's, not `DefaultStyle`);
  `SheetUse.From` is `SheetNone`.
- `AskOptions.NotBelow`: a map's needs are not searched below the target's width; a step that
  fits at the target is answered with the target's own drawing (`Need.AtTarget`), the Prior's when
  given, so a map that fits with nothing given costs no drawing. Deterministic; changes nothing
  for DOT (its needs are arithmetic).
- `dot.NamedSheet`: the sheet a DOT source's root graph names, read from its tokens without
  Graphviz (agreeing with Graphviz's reading on every fixture and on clusters' styles, comments,
  quoted and HTML strings, `graph [style=…]`, a style set twice). `SheetFor` uses it, so it needs
  no `Options.DOT` for a DOT source; Draw reads the sheet name without a second Graphviz parse.
  `dot.SheetName` and `dot.StyleWords` (gv.SheetName stays, calling it).
- Label weight `LegendOverlap` (200): covering a legend that has a band of its own costs as much
  as running off the canvas.
- internal/sheet: `-h` (the frame's height) and `-fit`.

### Changed

- A content fit keeps the target's size class (it dropped it): the drawing at its own size, its
  type set at the class's size and judged against its floor, with a fit report: a map typeset in
  the class at its `[map]` size (else its canvas as written), a DOT diagram as Graphviz lays it
  out, scaled so its ordinary type prints at the class's size. Without a class, as before.

### Fixed

- `node_clipped` in pocket frames (porto, cp, mts, cp-porto at 160–190 pt wide): the schematic
  snapped a station to the nearest grid point even half a cell off the canvas (the grid is at least
  14 pt, the margin narrowed to half the type by the give step spacing), and checked only a
  station's centre. Snap now takes the nearest free grid point that keeps the whole marker on the
  canvas (within three rings, else as before), the schematic's moves hold the marker too, a hub's
  spread members are moved onto the canvas together, and a margin wider than half the canvas keeps
  the centre (it turned the map inside out). Maps at their own size and at 800 pt are unchanged.
- A station that carries more than one line grows to hold them after it is placed; the schematic
  now keeps that grown marker on the canvas (mts at 306 pt with min-type 12: Cacilhas ran 0.6 pt
  past).
- Counts in messages agree with their nouns and verbs ("1 name finds no place", fit_floor,
  edges_omitted, text_too_small, the style assertions, ring checks, a hub's "more edges in").
- `label_clipped` and the name-placement assertion take the solver's slack (`label.OffCanvasSlack`,
  0.01 pt²): a name the solver set flush with the edge at an arbitrary width was clipped by
  "0.0 pt".
- A legend band starts clear of everything drawn (norway-rail at 252 pt: a station at the canvas
  edge sat under it), and a name with no free place is drawn on other names rather than under a
  band's legend (Helsinki at 300 pt).

## [0.8.0] - 2026-12-13

### Added

- Style property `graph.reduce` and sheet property `reduce` (`never`, `needed`, `always`): the
  edges of a directed diagram that a longer path implies are left out (the transitive reduction,
  `scene.Reduce`). Edges with a name, a port, a line or a look of their own (paint, class, layer
  or an attribute such as minlen other than most edges carry), self-loops and edges on a cycle
  stay. DOT: `reduce=true|false` on the graph.
- Style property `graph.hub` (default 0, off): the edges into a node most others point to are
  left out and its name says how many (`scene.Hubs`, `Label.Sub` "N more edges in").
- `Scene.Omitted` (`scene.Omission`: the edge, why, a node on the longer path): edges a drawing
  leaves out. Layout, routing, labels and geometric checks do not see them; the `connects`
  assertion does; DOT written back keeps them (`iw_omitted`) and reads them back as left out.
- Problem code `edges_omitted` (info): how many edges are left out and why, a few by name, and
  the property that draws them.
- Shipped sheet `dependencies`: `technical` with `reduce = "always"` and `graph.hub = 0.2`.
- Diagram fixtures `go-types.dot` (go/types' standard-library graph) and `cmd-go.dot` (the go
  command's own packages), from `go list -deps`.

### Changed

- `reduce = "needed"` is the default: a directed DOT diagram drawn for a target that prints its
  type under the size class's size in every layout reflow tries is laid out again with implied
  edges left out, and kept when that prints it at least 10% larger. At 800 pt net/http prints at
  10 pt (was 8) with 54 crossings (1439), go/types at 11.6 pt (6.2), cmd/go at 10.5 pt (5.0), the
  git tree at 5.5 pt (3.5); diagrams that fit as written are unchanged. The fit report's reflow
  says "implied edges left out".

### Fixed

- A cluster's title is drawn where Graphviz kept room for it (its `lp`): at the foot of the box
  in a diagram ranked bottom to top, not over its top rank (inqwire-packages: six warnings fewer
  at 800 pt).

## [0.7.0] - 2026-12-13

### Added

- `AskOptions` (`Options.Ask`): the search bounds and grid (`Min`, `Max`, `Step`), `Probes` per
  round and `Workers`, and `Prior`, a `Result` of `Draw` for the same source and options whose
  drawing at the target's width Ask reuses (kept as drawn, so a later `ScaleBy`/`ShrinkTo` does
  not matter; one drawn for another source, target or options is ignored).
- `Options.DefaultStyle`, a house sheet used only when the host gives no sheet and the source
  names none; `Options.Fit` (`FitFrame`, `FitWidth`, `FitContent`), the host's fit, which wins
  over the sheet's. `Result.Sheet` (`SheetUse`: the sheet, `From` host/spec/default, the name the
  source gives, why a named sheet could not be used, the fit taken) and `SheetFor`, the same
  without drawing.
- Problem code `style_unresolved` (error): the sheet the source names could not be used; the
  drawing is drawn without it.
- `check.Outcome.Origin` and `scene.Assertion.Origin` (`scene.OriginSpec`, `OriginSheet`,
  `OriginHost`): `Result.Assertions` says whose each outcome is; `check.AssertList`.
- `style.Error` and `maplang.Error` carry `Line` and `Col`: for TOML that does not parse and for
  a key the reader rejects (found in the source by `internal/tomlpos`); TOML syntax errors are
  now such errors, not wrapped decoder errors. `style.ParseFile`.
- `maplang.DrawContext` and `DrawMapContext`; `label.Options.Done` and `metro.Options.Done` end
  the label search and the schematic's optimisation early.
- Style property `legend.band` (on): on a map fitted to a width (its height free), a legend that
  covers a station, hub or line wherever it goes along the edge gets a band of its own below the
  map (above for a north corner), the canvas growing by its height.

### Changed

- `Ask` for maps searches a 2% grid of widths from a quarter to twice the target's, in rounds of
  4 widths drawn in parallel, chosen only from what earlier rounds found, so the answer does not
  depend on scheduling. Each give step's need depends only on whether the map fits having given
  that step's prefix of the give order: `Ask` with `Give = {}` gives exactly the nothing-given
  need of a full `Ask`. Where the target's width fits, a step's need is where the run of fitting
  widths holding it ends below; else a boundary above it found by probing, the widest drawn
  first (a map that fits nowhere is answered after one drawing). Pocket guide (nine maps, 252 pt
  column, pocket-guide, 8 cores): Ask 39.9 s → 14.3 s in all (lisbon-metro 13.2 → 4.2 s), 33.5 s
  one width at a time; Berlin 172.5 s → 27.2 s. Some needs moved: fitting is not monotone in
  width, and the old answer was the smallest lucky width (docs/DESIGN.md, "The asks round").
  `AskWidths` and `AskRefine` are gone.
- `Ask` and `Draw` are cancelled with their context for maps too (between and inside layouts and
  label searches), returning its error.
- `Ask` chooses the sheet and fit as `Draw` does (host fit, then the sheet's; `content`: the
  drawing's own size).
- A sheet the source names that cannot be resolved no longer fails `Draw`: the drawing is drawn
  without it, with `style_unresolved`.
- `extends` in a sheet file is relative to that sheet's folder, then (as before) from the top of
  the host's files; `/name` is from the top only. Cycles are told by the files' paths.
- `pocket-guide`'s assertions are tested in 252 and 300 pt columns.
- A map whose min-type is above its size class's type is laid out at min-type from the start
  (lines and markers in proportion), giving way from there; the fit report and Ask's needs say
  that type. Before, it was laid out at the class's type, names were held at the floor, and the
  report said "type 7 pt … under the 12 pt floor".
- The fit note says "N left out by giving way: …" and, new, "N still without a place: …"
  (`FitReport.Unplaced`); fit_floor names the names that find no place and says how many were
  left out besides, so its count matches the label_unplaced lines.

### Fixed

- Graphviz is safe to call from any goroutine: package `gv` holds its own lock around every call
  into go-graphviz's one WebAssembly module (`Parse`, `Layout`, and so `Engine` and `Draw`), and
  stops before Graphviz on a cancelled context. A host needs no lock of its own.

## [0.6.0] - 2026-12-13

### Added

- InqWire's own edge router (package `route`): on the nodes and group boxes Graphviz placed, edges
  run around every node box and group title, cross a group's frame only where they must, leave
  and enter by ports spread along node sides (a crowded side spills onto its neighbours), cross
  as little as a greedy rip-up-and-reroute finds, keep to Graphviz's channels on the rank lines,
  and are moved apart where they share a channel. Shapes `spline`, `polyline`, `orthogonal`;
  `edge-bundle` shares a port and a trunk between edges with a common end.
- Style properties `edge-router` (`graphviz`, `inqwire`, `repair`) and `edge-bundle`;
  `edge-routing = "orthogonal"`; DOT `router=`, `bundle=`, and `splines=ortho` drawn by InqWire.
- `check.Crossings`, and a crossings line per drawing in the contact sheet; `internal/sheet`
  takes `-router`, `-routing`, `-bundle` and `-rule`.
- Names along their feature: `scene.Label.Angle`; an area's name (a river) is offered places
  centred across its feature, walking along it and turned where it bends; `label-rule = "along"`
  (style property `label.along`) sets edges' names along their edges. The solver, the checks and
  the SVG work on the turned text; `labels:horizontal` fails on a turned name.
- Angle sets `orthogonal` and `hexalinear` for schematic maps (`angles`, `[map] layout`), through
  the octilinear machinery; `angles-in:hexalinear`.

### Changed

- DOT diagrams are drawn with `edge-router = "repair"` by default: Graphviz's routes, with only
  those through a node or a group's title rerouted. The UN chart and inqwire-packages lose all
  their title crossings (gv/testdata/diagrams goldens updated).
- Prague's Vltava lies on the river, turned along its bend (map set golden updated).

## [0.5.0] - 2026-12-13

### Added

- Style sheets (docs/STYLES.md): package `style` reads TOML sheets with `extends`, fitting
  defaults (`[style.fit]`: fit, shrink, grow, min-type, max-type, aspect, reflow, give), style
  assertions and rules with type, class and id selectors under CSS's cascade. Every property is
  layout-shaping or paint, applied in two phases, so paint never moves anything; every
  `scene.Properties` knob is settable from a sheet.
- Sheets attach by `[map] style`, a DOT graph's `style` attribute, `inqwire draw --style`, and
  `Options.Style` / `Options.Lookup` for hosts; `inqwire styles` lists sheets and properties.
- Shipped sheets: `schematic`, `flowline`, `gridline`, `mainline`, `technical`, `pocket-guide`
  (and `base`), each with assertions that hold on the fixtures it targets.
- Style assertions `angles-in`, `labels:horizontal`, `markers`, `min-type`, `label-distance` and
  `legend-clear`.
- The station marker `tick`, smooth routes (`route-shape = "smooth"`), a drawing
  background and halo colour/width, legend colours, and the knobs `label.reach`, `fit.shrink`,
  `fit.aspect`.

### Changed

- min-type (set, or the size class's min-font) is a hard floor for every text of a fitted map:
  sublabels, badges, the legend and notes included.
- `Ask` for maps draws the target's own width and refines each step by bisection
  (`AskRefine`), so a frame `Draw` fits with nothing given never needs more by Ask.
- A name at the rim of a fixed canvas may slide back onto it; boxes leave the legend room when
  centring would put it over them. Goldens updated (the map set: three errors fewer).
- The CLI draws maps and DOT through `inqwire.Draw`.

## [0.4.1] - 2026-12-13

### Fixed

- `Result.ShrinkTo` on a drawing made without a target that already fits its room now gives a fit
  report too (judged at the class of its printed width), so hosts need no fit check of their own.

## [0.4.0] - 2026-12-13

### Added

- `Options.Family`: a host's house font, the family text prints and
  measures in when the source names none; set before layout, kept
  through every fitting step.
- Growth limits: style properties `fit.grow` (the most a diagram
  scaled into its target grows past its own size) and `fit.max-type`
  (the largest ordinary type, for maps too; 0 is the class's
  `max-font`); `FitReport.Held` says which held it.
- The printed size: `Size.PrintWidth`/`PrintHeight` and the same in
  `FitReport`, the margin included: the SVG's size. The margin is the
  style property `fit.margin` (default 4 pt, 0 for none), in printed
  points and counted inside the target. `Scene.View` and
  `Scene.PrintSize` give it for any scene.
- `Result.ScaleBy` and `Result.ShrinkTo`: a scale the host applies
  afterwards is recorded (`FitReport.HostScale`), and the fit, the type
  floor and `text_too_small` are judged again as printed.
  `check.TextSize` is that check alone. A drawing made without a target
  gets a report there, its floor the class its printed width falls in.
- `FitReport.Smallest`: the printed size of the smallest text.
- `inqwire.Ask`: what a drawing needs before a host settles its frame:
  the smallest frame (printed, margin included) it fits in with nothing
  given, and after each give step, with the type it prints at there
  (`Needs`, `Need`). A DOT diagram is laid out as Draw would for the
  target and its needs follow by arithmetic; a map is drawn at a range
  of widths (`AskWidths`), good to a step of 15%.
- Reflow: a DOT diagram drawn for a target whose layout as written
  prints its type under the class's size is laid out again in a few
  fixed ways (the other rank direction, the sinks under a node
  staggered over two or three ranks, both) and the one that prints
  largest in the target's box is kept, the layout as written unless
  another gains a tenth; the note `reflow` and `FitReport.Reflow` say
  so. `fit.reflow = 0` or `reflow=false` on the graph keep it as
  written. The timeline now prints at 10 pt in a pocket target (held at
  the class's max-font), not 2.7; the UN chart at 5.8, not 1.6.
- Dense diagrams (`fit.polyline`, default 2 edges per node) printed
  under the class's size draw their edges as straight segments when the
  source names no `splines` and that draws with no more problems.
- DOT fitting gives `spacing`: Graphviz lays the diagram out again with
  `nodesep` and `ranksep` at `fit.spacing` of theirs, kept when it
  prints larger.
- Reflow compares layouts for a target with no height as if it were
  `fit.tall-aspect` (√2) times as tall as wide, so a long strip does not
  win by its width alone; the drawing still prints at any height.
- Size classes have a `max-font` (pocket 10, page 12, poster 20 pt):
  by default a small diagram in a large target grows no larger.
- The contact sheet shows each drawing at the size it prints.

### Changed

- The SVG's root width and height are the drawing as printed: a diagram
  scaled into its target writes the target's size, not its canvas's
  (the viewBox stays in canvas points). A host that multiplied by
  `Size.Scale` itself must stop.
- A DOT diagram's fit is scaled so that it and its margin fit the
  target; before, the margin came on top.
- `FitReport.Width`/`Height` are the target box for DOT too (they were
  the scaled drawing).
- `text_too_small` judges against the type floor (`fit.min-type`, else
  the class's min-font), as the fit does.

### Fixed

- An edge whose Graphviz route comes in several pieces
  (`concentrate=true`) was read as its first piece only, and its
  arrowhead drawn from there to the far tip: a black wedge across the
  drawing. The pieces are joined and a tip kept only at the route's end.

- A DOT diagram's printed type was reported from InqWire's default
  14 pt, not the size its labels are set in (`label.TypeSizes`): the
  fit note said 7.9 pt where the nodes printed at 5.7.

## [0.3.0] - 2026-12-13

### Fixed

- An edge whose Graphviz route comes in several pieces
  (`concentrate=true`) was read as its first piece only, and its
  arrowhead drawn from there to the far tip: a black wedge across the
  drawing. The pieces are joined and a tip kept only at the route's end.

- The same drawing on every platform: arm64 (macOS, ARM Linux) drew
  Berlin, Helsinki and Lindau differently, because fused multiply-adds
  moved a few stations of the schematic layout by a grid step. Products
  that decide anything are now rounded on their own, lengths use
  `math.Sqrt`, and the label solver snaps geometry to 1/1024 pt and
  keeps costs in whole units, so incremental costs are exact. CI runs
  on ubuntu-24.04-arm too, and uploads the problems.txt it drew when
  it differs.

### Added

- `inqwire.Draw`: one call reads a map or DOT (no files), with the
  host's Measurer, target size, style properties, give order and extra
  assertions, and returns a queryable `Result` (nodes, labels placed or
  left out with what displaced them, lines and stops in drawn order,
  areas, legend, size, fit report, assertion outcomes with their source
  text). `gv.Engine` is the DOT engine; the root package links no
  Graphviz.
- Drawing for a size: `scene.Target` and size classes (pocket, page,
  poster); `[map] size`; a DOT diagram is scaled into the target, with
  `text_too_small` when its text then prints too small.
- Fitting, one pass: a drawing with a target gives way in the order of
  `give` (minor-labels, detail, spacing, type), stopping as soon as it
  fits, type never below `min-type`; the note `fit` always reports the
  outcome, `fit_floor` when the floor is not enough; every name left out
  is `label_dropped`. `[map] give`, `[map] min-type`.
- Importance of names (`minor`, `normal`, `major`, `key`): from a
  station's role by default, `importance` on a station or a DOT node or
  edge.
- Leader lines for major names with no room beside their node.
- Style properties (`scene.Properties`, `Scene.Knobs`): every new knob
  named, with a default, for the style layer to come.
- Source checks: `geo_swapped`, `station_far_out`, `ring_degenerate`,
  `ring_self_touch`, `ring_self_cross`, `ring_covers_stations`.
- An automatically enlarged crowded centre for schematic maps without
  `expand` (`expand_auto`; `expand = false` keeps the map plain).
- Legend columns for long legends; lines drawn alike share one entry.
- `check.Evaluate` and `check.Assert`: every assertion's outcome.
- The set: four OpenStreetMap networks and six DOT diagrams with their
  own problems.txt.

### Changed

- The legend's place is chosen by what lies under it, not by three
  whole solves: stable when a station is added far away, and faster.
- The label search keeps candidate costs incrementally: Berlin labels in
  seconds instead of over a minute.
- A group's title steps aside from an edge through its middle.
- `line_detour` only for edges of a line: a DOT arrow is no route.
- The contrast check knows every CSS colour name.
- A position off the globe is an error when reading that says when the
  swapped numbers would be on it.

## [0.2.1] - 2026-12-12

### Added

- `label.Result.Displaced`: labels placed away from their own best
  place, with what is in the way there. A failed `area:`, `water:` or
  `terminus:` assertion, `label_far` and `water_over_label` end with
  what took the name's place; `label_offset_moved` names it instead of "lines or areas
  there cost more".
- The note `area_label_off`: a feature's name mostly off its feature,
  when no assertion asks about it.
- `label.Cover`, `label.OffArea`, `label.AreaReachEm`.
- Muĉjo's Lisbon suburban map with the Seixal and Montijo ferries
  (`lisbon-suburban-ferries`) in the set; stability tests over the set.

### Changed

- An area or water feature's name stays on its own feature: an
  anchored name is also offered places wholly on it within four font
  sizes of its point, and a name more than a fifth off its feature is a
  conflict the pair search resolves (a station's name that took its
  place steps aside).
- The geographic projection's reference latitude is the middle of the
  stations' latitudes, not their mean, so a station added inside the map
  moves nothing else.

## [0.2.0] - 2026-12-12

The guide round: nine real maps by Muĉjo and two outside networks as
one fixture set (maplang/testdata/maps), judged together at pocket
size. docs/DESIGN.md, "The guide round", has the reasons.

### Added

- The set: his nine specs, the Prague metro and the Toronto streetcar
  (OpenStreetMap, ODbL), TestSet with problems.txt, and
  internal/sheet for a contact sheet.
- `[note.ID]`: free text on the map. `[map] notes`: footnotes in the
  legend box, also with `legend = false`.
- `[box.ID]`: heading and body text in a box (`text`, `items`, `pos`,
  `size`, `row`; `[map] columns`), and the `in:THING:PLACE` assertion.
  maplang/testdata/aml-boxes.toml.
- `casing` on styles and lines, `[map] casing = "auto"`; the note
  `line_low_contrast`.
- `expand.grow` (the crowded centre grows; `grow = false` keeps it) and
  `expand.outer` (shorter outskirts); the note `expand_grown`.
- Checks `legend_overlap`, `legend_over_line`, `label_ambiguous`, and the
  notes `edge_touches_label`, `label_offset_moved`.

### Changed

- The legend is placed in free space along the canvas edge, not always
  in its corner.
- A style's `legend` entry counts lines with `legend = false`.
- `edge_through_label` and the solver measure the letters (ink box)
  against the line's centre.
- Labels stay within 2.4 font sizes of their station.
- A context corridor is drawn only when at most 1.3 times the straight
  way.
- A hub draws one capsule, without its members' rings.

## [0.1.0] - 2026-12-12

The first real map, Muĉjo's MTS light metro (now
maplang/testdata/mts.toml), showed what the synthetic fixtures had not.
docs/DESIGN.md, "The MTS trial", has the whole story.

### Added

- `text.Metrics`: real advance widths of Jost, Liberation Sans (Arial,
  Helvetica), DejaVu Sans and Noto Sans, generated by internal/fontgen;
  a family list measures as the widest font it may resolve to.
- A minimum gap between labels (`label.GapEm`, half a font size) and the
  `label_gap` check.
- Sublabels as their own line (`Label.Sub`): smaller, grey, set apart.
- Checks `line_loops_back`, `junction_off_trunk`, `line_detour`,
  `water_over_station`, `position_untangled` and `water_over_label`
  (info).
- maplang/testdata/mts-trial.toml, the MTS spec exactly as tried.
- Golden files compare equal when every number is within 0.05
  (`fixture.SameSVG`), so another processor's rounding does not fail
  them.
- Context lines (`context = "corridor" | "badge" | false` on a line;
  `Line.Context`): drawn beside the corridor they share, or as badges on
  their stations' names (`Label.Badges`). A two-stop line whose stops
  other lines join is a corridor line by default.
- `[map] subtitle` and `show_title`; the title and subtitle are drawn at
  the top of the legend box.
- Termini (class `terminus`) and hubs are emphasised; map names have a
  white halo.
- `metro.Options.NoUntangle` and `metro.Result.Untangled`.
- GitHub Actions CI: go vet and go test on Linux, macOS and Windows.
- This changelog.

### Changed

- The default measurer is `text.Metrics` instead of `text.Rough`; label
  boxes are wider, so every golden file moved.
- Each drawn line of a label is a `<text>` of its own (was tspans).
- Before the schematic layout, a stop at the end of a short link where a
  line turns back is moved on along the line; the climb may not add a
  hairpin.
- Coastlines are clipped to the canvas, keep stations and features on
  their side, follow nearby stations more closely and have rounded
  corners.
- The legend draws an unstyled line as wide as the map does (1 pt, was
  2).
- go.mod asks for Go 1.23 (was 1.27.5).

### Fixed

- An edge whose Graphviz route comes in several pieces
  (`concentrate=true`) was read as its first piece only, and its
  arrowhead drawn from there to the far tip: a black wedge across the
  drawing. The pieces are joined and a tip kept only at the route's end.

- `legend = false` on a line no longer fails the `legend` assertion.
- `only:` with a network name instead of a mode reports the mode to use.

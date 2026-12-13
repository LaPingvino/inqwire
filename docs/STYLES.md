# Styles, style tests and fitting

Status: built in 0.5 (unreleased), from the design revised with the first user's feedback
(handover 105). What is not built yet is marked **(not built)** where it comes up. The code is
package `style` (sheets, the cascade, the shipped sheets), `check/styleassert.go` (style
assertions) and the fitting in `scene/fit.go` and `maplang`.

## The idea

A spec says **what** a diagram is and what must hold: the stations and the order of their lines,
the nodes and edges of a flowchart, "Fertagus doesn't run via Rossio", "Barreiro is in Área 4".
A **style sheet** says **how it looks**, the way CSS separates content from presentation. The
same Lisbon spec prints as an octilinear schematic, as flowing curves, on a grid or as a national
rail map by swapping the sheet; a flowchart prints plain or in a house style.

Styles work in diagram terms: nodes, edges, lines, groups, areas and the legend. Maps are one use
among many; a map's kinds (station, interchange, river) are classes.

Two differences from CSS shape the design:

1. **Much of a diagram's style shapes the layout, not only the paint.** "Lines run at 45° only"
   changes where every station goes.
2. **A style is a promise that can be checked.** A sheet that says "octilinear, horizontal
   labels" verifies that the result really is (style assertions, below).

## A sheet

```toml
[style]
name = "my-metro"
extends = "schematic"          # a shipped sheet, or another sheet file (my-base.toml)
description = "…"

[style.fit]                    # fitting defaults (below)
min-type = 6
give = ["minor-labels", "detail", "spacing", "type"]

[style.asserts]                # checked on every drawing in this sheet
all = ["angles-in:octilinear:not=ferry", "labels:horizontal", "legend-clear"]

[rule."*"]                     # the drawing and every element
font-family = "Jost, sans-serif"
corner-radius = "0.9em"
label.reach = 2                # any style property (scene.Properties) by name

[rule.station]                 # a map's stations are nodes of class station
marker = "tick"

[rule."station.interchange"]
marker = "circle"
marker-size = "1.1em"

[rule."line.ferry"]
dash = [4, 3]

[rule."#azul"]                 # one element by id
colour = "#0b7ec2"
```

Lengths are points (`3`, `"3pt"`) or em of the drawing's type size (`"0.9em"`). An unknown
table, key or property, a property on an element it does not apply to, or a value that is not
built is an error naming its place (`rule.station.marker: wants one of …`).

### Selectors and the cascade

A selector is a type, classes and an id, as in CSS: `node`, `edge`, `line`, `group`, `area`,
`legend`, `drawing` or `*`; then `.class` and `#id` parts (`station.interchange`, `line.river`,
`#azul`, `.ferry`). A bare word that is not a type is a class: `station` selects nodes of class
`station` (a map's stations), `hub`/`box` groups of that kind. Classes come from the source: a
map station's role (`station`, `interchange`, `terminus`), a line's mode and class (`ferry`,
`river`), a box's class, a DOT element's `class` attribute.

Rules apply in order of specificity (ids, then classes, then the type), then in the order they
are written; `extends` chains come first. Relational selectors (`line > station`, `group station`)
and a `label` selector are **(not built)**.

**Precedence:** built-in defaults, then the sheet, then the spec's own hints (a `[style.X]` table
in a map, a DOT attribute), then the host (`Options.Knobs`, `Options.Give`, `Options.Family`).
A sheet only fills what the source leaves unset: a map that colours its lines keeps its colours
in every sheet.

## Properties: layout-shaping and paint

Every property has a kind, and the code enforces it: a sheet is applied in two phases. The
**layout phase** runs before layout and writes only layout-shaping properties; the **paint
phase** runs after the label solver has placed every name, just before the checks and the SVG.
So a paint property cannot move anything, and a test holds that (below).

| Kind | Properties |
|---|---|
| Layout-shaping | `line-width`, `font-family`, `font-size`, `bold`, `italic`, `marker` (`circle`, `dot`, `tick`, `box`, `none`), `marker-size`, `shape`, `label-side`, `arrow`, `angles` (`octilinear`, `orthogonal`, `hexalinear`, `any`), `route-shape` (`polyline`, `smooth`), `corner-radius`, `line-gap`, `grid`, `margin`, `label-rule` (`horizontal`, `along`), `rank-direction`, `node-spacing`, `rank-spacing`, `edge-routing` (`spline`, `polyline`, `straight`, `orthogonal`), `edge-router` (`graphviz`, `inqwire`, `repair`), `edge-bundle`, and every style property in `scene.Properties` by name (`label.reach`, `fit.min-type`, `legend.columns-max`, …) |
| Paint | `colour` (`color`, `stroke`), `fill`, `text-colour`, `dash`, `casing`, `outline-width`, `halo`, `halo-width`, `background` |

`inqwire styles` prints the full table with what each property applies to.

This differs from the first design's table, deliberately: **line widths, typography and marker
sizes are layout-shaping.** Lines side by side take their widths' room, a station's marker covers
its lines, and names are measured in their type before they are placed; treating them as paint
would make "paint moves nothing" false. Halo width is paint: the halo is drawn under the text and
takes no room. A sheet that wants room for halos says so with layout properties (`label.reach`,
the solver's gaps).

`angles = "orthogonal"` (horizontal and vertical) and `"hexalinear"` (horizontal and at 60° to
it) run through the octilinear layout's machinery: the same grid, the same costs with the set's
step (deviation sin²(180°/step·θ)), one-corner routes between the set's two directions either side
of a link, coastlines simplified to the set. A map whose `layout` is `"schematic"` takes the
sheet's set; `layout = "orthogonal"` or `"hexalinear"` in the map wins over the sheet.

Not built: `angles` `curved` (`route-shape = "smooth"` curves the lines), `label-rule` `any`, text `case`, interchange shapes `capsule` and `connector`.

### Edge routing (DOT diagrams)

Graphviz orders the ranks and places the nodes; who draws the edges between them is a style:

| `edge-router` | What |
|---|---|
| `repair` (default) | Graphviz's routes, except those that run through a node that is not one of their ends or through a group's title: InqWire reroutes those, around every node box and title, crossing the routes kept as little as it can |
| `inqwire` | InqWire routes every edge (package `route`): around node boxes and titles, crossing a group's frame only where it must, ports spread along node sides (a crowded side spills onto its neighbours), crossings kept down greedily, routes drawn towards Graphviz's channels on the rank lines, runs sharing a channel moved apart |
| `graphviz` | Graphviz's routes as they are |

`edge-routing` is the shape: `spline` (curves; InqWire's are its orthogonal routes with rounded
corners), `polyline` (straight segments; InqWire's pulled taut past the obstacles), `straight`
(Graphviz's straight lines) or `orthogonal` (horizontal and vertical runs, always InqWire's:
Graphviz's own orthogonal routes end away from their heads in this build). `edge-bundle = true`
gives edges with a common source or target one port and a shared trunk, split as late as they
can be (InqWire's router). In DOT: `router=inqwire|repair|graphviz`, `bundle=true`, and
`splines=ortho` means InqWire's orthogonal routes.

`label-rule = "along"` (style property `label.along = 2`) sets an edge's name along its edge,
turned to the direction of the stretch it lies beside, and a river's or other feature's name along
it; unset (`label.along = 1`) only a feature's name is turned, where it follows the feature;
`horizontal` (`0`) keeps every name level.

## Attaching a sheet

- In a map: `[map] style = "schematic"` or `style = "my-metro.toml"` (next to the map).
- In DOT: `graph [style="technical"]` (or `style = "technical"` at the top of the graph). Graphviz's
  own style words (`filled`, `dashed`, `rounded`, …) stay Graphviz's; a cluster's `style=filled`
  is untouched.
- On the command line: `inqwire render --style schematic map.toml` (and `check`), or `--style my.toml`.
- From a host: `Options.Style`, a `*style.Sheet`, replaces the source's sheet; `Options.Lookup`
  finds `extends` and sheet files the source names.

### For InQuire

A diagram block that names a sheet path (or a shipped name) resolves it against the document's
directory and passes it in:

```go
lookup := style.FSLookup(os.DirFS(docDir))
sh, err := style.Resolve(name, lookup)      // "pocket-guide", or "styles/guide.toml"
// or, from bytes: sh, err := style.Parse(src, lookup)
r, err := inqwire.Draw(ctx, diagram, inqwire.Options{
	Style: sh, Lookup: lookup, Target: target, Measurer: m, Family: family})
needs, err := inqwire.Ask(ctx, diagram, inqwire.Options{Style: sh, Lookup: lookup, Target: target})
```

`sh.Fit` holds the sheet's fitting defaults (`Fit`, `Shrink`, `Grow`, `MinType`, `MaxType`,
`Aspect`, `Reflow`, `Give`): InQuire reads `sh.Fit.Fit` (`frame`, `content`, `width`, `height`)
for a block that names no `fit` of its own. InqWire applies the rest itself. Errors are
`*style.Error` (sheet, place, message); an unknown name is `style.ErrUnknown`.

## Shipped sheets

Each is written from published conventions of its kind, never copying any house's artwork, names
or fonts; they use free fonts (Jost, DejaVu Sans, Noto Sans, Liberation Sans) and InqWire's own
names. A test keeps house names and their typefaces out.

| Sheet | For | What it says | Asserts |
|---|---|---|---|
| `base` | anything | nothing: InqWire's defaults | none |
| `schematic` | metro maps | octilinear, corners 0.9em, ticks for stops, rings for interchanges, heavy lines | `angles-in:octilinear:not=ferry`, `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `flowline` | metro and tram maps | each line one flowing curve (`route-shape = "smooth"`), dots, warm paper | `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `gridline` | metro maps | octilinear on a coarse grid, sharp corners, dots | `angles-in:octilinear:not=ferry`, `markers:station=dot` |
| `mainline` | national and regional rail | geography kept (`angles = "any"`), thin lines, open circles | `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `technical` | DOT diagrams | DejaVu Sans, straight segments, boxes, open arrows, black on white | `labels:horizontal`, `legend-clear` |
| `pocket-guide` | pocket transit guides | fitting only: min-type 6 (hard floor), give order `minor-labels, detail, spacing, type`; extends `base`, so combine it by extending it or copying its `[style.fit]` | `min-type:6`, `label-distance:2.4em`, `legend-clear` |

Every shipped sheet's assertions hold on the fixtures it targets (`TestShippedSheetsHold`).

## Style assertions

A sheet's `[style.asserts] all` uses the assertion language of maps (docs/MAPS.md), and adds:

| Assertion | Holds when |
|---|---|
| `angles-in:SET[:not=A,B]` | every line's straight runs and curve ends lie in SET (`octilinear`, `orthogonal`, `hexalinear`), lines A, B (ids or classes) excepted |
| `labels:horizontal` | every name is set horizontally (none turned along its feature) |
| `markers:CLASS=MARKER` | every node of CLASS has that marker |
| `min-type:SIZE` | no text prints under SIZE (names, sublabels, badges, the legend, notes) |
| `label-distance:LENGTH` | every name beside its node lies within LENGTH of it (points or em; a name on a leader is tied by its line) |
| `legend-clear` | the legend covers no node, hub or box, name or line |

Failures are reported with their place, like every other problem (`assert_failed`, the first
places named and how many more), in `inqwire check`, in InQuire's `check` and in `inquire test`.

## Fitting

One fitting vocabulary serves both engines: InqWire for diagrams, InQuire for text frames.

| Hint | Meaning | Built |
|---|---|---|
| `fit` | `frame`, `content`, `width`, `height` | the host's (InQuire's `fit=`); a sheet's is a default the host reads; `inqwire.Draw` takes it from `Options.Target` |
| `shrink`, `grow` | `shrink = "70%"`: type no smaller than that share of the class's; `grow = "120%"` | yes (`fit.shrink`, `fit.grow`) |
| `min-type`, `max-type` | type limits; `min-type` is a **hard floor** | yes (`fit.min-type`, `fit.max-type`) |
| `aspect` | `keep`: the drawing keeps its proportions in the frame; `free` | yes (`fit.aspect`) |
| `reflow` | diagrams: change direction, stagger wide ranks | the switch (`fit.reflow`); folding long chains **(not built)** |
| `give` | the order things give way | yes (`[map] give`, a sheet's, `Options.Give`) |

**min-type is a hard floor.** On a map fitted to its target, every text is held at or above the
floor (`min-type` or `shrink` from the source, the sheet or the host, else the size class's
`min-font`): names, sublabels, badges, the legend
and notes. Sublabels are sized from the name's type but never under the floor. A name that
cannot then find room gives way by the give order (dropped or leader-lined, and named); if
nothing works the outcome is `fit_floor`, never a quietly smaller render. A fit report never says
"nothing had to give" together with text under the floor.

**Dropping is part of fitting.** Leaving out minor labels, stops or branches is one kind of
giving way, done by the same pass that tightens spacing and shrinks type, in the order `give`
names, stopping as soon as the result fits. Everything dropped is reported **by name**, success
included (`fit` note: class, scale, type, printed size, what gave, what was tried and undone,
names left out). A step that changes nothing (detail on a map with no detail-level stops) is
skipped.

Why labels give before spacing: in a real pocket transit guide, tightening spacing first produced
crowded centres with every label present and none readable.

**Negotiation.** `inqwire.Ask` states the needs before anything is drawn: the smallest frame with
nothing given and after each give step, with the type it prints at. For a map it draws the target's
own width and a ladder of widths, and narrows each step's bound by bisection (`AskWidths`,
`AskRefine`); because the target's width is among those drawn, a frame `Draw` fits with nothing
given is never smaller than Ask's nothing-given need. `Draw` fits into the frame the document
settles; `Result.ScaleBy` records a shrink the document makes afterwards. Growing the frame or
moving the diagram to its own page is InQuire's half.

## How it is tested

- **Paint moves nothing** (`TestPaintMovesNothing`, `TestPaintInvisibleToLayout`): for every
  paint property in the table, every fixture (the map set, the synthetic maps, the DOT diagrams)
  is laid out with and without a changed value; every node, route, group, area, label box,
  leader, the legend and the names left out must be identical to the bit. Once more at pocket
  size with every paint property changed at once. A new paint property is tested without being
  listed; one that starts to move things fails. A control test shows layout-shaping properties do
  move things.
- **Shipped sheets hold** on their targets (`TestShippedSheetsHold`), and sheets attach every
  way listed (`TestSheetAttaches`).
- **The pocket guide** (`pocket-guide` on the guide maps at 300 pt), as contact sheets and its
  asserts in the test above.
- **Ask agrees with Draw** on the guide map at 306 pt with min-type 7.

## Open questions

- How far the curved style can go with the current layout engines, or whether it needs its own
  layout (hexalinear and curved angle sets).
- Whether more house-style sheets live in InqWire, or in a separate repository of sheets.
- Which relational selectors are worth having (`line > station`, `group station`).

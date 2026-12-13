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
extends = "schematic"          # a shipped sheet, or another sheet file (my-base.toml, beside this one)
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
built is an error naming its place: the key and the line and column it is written at
(`style guide.toml: line 12, column 3: rule.station.marker: wants one of …`). TOML that does not
parse says its line and column too. Both are a `*style.Error` (`Where`, `Line`, `Col`, `Msg`); a
map's are a `*maplang.Error` with the same fields.

**extends** names a shipped sheet, or a sheet file relative to the folder of the sheet that
extends it: `styles/guide.toml` extending `house.toml` is `styles/house.toml`. When the host's
files have no such file, the name is looked up from the top of the host's files as well (where
0.6 and earlier looked), and a name starting with `/` is from the top only. A sheet read from
bytes with `style.Parse` has no folder: its extends are from the top; `style.ParseFile(src, name,
lookup)` reads it as the file `name`.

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
| Layout-shaping | `line-width`, `font-family`, `font-size`, `bold`, `italic`, `marker` (`circle`, `dot`, `tick`, `box`, `none`), `marker-size`, `shape`, `label-side`, `arrow`, `angles` (`octilinear`, `orthogonal`, `hexalinear`, `any`), `route-shape` (`polyline`, `smooth`), `corner-radius`, `line-gap`, `grid`, `margin`, `label-rule` (`horizontal`, `along`), `rank-direction`, `node-spacing`, `rank-spacing`, `edge-routing` (`spline`, `polyline`, `straight`, `orthogonal`), `edge-router` (`graphviz`, `inqwire`, `repair`), `edge-bundle`, `reduce` (`never`, `needed`, `always`), and every style property in `scene.Properties` by name (`label.reach`, `fit.min-type`, `legend.columns-max`, …) |
| Paint | `colour` (`color`, `stroke`), `fill`, `text-colour`, `dash`, `casing`, `outline-width`, `halo`, `halo-width`, `background`, `scale-colours` (on `legend`: the colours of a value scale's steps) |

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

`route-shape = "smooth"` curves the lines: on a schematic layout each keeps its octilinear track,
every corner rounded as far as its runs allow; on a geographic layout each link is one curve
through its stops, lines side by side sharing their directions. It applies to the drawing and to
lines (`[rule."line.rail"] route-shape = "smooth"`); lines side by side on a link keep one shape,
curved only when all of them are.

Not built: `angles` `curved`, `label-rule` `any`, text `case`, interchange shapes `capsule` and `connector`.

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

### Dense graphs (DOT diagrams)

A dense directed graph (a package import graph, a build or dependency graph) prints tiny and
tangled when every edge is drawn: its width is the long edges running past whole ranks. Two
properties leave edges out so that it reads; each says so in a note (`edges_omitted`), never
silently, and the DOT written back keeps the edges (`iw_omitted`).

| Property | What |
|---|---|
| `reduce` (`graph.reduce`) | the edges a longer path implies (A→C beside A→B→C), the transitive reduction: what leads to what still reads, which of those are also direct does not. `needed` (1, the default): only when the layout as written and every reflow of it still print the type under the size class's size and leaving them out prints it at least 10% larger; `always` (2), as in a dependency graph where reachability is the point; `never` (0). An edge with a name, a port, a line or a look of its own (class, colour, width, dash, arrows, layer or an attribute such as minlen other than most edges have), a self-loop or an edge on a cycle always stays. On the graph: `reduce=true` (always) or `reduce=false` (never) |
| `graph.hub` | a share of the nodes (0.2): a node at least that share point to, and at least 6, is a hub (a base library every package uses); the edges into it are left out and its name gets a second line, "N more edges in". An edge that is its tail's only one stays. 0 (the default): no hubs |

On the DOT set at 800 pt, `reduce = "needed"` draws net/http at 10 pt type with 54 crossings
(8 pt and 1439 before), go/types' graph at 11.6 pt (6.2), cmd/go's packages at 10.5 pt (5.0),
and leaves the diagrams that read without it as they were (docs/DESIGN.md, "The dense round").

## Attaching a sheet

- In a map: `[map] style = "schematic"` or `style = "my-metro.toml"` (next to the map).
- In DOT: `graph [style="technical"]` (or `style = "technical"` at the top of the graph). Graphviz's
  own style words (`filled`, `dashed`, `rounded`, …) stay Graphviz's; a cluster's `style=filled`
  is untouched.
- On the command line: `inqwire render --style schematic map.toml` (and `check`), or `--style my.toml`.
- From a host: `Options.Style`, a `*style.Sheet`, replaces the source's sheet; `Options.Lookup`
  finds `extends` and sheet files the source names; `Options.DefaultStyle` is a house sheet.

### Which sheet

A drawing is drawn in one sheet, the first of:

1. the host's, `Options.Style`;
2. the one the source names (`[map] style`, a DOT graph's `style`);
3. the host's house sheet, `Options.DefaultStyle`, used only when the source names none;
4. none (InqWire's defaults, the same as `base`).

A sheet the source names that cannot be used (not shipped, a file the Lookup lacks, a sheet that
does not read) is not replaced by the house sheet: the drawing is drawn in none and carries the
error `style_unresolved`, naming the sheet and why. `Result.Sheet` says which sheet was used,
from where (`SheetHost`, `SheetSpec`, `SheetDefault`, or `SheetNone` when the host said
`Options.NoStyle`: no sheet at all), the name the source gives and the fit taken;
`inqwire.SheetFor` says the same without drawing, so a host need not read specs. For a DOT source
it reads the root graph's style from the tokens alone (`dot.NamedSheet`), without Graphviz, so a
host can list the sheet files a document needs cheaply.

The fit the target is taken by is the host's `Options.Fit` (`frame`, `width`, `content`) when it
gives one, else the sheet's `[style.fit] fit`, else the target as given. A host that has its own
fit setting passes it and hands over the sheet as it is.

- `frame`: the box `Target.Width × Target.Height`.
- `width`: the width binds, the height is the drawing's own; a `Target.Height` is the most it may
  take. A map taller than that at the width is drawn narrower (its proportions, its legend band
  kept; `FitReport.MaxHeight`, `Narrowed`); a diagram is scaled into width × height.
- `content`: the drawing at its own size, for the host to shrink into its room (`ShrinkTo`); a
  `Target.Class` is kept: the drawing's type is set at the class's size (a map typeset in it, a
  DOT diagram scaled so its type prints so, its proportions as laid out) and judged against the
  class's floor, with a fit report.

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
for a block that names no `fit` of its own; with `Options.Fit` set to the block's own, InqWire
takes the host's fit over the sheet's itself. InqWire applies the rest itself. Errors are
`*style.Error` (sheet, place, line and column, message); an unknown name is `style.ErrUnknown`.
A document's house sheet goes in `Options.DefaultStyle`; a block's own `style=` in `Options.Style`.

## Shipped sheets

Each is written from published conventions of its kind, never copying any house's artwork, names
or fonts; they use free fonts (Jost, DejaVu Sans, Noto Sans, Liberation Sans) and InqWire's own
names. A test keeps house names and their typefaces out.

| Sheet | For | What it says | Asserts |
|---|---|---|---|
| `base` | anything | nothing: InqWire's defaults | none |
| `schematic` | metro maps | octilinear, corners 0.9em, ticks for stops, rings for interchanges, heavy lines | `angles-in:octilinear:not=ferry`, `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `flowline` | metro and tram maps | flowing lines (`route-shape = "smooth"`: rounded tracks on a schematic layout, one curve a link on a geographic one), dots, warm paper | `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `gridline` | metro maps | octilinear on a coarse grid, sharp corners, dots | `angles-in:octilinear:not=ferry`, `markers:station=dot` |
| `mainline` | national and regional rail | geography kept (`angles = "any"`), thin lines, open circles | `labels:horizontal`, `markers:interchange=circle`, `legend-clear` |
| `technical` | DOT diagrams | DejaVu Sans, straight segments, boxes, open arrows, black on white | `labels:horizontal`, `legend-clear` |
| `dependencies` | dependency graphs (imports, packages, build targets) | `technical`, with `reduce = "always"` and `graph.hub = 0.2`: edges implied by longer paths and edges into a base library left out, and noted | `labels:horizontal`, `legend-clear` |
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
| `centre-gap:LENGTH`, `centre-overlaps:N`, `centre-far:N`, `centre-through:N`, `centre-spacing:LENGTH` | the crowded centre reads at least so well (docs/MAPS.md, "Assertions"); e.g. `centre-gap:0.5em`, `centre-through:0` |

Failures are reported with their place, like every other problem (`assert_failed`, the first
places named and how many more), in `inqwire check`, in InQuire's `check` and in `inquire test`.

## Fitting

One fitting vocabulary serves both engines: InqWire for diagrams, InQuire for text frames.

| Hint | Meaning | Built |
|---|---|---|
| `fit` | `frame`, `content`, `width`, `height` | the host's (InQuire's `fit=`, `Options.Fit`) over the sheet's; `inqwire.Draw` applies `frame`, `width` and `content` to `Options.Target` |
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
names, stopping as soon as the result fits; of the attempts it keeps the one with the fewest errors
(then the fewest names without a place, the earlier on a tie), so a name dropped and reported beats
one drawn clipped or over another. Everything dropped is reported **by name**, success
included (`fit` note: class, scale, type, printed size, what gave, what was tried and undone,
names left out). A step that changes nothing (detail on a map with no detail-level stops) is
skipped.

Why labels give before spacing: in a real pocket transit guide, tightening spacing first produced
crowded centres with every label present and none readable.

**Negotiation.** `inqwire.Ask` states the needs before anything is drawn: the smallest frame with
nothing given and after each give step, with the type it prints at. For a map it draws widths on a
grid: the target's own width and the rungs of one ladder of widths 2% apart, the same for every
target, from a quarter to twice the target's (`AskOptions`), several at once; the widths it drew
come back in `Needs.Samples`, and a later Ask handed them (`AskOptions.Samples`, for another target
too) draws none of them again and answers the same: when the target's width fits having given a step, that step's need is where the
run of fitting widths holding the target ends below; else a boundary above the target found by
probing (where fitting is not monotone in width, a fitting run between probes can be missed).
Each step's need reads only whether the map fits having given that step's prefix of the give
order, so `Ask` with a shorter give order (`Give = {}`: nothing given) answers what a longer one
answers first. Because the target's width is on the grid, a frame `Draw` fits with nothing given
is never smaller than Ask's nothing-given need; `AskOptions.Prior` hands Ask that `Draw`'s result
so the target's width is not drawn twice. A host that only needs to know whether the drawing fits,
or what it needs at or below its target, sets `AskOptions.NotBelow`: a step that fits at the
target is answered with the target's own drawing (`Need.AtTarget`), so a map that fits with
nothing given and a Prior costs no drawing. Under a width fit with a height cap the target's own
width is drawn capped, as Draw draws it; the other widths are drawn free, their printed heights
for the host to hold against its room. Ask is cancelled with its context. `Draw` fits into the
frame the document settles; `Result.ScaleBy` records a shrink the document makes afterwards.
Growing the frame or moving the diagram to its own page is InQuire's half.

**A legend of its own.** On a map fitted to a width, whose height is therefore free, a legend that
covers a station, hub or line wherever it goes along the edge gets a band below the map (above for
a north corner): the canvas grows by its height, as a drawing on a canvas that is not fixed puts
its legend below the drawing. The band starts clear of everything drawn (a station the give step
spacing brought to the canvas edge too), and a name that finds no place is drawn on other names
rather than under it. A width fit with a height cap keeps the band (the map narrows to make room
for it), but never by losing it: a narrower width where the band no longer fits beside the map is
not kept; when no width keeps it, or the narrowed map has errors, the map is drawn as a frame of
the width and the cap (the legend beside the map) and the better is kept, a clear legend first
(`FitReport.Framed`). Style property `legend.band = 0` keeps it on the map.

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
- **The pocket guide** (`pocket-guide` on the guide maps in 252 and 300 pt columns), as contact
  sheets and its asserts in the test above.
- **Ask agrees with Draw** on the guide map at 306 pt with min-type 7, and with itself: a shorter
  give order's needs are a longer one's first, each need is a frame Draw fits in having given no
  more, at the need's size and type (`TestAskPrefixAgrees`), and neither the number of workers nor
  a prior Draw changes the answer.

## Open questions

- How far the curved style can go with the current layout engines, or whether it needs its own
  layout (hexalinear and curved angle sets).
- Whether more house-style sheets live in InqWire, or in a separate repository of sheets.
- Which relational selectors are worth having (`line > station`, `group station`).

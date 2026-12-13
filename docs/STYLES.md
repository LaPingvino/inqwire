# Styles, style tests and fitting (design; fitting partly built)

Status: design, revised with the first user feedback (handover 105). Style sheets, selectors
and style assertions do not exist in code yet; the fitting vocabulary is partly built (see
"Fitting, shared with InQuire" below and docs/DESIGN.md). It is published early so users can see
where InqWire is going and push back before it is built.

## The idea

A spec says **what** a diagram is and what must hold: the stations and the order of their lines,
the nodes and edges of a flowchart, "Fertagus doesn't run via Rossio", "Barreiro is in Área 4".
A **style sheet** says **how it looks**, the way CSS separates content from presentation. The
same Lisbon spec can then print as a TfL-style schematic, in the Lisbon Metro's own look, or as
an NS-style map, just by swapping the sheet. A flowchart can print plain, as a whiteboard sketch,
or in a corporate house style.

Two differences from CSS shape the design:

1. **Much of a diagram's style shapes the layout, not only the paint.** "Lines run at 45° only"
   changes where every station goes. CSS mostly paints boxes that a fixed layout produced.
2. **A style is a promise that can be checked.** A sheet that says "octilinear, horizontal
   labels" can verify that the result really is.

## Properties: layout-shaping and paint

| Kind | Examples |
|---|---|
| Layout-shaping | angle set (`octilinear`, `hexalinear`, `orthogonal`, `any`, `curved`), corner radius, spacing of parallel lines, grid, stop marker (`tick`, `dot`, `none`), interchange shape (`ring`, `capsule`, `connector`), label rules (`horizontal`, `along-line`, `any`), label side preference, detail levels, how centres expand, edge routing for diagrams (`spline`, `orthogonal`, `straight`, `bundled`), rank direction and wrapping |
| Paint | colours, line widths, casing, halos, typography (family, size, weight, case), marker sizes, fills, dash patterns, legend look |

Layout-shaping properties are read before and during layout. Paint properties are read only when
the scene is drawn. Keeping the two apart means a paint-only change never moves anything, and
the docs can say of every property which kind it is.

## Selectors and the cascade

Sheets select by element kind, class and id, with a cascade like CSS, written in TOML like the
rest of InqWire and like InQuire's own styles:

```toml designed
[style]
name = "tfl-like"
extends = "base"

[rule."*"]
angles = "octilinear"
corner-radius = "1.2em"
label-rule = "horizontal"
font = "Johnston, Gill Sans, sans-serif"

[rule.station]
marker = "tick"

[rule."station.interchange"]
marker = "ring"
ring-stroke = "0.6pt"

[rule."line.river"]
casing = "none"
label-rule = "along-line"
```

Order of precedence: built-in defaults, then the sheet (`extends` chains first), then the spec's
own per-element hints, then the host (InQuire), which may fix size and fonts. Every knob added in
earlier rounds (size classes, detail thresholds, leader-line rules, labels along paths, casing)
becomes a named property here, with its default in one place.

## House styles as shipped sheets

InqWire ships a small set of sheets, each written from the published conventions of a real house
style, never copying its artwork, names or fonts. Shipped sheets carry InqWire's own names; names
like "tfl-like" in this document are only illustrations. Transit house styles are recognisable and
protected, so this line stays bright. The candidates:

- **Geometric octilinear:** the classic schematic: 45° angles, ticks, ring interchanges.
- **Hexalinear and curvy:** 60° angles, and smooth curves, as in some newer metro maps.
- **Geographic-light:** real positions, lightly straightened, for regional and bus maps.
- **Lisbon-style, NS-style, Vignelli-style:** each as its sheet's own rules, under its own name.
- **Plain flowchart, sketch and architecture:** for diagrams.

A user's own sheet extends one of these, or starts from `base`.

## Styles carry their own tests

A sheet can carry assertions in the same language specs use, run after layout:

```toml designed
[style.asserts]
all = ["angles-in:octilinear", "labels:horizontal", "markers:station=tick", "min-type:6pt"]
```

So applying a style also checks that the result really is that style. When a layout can't honour
the style on a particular diagram (a curve that won't fit at 45°, a name that can't stay
horizontal), the failure is reported with its place, like every other problem, instead of the
style drifting silently. These show up in `inqwire check`, in InQuire's `check`, and in
`inquire test`.

## Fitting, shared with InQuire

One fitting vocabulary serves both engines: InqWire for diagrams, and InQuire for text frames
(copy-fitting, as in InDesign and Scribus).

| Hint | Meaning |
|---|---|
| `fit` | `frame` (fill the given box), `content` (take the size it needs), `width` / `height` |
| `shrink`, `grow` | allowed range, e.g. `shrink = "70%"`, `grow = "120%"` |
| `min-type`, `max-type` | type size limits. `min-type` is a **hard floor**, never a target to shrink toward: below it something else gives, never the type. If even the floor can't be met after everything else gave, that is a style-assertion failure with its place, never a quietly smaller render |
| `aspect` | `keep`, or `free` (allow reflow) |
| `reflow` | for diagrams: wrap ranks, fold long chains, change direction; for text: columns |
| `give` | the order in which things give way when they don't fit. Default for pocket and guide sheets: `["minor-labels", "detail", "spacing", "type"]`: first drop (or leader-line) the least important names, then minor stops and branches, then tighten spacing, and type last, only down to the floor |

A style carries default fit rules, so a "pocket guide" sheet brings its minimum type size and its
`give` order with it.

Built so far, as style properties (`scene.Properties`) a host sets through `Options.Knobs`:
`min-type` (`fit.min-type`, else the class's `min-font`), `max-type` (`fit.max-type`, else the
class's `max-font`), `grow` as a factor (`fit.grow`), `give` (`[map] give`, `Options.Give`), the
printed margin counted inside the frame (`fit.margin`), and for DOT diagrams `reflow` as a switch
(`fit.reflow`: the other rank direction, wide ranks of leaves staggered, chosen by what prints
largest in the frame). `fit` is the host's: InQuire's `fit=width|frame|content`. `shrink`,
`aspect` and the remaining reflow forms (folding chains) are not built.

**Dropping is part of fitting.** There is no separate "level of detail" feature: leaving out minor
labels, stops or branches is one kind of giving way, done by the same pass that tightens spacing
and shrinks type, in the order `give` names, stopping as soon as the result fits. Importance
(terminus, interchange, major, minor) only says what may go first. The same idea applies to
documents: content marked optional (a sidebar, a decorative picture, a "more" paragraph) can give
way to make a page count or a frame fit, and is reported the same way.

Why labels give before spacing: in a real pocket transit guide, tightening spacing first produced
crowded centres with every label present and none readable. A map that drops minor labels and says
so beats one that is complete and unreadable. Whatever order a sheet chooses, everything dropped is
reported **by name**, in `check` as well as in tests.

**Negotiation.** When a diagram sits in an InQuire frame, the two negotiate before anything is
drawn. The diagram states its needs ("needs 9 cm width to keep 7 pt type with every stop"), and
the document either gives it room (grows the frame, moves it to its own page), or the diagram fits
by its `give` order. The outcome is **always** reported, success included: the final size class,
scale and type size, labels and stops dropped by name, and any change to the frame (grown, moved to
its own page, fitted exactly). Silent success is how a page ends up nearly empty, or a map lands on
the wrong page with nobody told. The report has the same shape as a font substitution.

Built: the diagram's side. `inqwire.Ask` states the needs before anything is drawn (the smallest
frame with nothing given, and after each give step, with the type it prints at there); `Draw`
fits into the frame the document settles, its `FitReport` says the outcome (class, scale, type,
printed size, what gave and was dropped, a reflow, a growth limit that held); and
`Result.ScaleBy` records a shrink the document makes afterwards. Growing the frame or moving the
diagram to its own page is the document's (InQuire's) half.

## How it will be tested

- **First real test: a pocket transit guide.** Nine maps (five already drawn by InqWire, four still
  hand-drawn with specs ready) at pocket size, in five languages. A `pocket-guide` sheet carrying
  the minimum type size and what may be dropped, applied to all nine, with style assertions and
  negotiation reports checked by `inquire test`, exercises styles, diagram blocks and fitting at
  once, against the hand maps as the baseline.

- Restyle the same fixtures (the guide maps, Prague, Toronto, Berlin, Helsinki, the DOT diagrams)
  in several house styles. Each must pass its own style assertions, or report exactly where it
  can't.
- **Paint-only changes move nothing,** as a hard regression test per fixture in CI, not an
  intention. For every paint property, every fixture is laid out with and without it, and every
  position must be identical. The property table is the contract, and this test keeps a future
  paint property from quietly becoming layout-shaping. Halo width affecting label placement is the
  obvious trap: if halos need room, that room is a separate layout-shaping property.
- Fitting is tested by rendering each fixture at pocket, page and poster sizes and checking the
  reported outcome against what was drawn.

## Style assertions worth shipping

Beyond angles and label rules, the guide rounds asked for these as mechanical checks a style can
require. Some already exist as checks, and styles can make them hard:

- a label's distance from its own station (`label-distance:max`), building on `label_ambiguous`;
- the legend never covering a station, name or line, which is already an error since 0.2.0;
- centre expansion, which is layout-shaping and gated by the crowded-centre fixtures (Prague,
  Toronto, Berlin, Helsinki), judged on all fixtures, never tuned to one.

## Open questions

- How far the curved style can go with the current layout engines, or whether it needs its own
  layout.
- Whether house-style sheets live in InqWire, or in a separate repository of sheets.
- Which selectors are worth having beyond kind, class, id and a few relations (`line > station`,
  `group station`).

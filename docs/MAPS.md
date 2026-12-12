# The map language

A map is a TOML file: stations with geographic positions, lines over
them, ferries, hubs, water with named features, styles and assertions.
`inqwire render map.toml` lays it out schematically and writes SVG;
`inqwire check map.toml` reports problems and failed assertions (exit 1
on errors). In Go, `maplang.Read` gives a `scene.Scene` plus
`metro.Options`, `maplang.Write` gives the file back, and `maplang.Draw`
runs read, layout, labels and checks.

Positions are `[longitude, latitude]` in degrees (WGS84), the order of
GeoJSON and GTFS. Lengths on the page are in points (1/72 inch).

## Sections

Every table is `[SECTION.ID]`. IDs are what other tables and assertions
refer to; names are what the map shows. Tables are read in file order,
which is also the drawing and legend order. An unknown section or key
is an error that names it (`station.cacilhas.colur: unknown key`).

### `[map]`

| Key | Default | |
|---|---|---|
| `title` | none | the SVG's title |
| `width`, `height` | 800, 600 | the canvas; labels and stations past it are errors |
| `margin` | 24 | kept free around the stations |
| `layout` | `"schematic"` | `"schematic"` (lines at multiples of 45°) or `"geographic"` (projected, straight from stop to stop); `rules = "tfl"` is the same as schematic |
| `projection` | `"equirect"` | the only one: x = longitude × cos(mean latitude) |
| `grid` | chosen | the schematic grid in points: by default half the shorter quartile of link lengths, at least 2.2 × the font size |
| `simplify` | grid / 3 | coastline tolerance in points |
| `expand` | none | an enlarged centre: `{ centre = STATION, factor = 2, radius = 3 }` or `{ at = [lon, lat], … }`; radius in **kilometres** |
| `font` | size 9 | `{ family = "…", size = 9 }` for every label |
| `legend` | shown | `false`, a title string, or `{ title, corner = "se"\|"sw"\|"ne"\|"nw", show }` |
| `assert` | none | assertions about the whole map (see below) |

Within `radius` of the centre distances grow by `factor`; beyond it
everything moves out by the same amount, so directions from the centre
and the order of stations are kept (as on the London Underground map).

### `[style.NAME]`

Named styles. A line takes the style named after its mode, then its
`class`; an area the style named after its kind, then its `class`.
Built in (a table of the same name replaces one): `station`,
`interchange` (bold names; stations on two lines or more and hub
members get it), `hub`, `rail`, `metro`, `tram`, `bus`, `ferry`
(dashed), `water`, `land`, `park`.

Drawing keys, also allowed on stations, lines, hubs and areas:
`colour` (or `color`, `stroke`), `fill`, `width`, `dash` (`[12, 8]` or
`"12 8"`), `text_colour`, `text_size`, `bold`, `italic`. A style may add
`legend = "text"`: it is listed in the legend when something uses it.

### `[station.ID]`

| Key | |
|---|---|
| `name` | the name shown; default the ID (none for a hub member, whose hub has the name) |
| `at` | `[lon, lat]`; without it the station goes between its neighbours on a line, evenly by stop count |
| `pos` | `[x, y]` on the page: pinned there (a pinned hub member holds its hub's capsule in place) |
| `pin` | `true`: keep the projected position (no schematic move) |
| `modes` | kinds of service not drawn as lines (`["ferry", "bus"]`); `only` counts them |
| `label` | `false`, or `{ prefer = ["e", "se"], sublabel = "…", offset = [dx, dy] }` |
| `class`, drawing keys | |
| `assert` | assertions where this station is the first argument may leave it out: `only:mts,ferry` |

`prefer` is the order of sides to try (`n`, `ne`, `e`, … or `north-east`).
`sublabel` is a second line. `offset` is a hint, never a pin.

### `[line.ID]` and `[ferry.ID]`

| Key | |
|---|---|
| `stations` (or `route`, `stops`) | the stops in order: station IDs, or names (a name with no table makes a station, reported as `station_undefined`) |
| `name` (or `label`) | the legend text; default the ID; `legend = false` keeps it out |
| `mode` | `rail` (default), `metro`, `tram`, `bus`, …; a ferry's is `ferry` |
| `class` (or `style`) | named styles |
| drawing keys | `colour`, `width`, `dash`, … |
| `assert` | assertions where this line is the first argument may leave it out: `not-via:Rossio` |

A ferry is drawn straight from stop to stop across the water and does
not take part in the schematic optimisation. Lines sharing stretches are
drawn side by side; stations widen to cover them.

### `[hub.ID]`

An interchange of separate stations (a rail station and a tram stop
named alike), drawn as a capsule joining them, with one name.

| Key | |
|---|---|
| `stations` (or `nodes`) | the member stations, by ID |
| `name`, `sublabel` | the hub's name and a second line |
| `label` | `false` or `{ prefer, offset }` |
| `capsule` | `"horizontal"`, `"vertical"` or `"auto"` (across the lines) |
| `class`, drawing keys, `assert` | `connects` alone means this hub |

### `[water.ID]` and `[area.ID]`

| Key | |
|---|---|
| `ring` | one closed ring of `[lon, lat]` |
| `rings` | several (even–odd: islands are holes) |
| `name` | shown inside the area, or near `at` |
| `at` | where the name belongs |
| `kind` | `[area]` only: `land` (default), `park`, … |
| `label`, `class`, drawing keys | |

A named feature is `[water.ID.feature.FID]` (or under an area): `name`,
`at`, optionally `kind` (`land` for a peninsula on the shore) and a ring
of its own. A water feature's name goes on the water, a land feature's
off it.

Coastlines are moved with the stations near them, then simplified
(Douglas–Peucker within `simplify`) and drawn at multiples of 45° in a
schematic map. Bays and peninsulas wider than the tolerance survive.

## Assertions

Written in `assert` lists, run on every check. Nodes are found by ID,
then by name; a hub's ID or name stands for all its stations. Lines are
found by ID; an edge ID (`fertagus.4`, the fourth link of a line) works
where a line does.

| Assertion | Holds when |
|---|---|
| `exists:NODE` | the station exists |
| `on:LINE:NODE` | it is a stop of the line, and the drawn line reaches it |
| `not-via:LINE:NODE` | the line neither stops at it nor is drawn through it |
| `not-via:NODE` | no line is drawn through it without stopping |
| `terminus:LINE:NODE` | it is the first or last stop, the drawn line ends there, and its name sits near it |
| `only:NODE:A,B` | every line stopping there, and every mode it declares, is one of A, B (a line matches by ID, mode or class) |
| `connects:GROUP` | a hub's capsule holds its stations and no other |
| `water:NAME` | a water area or feature of that name is drawn on the canvas, its place still on the water, its name placed on the water |
| `area:NAME` | the same for any kind; a land feature's name off the water |
| `legend` | the legend is shown, inside the canvas, covers no station, and lists every drawn line (so a line with `legend = false` fails it) |
| `legend:LINE` | it lists that line |

Besides assertions, every check reports labels that overlap, are
clipped, float away from their station, cover a station or have a line
through them, and labels the solver could not place, by name
(`inqwire codes` lists the codes).

## A complete example

```toml
[map]
title = "Harbour"
width = 480
height = 360
margin = 20
grid = 24
simplify = 6
expand = { at = [4.0, 52.0], factor = 2, radius = 2 }
font = { family = "Jost, sans-serif", size = 8 }
legend = { title = "Lines", corner = "nw" }
assert = [
  "legend:red", "water:Harbour", "water:North Basin",
  "area:Long Spit", "exists:Ferry Pier",
]

[style.night]
colour = "#334"
dash = [1, 2]
legend = "Night service"

[station.central]
at = [4.0, 52.0]
modes = ["bus"]
assert = ["only:red,blue,bus"]

[station.market]
name = "Market"
at = [4.03, 52.01]
label = { prefer = ["ne", "e"], sublabel = "covered" }

[station.docks]
name = "Docks"
at = [4.05, 51.99]
pin = true

[station.hill]
name = "Hill"
at = [3.96, 52.03]

[station.depot]
name = "Depot"
pos = [440, 320]

[station.pier]
name = "Ferry Pier"
at = [4.04, 51.975]
label = { offset = [0, 8] }

[station.far-side]
name = "Far Side"
at = [4.06, 51.95]

[station.tram-central]
at = [4.002, 52.001]

[line.red]
name = "Red line"
colour = "#d22"
stations = ["hill", "central", "market", "docks"]
assert = ["terminus:Docks", "not-via:Ferry Pier"]

[line.blue]
name = "Blue line"
colour = "#25c"
width = 3
stations = ["central", "docks", "depot"]

[line.tram]
name = "Tram"
mode = "tram"
colour = "#2a4"
stations = ["tram-central", "Halfway", "market"]

[line.owl]
legend = false
class = "night"
stations = ["hill", "market"]

[ferry.harbour]
name = "Ferry"
stations = ["pier", "far-side"]

[hub.central]
name = "Central"
sublabel = "change here"
label = { prefer = ["s"] }
capsule = "vertical"
stations = ["central", "tram-central"]
assert = ["connects"]

[water.harbour]
name = "Harbour"
at = [4.03, 51.96]
ring = [
  [3.9, 51.98], [4.02, 51.985], [4.08, 51.97], [4.1, 51.9], [3.9, 51.9],
]

[water.harbour.feature.north-basin]
name = "North Basin"
at = [4.0, 51.975]

[water.harbour.feature.spit]
kind = "land"
name = "Long Spit"
at = [4.07, 51.985]

[area.park]
kind = "park"
name = "Hill Park"
rings = [
  [
    [3.95, 52.04], [3.98, 52.04], [3.98, 52.02], [3.95, 52.02],
  ],
  [
    [3.96, 52.035], [3.97, 52.035], [3.97, 52.025],
  ],
]
```

## Differences from the first sketch

The language started from a sketch (docs/phase2/map-language-proposal.md).
Where it differs:

- Keys are separated by newlines or commas inside `{ }`, never `;`.
- `expand.radius` is in kilometres (the sketch's 165 was in pixels).
- Lines name stations by ID or by name; a name with no table is a
  warning, not silence.
- A water body is a closed `ring`; the sketch's open `coastline` (one
  shore) is not read: close it along the other shore.
- `feature` is a table per feature (`[water.tagus.feature.mar-da-palha]`
  with `name` and `at`), not a list of IDs.
- `hub.stations` lists stations, not lines; `capsule` takes
  `"horizontal"`, `"vertical"` or `"auto"`.
- A ferry's `style = "trial"` names a `[style.trial]` table, which may
  carry the legend text.
- Line-scoped assertions leave out the line: `not-via:Rossio` inside
  `[line.fertagus]` is `not-via:fertagus:Rossio`.

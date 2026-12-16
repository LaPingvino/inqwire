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
| `title` | none | the map's title: the SVG's title, and drawn at the top of the legend box |
| `subtitle` | none | a second line under the drawn title (drawn with `legend = false` too, in a title block of its own) |
| `notes` | none | footnotes: a list of lines drawn small at the foot of the legend box (or of the title block) |
| `show_title` | true | `false` keeps title and subtitle off the drawing (the SVG's title stays) |
| `width`, `height` | 800, 600 | the canvas; labels and stations past it are errors |
| `margin` | 24 | kept free around the stations |
| `style` | none | the style sheet the map is drawn in: a shipped sheet (`"schematic"`, `"pocket-guide"`, …) or a sheet file next to the map (`"guide.toml"`); see docs/STYLES.md. The map's own `[style.X]` tables and keys win over it; a host's sheet replaces it |
| `layout` | `"schematic"` | `"schematic"` (lines at multiples of 45°, or the style sheet's `angles`), `"octilinear"`, `"orthogonal"` (horizontal and vertical), `"hexalinear"` (horizontal and at 60°) or `"geographic"` (projected, straight from stop to stop); `rules = "tfl"` is the same as schematic |
| `projection` | `"equirect"` | x = longitude × cos(mean latitude); `"plane"`: positions are plane coordinates (x east, y north, any unit), for floor plans and diagrams |
| `attribution` | none | a credits line drawn small at the foot of the canvas (each `[areas]` source adds its own) |
| `grid` | chosen | the schematic grid in points: by default half the shorter quartile of link lengths, at least 2.2 × the font size |
| `simplify` | grid / 3 | coastline tolerance in points |
| `size` | none | the size the map is drawn for: `"pocket"`, `"page"` or `"poster"`, `[width, height]` in points, or `{ class = "pocket", width = 300, height = 220 }`; see "Size and fitting" below. A host's target overrides it |
| `give` | `["minor-labels", "detail", "spacing", "type"]` | what gives way, in order, when the map does not fit its size; `[]` for nothing |
| `min-type` | the class's | the smallest type, in points, fitting may shrink to: a hard floor |
| `expand` | none | an enlarged centre: `{ centre = STATION, factor = 2, radius = 3 }` or `{ at = [lon, lat], … }`; radius in **kilometres**; `outer = 0.6` draws everything beyond the radius at 60 % (shorter arms); `grow = false` keeps the factor exactly (see below); `false`: no enlargement, not even the automatic one |
| `casing` | none | `"auto"`: every line too light to see on white (contrast under 1.8:1, such as an official yellow) gets a dark grey outline; or a colour for that outline |
| `columns` | 2 | how many boxes without `pos` go side by side (see `[box.ID]`) |
| `font` | size 9 | `{ family = "…", size = 9 }` for every label; see "Fonts" below |
| `legend` | shown | `false`, a title string, or `{ title, corner = "se"\|"sw"\|"ne"\|"nw", show }` |
| `assert` | none | assertions about the whole map (see below) |

Fonts: labels are measured with the real widths of Jost, Arial /
Helvetica (Liberation Sans), DejaVu Sans and Noto Sans. A renderer
draws a label in the first family of the list it has, and SVG cannot
force one (librsvg ignores `@font-face`), so a family list measures as
the widest font it may resolve to: `"Jost, sans-serif"` as wide as Jost
or any usual sans-serif, which leaves room on a machine without Jost;
`"Jost"` alone measures Jost exactly and trusts the renderer to have it.
A family InqWire has no widths for counts as a generic one.

Within `radius` of the centre distances grow by `factor`; beyond it
everything moves out by the same amount (times `outer`), so directions
from the centre and the order of stations are kept (as on the London
Underground map).

**The centre grows when it is too crowded.** A map that enlarges its
centre and draws with problems is also drawn with the factor 1.25, 1.5
and 1.8 times as large; the drawing with the fewest problems is kept
(an error counts as ten warnings, notes not at all), the smaller factor
on a tie, so a map that draws cleanly is drawn as written. The note
`expand_grown` gives the factor used; `grow = false` keeps the written
one.

**A crowded centre is found by itself.** A schematic map with no
`expand` whose stations crowd round one place (at least a fifth of them
within an eighth of the map's extent, three times as dense as the
average) is also drawn with that place enlarged 1.6, 2.2 and 3 times;
the drawing with the fewest problems is kept, the plain map on a tie.
The note `expand_auto` says where and how much; `expand = false` keeps
the map plain.

### Size and fitting

A map drawn for a size (`size`, or a host's target) is laid out at that
size: the canvas becomes the target box (a height left out keeps the
written proportions), labels take the size class's type size (pocket
7 pt, page 8.5 pt, poster 14 pt) and lines, stations and every other
text keep their proportion to it. Then it is **fitted**, in one pass: it
is drawn with nothing given up, and while a name finds no place things
give way in the order `give` names, stopping as soon as every name has a
place:

| Step | What gives |
|---|---|
| `minor-labels` | names that are not major may be left out where they find no room, minor ones first |
| `detail` | the names of stops marked `importance = "minor"` go, all of them |
| `spacing` | the room kept round names and the margin shrink |
| `type` | the type shrinks half a point at a time, never below `min-type` (pocket 5.5 pt, page 6.5 pt, poster 10 pt by default) |

Every name left out is reported by name (`label_dropped`), and the note
`fit` always says how the map was fitted, success included: `pocket,
300 × 225 pt, scale 1, type 7 pt: nothing had to give`, or the steps
taken and every name left out. When even the floor leaves names without
a place, the warning `fit_floor` says how many. A map drawn with no size
is not fitted: no name is left out.

**Importance.** Every station's name has an importance: a terminus is
`key`, an interchange (three or more neighbours, two or more modes, or a
hub member) `major`, every other `normal`; `importance = "minor"` (or
any of the four) on a station says it. Major and key names are never
left out: when one has no room beside its station it may go further out
with a thin leader line, and only then is it an error.

The type sizes, floors and every threshold above are style properties
with defaults (docs/DESIGN.md, "Style properties").

**The legend** goes inside the canvas along its edge, where it covers no
station, hub, box or line: in `corner` when that is free, else at the
free place along the edge nearest to it (of the few best places, the
one that takes the fewest names' free places wins, so a station added
far away never moves it). A legend of six or more entries taller than
three tenths of the canvas goes into up to three columns, taking at most
six tenths of its width, or all of it when that frees stations it would
otherwise cover. Lines drawn alike (colour, width, dash, casing) share
one entry: "Tram 1, 2, 3". Named places of areas and the room stations' names need count
against a place too. Every check, asserted or not, reports a legend that
covers a station, hub or name (`legend_overlap`, an error) or a line
(`legend_over_line`).

### `[style.NAME]`

Named styles. A line takes the style named after its mode, then its
`class`; an area the style named after its kind, then its `class`.
Built in (a table of the same name replaces one): `station`,
`interchange` (bold names; stations on two lines or more and hub
members get it), `terminus` (the ends of lines: a larger, bolder circle
and a bold name), `hub`, `rail`, `metro`, `tram`, `bus`, `ferry`
(dashed), `water`, `land`, `park`.

Drawing keys, also allowed on stations, lines, hubs and areas:
`colour` (or `color`, `stroke`), `fill`, `width`, `dash` (`[12, 8]` or
`"12 8"`), `text_colour`, `text_size`, `bold`, `italic`, `casing` (a
colour outlining a line, `"none"` for none). A style may add
`legend = "text"`: it is listed in the legend when something uses it. A
line uses the style named after its mode and its classes even when the
line itself has `legend = false`, so twelve lines of one colour can share
one entry: `[style.rail]` with `legend = "CP lines"` and `legend = false`
on every line. The entry is drawn like the first such line when the
style sets no colour of its own.

### `[station.ID]`

| Key | |
|---|---|
| `name` | the name shown; default the ID (none for a hub member, whose hub has the name) |
| `at` | `[lon, lat]`; without it the station goes between its neighbours on a line, evenly by stop count |
| `pos` | `[x, y]` on the page: pinned there (a pinned hub member holds its hub's capsule in place) |
| `pin` | `true`: keep the projected position (no schematic move) |
| `modes` | kinds of service not drawn as lines (`["ferry", "bus"]`); `only` counts them |
| `label` | `false`, or `{ prefer = ["e", "se"], sublabel = "…", offset = [dx, dy] }` |
| `importance` | `"minor"`, `"normal"`, `"major"` or `"key"`: what may give way first when the map is fitted (see "Size and fitting"); default from the station's role |
| `class`, drawing keys | |
| `assert` | assertions where this station is the first argument may leave it out: `only:mts,ferry` |

`prefer` is the order of sides to try (`n`, `ne`, `e`, … or `north-east`).
`sublabel` is a second line, smaller and grey, set a little apart from
the name.

**Offsets.** `offset = [dx, dy]` puts the centre of the name that far
from the station's centre, in points, y down. It is honoured unless the
name would collide there: overlap another name, a station, a hub, the
legend or the canvas edge, or lie nearer another station than its own.
A line through it, water under it or a name close by do not move it (you
asked for that spot). When it is moved, the name is placed as if there
were no offset, and the note `label_offset_moved` says what blocked it
(`Alameda: placed away from its offset: there it would collide with
the room of node arroios (nearer to it than to its own)`).

A name goes at most 2.4 font sizes from its station, whatever its
height (a sublabel no longer sends it further out).

### `[line.ID]` and `[ferry.ID]`

| Key | |
|---|---|
| `stations` (or `route`, `stops`) | the stops in order: station IDs, or names (a name with no table makes a station, reported as `station_undefined`) |
| `name` (or `label`) | the legend text; default the ID; `legend = false` keeps it out |
| `context` | `"corridor"`, `"badge"` or `false`; see below |
| `mode` | `rail` (default), `metro`, `tram`, `bus`, …; a ferry's is `ferry` |
| `class` (or `style`) | named styles |
| drawing keys | `colour`, `width`, `dash`, … |
| `assert` | assertions where this line is the first argument may leave it out: `not-via:Rossio` |

A ferry is drawn straight from stop to stop across the water and does
not take part in the schematic optimisation.

A context line is one shown for orientation beside the network the map
is about, such as a main-line railway between two hubs of a light-metro
map. `context = "corridor"` draws it alongside the other lines that
join its stops, past their bundle, on the side its own straight way
lies, passing beside the stations it does not call at; it takes no part
in the schematic optimisation either. `context = "badge"` draws no line
but a badge in its colour on its stations' names (a hub member's on the
hub's). Unset, a line with two stops that other lines already join is
drawn as a corridor, when the way the other lines take between them is
at most 1.3 times the straight way (a triangle Lisboa–Évora–Faro of
three lines draws each side straight); `context = false` draws it as an
ordinary line. Lines sharing stretches are drawn side by side; stations
widen to cover them.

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

A hub is drawn as one station: the capsule, over the lines that meet in
it, without its members' own circles.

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
off it. A name with `at` is tried round that point first; when lines,
stations or other names take those places, it moves along its own
feature, up to four font sizes from the point (`label.AreaReachEm`),
before it would go off it, and a station's name that took its place is
asked to step aside if it has room elsewhere. A feature drawn narrower
than its name is high (a thin river) holds no straight name wholly on
it; its name is also offered places centred across the feature,
walking along it from `at` in steps of half the name's length, turned
to follow the feature where it bends (in steps of 5°, never steeper
than 60°: a river running north–south keeps a level name across it).
A turned place costs a little more than a straight one of the same
quality. `label-rule = "horizontal"` in a style sheet (style property
`label.along = 0`) keeps every name level; `labels:horizontal` fails
on a turned name. The text is turned as a whole, straight along the
stretch it lies on, not bent letter by letter round a curve.

Coastlines are moved with the stations near them, clipped to the
canvas and a margin (a whole estuary behind a town map is fine), then
simplified (Douglas–Peucker within `simplify`) and drawn at multiples
of 45° with rounded corners in a schematic map. Bays and peninsulas
wider than the tolerance survive, and no simplification moves the shore
across a station or a feature's place.

### Regions, groups and values: zone maps, floor plans, org charts

A region is an area that is part of a whole: a municipality of a metro area, a room of a floor, a
department of an organisation. Regions that share borders are drawn from one topology (every
shared border once, simplified once), can be gathered into groups drawn and named as one, and
can be coloured by a value with a generated scale in the legend. A map of regions needs no
stations.

`[areas.ID]` reads regions from a GeoJSON file next to the map:

| Key | Default | |
|---|---|---|
| `geojson` | | the file, in the map's folder (a host passes a lookup: `inqwire.Options.Lookup`, the command reads the spec's folder) |
| `id` | the feature's `id` | the property that gives each area its ID |
| `name` | `"name"` | the property that gives its name |
| `kind` | `"region"` | the areas' kind |
| `group-by` | none | a property: areas alike in it form a group of that name |
| `attribution` | none | the source's credits, drawn at the foot of the map |
| `class` | none | named styles for every area read |
| `clip` | true | `false` keeps the regions whole where they reach into the map's water (below) |

Every Polygon and MultiPolygon feature is one area; others are skipped. An inline `[area.ID]`
with `kind = "region"` is a region too, with `ring` or `rings` (on `projection = "plane"`, in
plane coordinates). A region or group takes:

| Key | |
|---|---|
| `value` | a number, or a range `[lo, hi]` (drawn striped in its ends' colours) |
| `in` | the group it belongs to (or list it in the group's `areas`) |
| `at` | where its name belongs; default the pole of inaccessibility (the point inside farthest from its border) |
| `clip` | `false` keeps a region whole where it reaches into the map's water |

`[group.ID]` gathers regions drawn as one outline, with one fill and one name:

| Key | |
|---|---|
| `areas` | the members, by ID or name |
| `prefix` | or every region whose ID begins with it |
| `name`, `value`, `at`, `class`, drawing keys | as a region's |

A region is in one group at most; a name that does not fit inside its region or group is drawn
on a leader from a point inside it.

**Land.** Administrative boundaries often run into water (a municipality's border down the
middle of an estuary). A region is drawn as its land part: its rings less the rings of the map's
`[water]` areas, cut when the map is read, before the topology, so neighbours cut alike and the
cut coast is one of the borders it draws. Groups, sectors, the place of the name and every
assertion take the land part. `clip = false` (on a source or a region) keeps the whole shape;
`maplang.Write` writes a cut region's land part with `clip = false`.

`[sector.ID]` splits an area (a region or a group) into named parts: each sector is the part of
the parent nearer its `at` than any other sector's (`in`, `at`, `name`, `value`). Sectors are
drawn dashed (the built-in style `sector`) over the parent.

`[scale]` says how values are painted:

| Key | Default | |
|---|---|---|
| `title` | none | the heading of the scale in the legend |
| `steps` | every value used, sorted | the values, in order |
| `labels` | the values | the legend's text per step |
| `colours` | the sheet's `scale-colours`, else a sequential ramp | a colour per step |
| `none`, `none-colour` | none, light grey | the legend's text and the fill for regions without a value |

`[connection.ID]` draws a labelled link between two places, such as the zones a ticket joins:
`from`, `to` (a region, group, sector or station, by ID or name), `label` (drawn on a pill sized
to its text, placed by the solver along the link), `via` (shaping points, below), `colour`,
`class`, `legend`. Only listed connections are drawn: neighbours are not connected by sharing a
border.

`[map] attribution` adds a credits line of the map's own; `projection = "plane"` reads every
position as plane coordinates (x east, y north, any unit), for floor plans and diagrams.

**Shaping points.** A line's or connection's stop list may hold `[lon, lat]` pairs between its
stations: the line is drawn through them, but they are not stations (no marker, no name, not in
the legend or the assertions). A schematic layout bends at them on its angles; a smooth line
flows through them. They replace label-less stations with `marker = "none"`.

Assertions for regions: `groups-complete`, `borders-source`, `area-labels`,
`sectors-tile:AREA` (see "Assertions").

### `[panel.ID]`: figures with panels and insets

A map with panels is a **figure**: its main drawing and smaller drawings of parts of it on one
sheet, in one style sheet, one size class and one type size. A panel is the map again,
restricted to what it shows, drawn in a box of its own.

| Key | Default | |
|---|---|---|
| `title` | none | the caption, drawn small and bold over the panel |
| `areas` | `[of]` | what it shows: areas, groups (their members) and sectors, by ID or name; with the sectors of whatever it shows, the water under it, the stations in its box and the connections between what it keeps |
| `extent` | the box of its areas | `[[west, south], [east, north]]`: the stations, water and areas it shows when it names no areas |
| `of` | none | the area or group it enlarges: an **inset**. The main map leaves that area's sectors to the panel (and the panel holds their `sectors-tile` assertion), and is linked to it |
| `place` | `"auto"` | `"auto"`: in the largest free part of the main drawing (no land, line, station or credits under it), nearest what it enlarges; the main drawing keeps its names and legend clear of it. Where no free part is large enough (an inset must enlarge at least 1.5 times) it goes beside: right of a wide figure, else below. `"right"`, `"left"`, `"above"`, `"below"`: beside the main drawing, stacked with the other panels on that side |
| `size` | 1/3 | a panel beside: its share of the figure's width (right, left) or height (above, below) |
| `link` | `"outline"` | an inset: a dashed outline round its area on the main map and a leader to the panel; `"none"` |
| `caption` | true | `false` draws no caption (the box is still reported, for a host's own) |
| `legend` | false | the panel's own legend |
| `assert` | none | the panel's own assertions; the map's `area-labels`, `borders-source` and `sectors-tile` on what it shows apply too |

The figure fills the map's size (or canvas). Panels beside take their share of it; the main
drawing is drawn in the rest, panels on its right or left as tall as it prints. Every drawing is
fitted on its own, then those whose type came out larger than the smallest are drawn again with
`fit.max-type` at it: the whole figure prints one type size, and `min-type` holds for all of it.
A panel's problems are reported with the main drawing's, their subjects prefixed `PANEL: `;
`panel_covers` warns when a panel drawn over the main drawing covers a station or a name.

```toml
[panel.lisboa]
title = "Lisboa"
of = "lisboa"            # an inset in the free sea, linked to Lisboa

[panel.arrabida]
title = "Arrábida sectors"
of = "arrabida"          # its sectors drawn here, not on the main map
place = "below"
size = 0.3
```

In Go, `scene.Scene.Figure` holds the panels (`scene.Panel`: its box and caption in the main
drawing's canvas points, its own scene); the SVG draws each panel in its box with its ids
prefixed `panel-ID-`. `inqwire.Result.Panels` gives each panel's box and caption in printed points
from the image's top-left corner (rescaled by `ScaleBy` and `ShrinkTo`).

### `[note.ID]`

Free text on the map, such as a fare-zone boundary: placed by the
solver near its place, like a feature's name.

| Key | |
|---|---|
| `text` | the text; `\n` breaks lines |
| `at` or `pos` | `[lon, lat]`, or `[x, y]` on the page |
| `label` | `{ prefer = [...] }` |
| `class`, drawing keys | the built-in style `note` is grey and a little smaller |

### `[box.ID]`

A heading and body text in a box, for diagrams such as coverage areas
or fare zones: no station dots.

| Key | |
|---|---|
| `title` | the heading |
| `text` | free body text, above the items |
| `items` | body lines naming what the box holds (`in:` finds them) |
| `pos`, `size` | `[x, y]` (top-left) and `[w, h]` on the page; without `size` the box fits its text |
| `row` | without `pos`: the row it goes in (1 up); boxes without a row fill the rows in file order, `columns` per row |
| `class`, drawing keys | the built-in style `box` is a pale fill; `text_size` is the heading's |
| `assert` | `in:ITEM` here means `in:ITEM:ID` |

Boxes without `pos` are flowed: each row centred, the rows centred on the
canvas, every box as wide as the widest text needs. A map may hold only
boxes (maplang/testdata/aml-boxes.toml).

## Checks of the source

Besides what the drawing shows, the source itself is checked, and each
message says how to fix it:

| Code | |
|---|---|
| `geo_swapped` | a station far from the rest that would lie among them with its two numbers swapped: positions are `[longitude, latitude]` |
| `station_far_out` | a station more than eight times the stations' median distance from their middle, and over 5 km (a digit off, or another place of the same name) |
| `ring_degenerate` (error) | a ring of fewer than three distinct points, or all on one line |
| `ring_self_touch` | a point of a ring on one of its own edges: the ring comes back along itself (a slab, or a sliver) |
| `ring_self_cross` | two edges of a ring cross |
| `ring_covers_stations` | a water ring holding most of the stations: closed along the wrong shore |

A position off the globe is an error when reading, which says when the
swapped numbers would be on it. Colours may be any CSS colour name as
well as `#rgb` or `#rrggbb`; the contrast check knows them all.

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
| `in:THING:PLACE` | THING (an item of a box, a station, a hub or a note) lies in PLACE (a box, by ID or title, or an area, by ID or name): listed in the box, or drawn inside it or inside the area's rings |
| `legend` | the legend is shown, inside the canvas, covers no station, and lists every drawn line except those with `legend = false` |
| `legend:LINE` | it lists that line |
| `groups-complete` | every region is in exactly one group, and every group has members |
| `borders-source` | every border drawn (a region's or a group's) runs along the source's borders, simplified once; no border between two members of a group is drawn as the group's |
| `area-labels` | every region's, group's and sector's name is inside it (its centre and four fifths of it), or on a leader from a point inside it |
| `sectors-tile:AREA` | the sectors of the area cover it, with no gap and no overlap |

A style sheet adds its own assertions (`[style.asserts]`): `angles-in:SET[:not=A,B]`,
`labels:horizontal`, `markers:CLASS=MARKER`, `min-type:SIZE`, `label-distance:LENGTH` and
`legend-clear` (and may use the centre assertions below), which a map may also write in its `assert` list; docs/STYLES.md says what each
holds.

**The crowded centre** has assertions of its own, for a map or a sheet that wants its centre to
read at least so well. The centre is the enlarged centre's circle (`expand`'s, or the one the
automatic enlargement found) widened by the style property `centre.reach` (1.5: the stations
just outside the enlargement crowd against it too), else the densest core of the stations; its
names are those of its stations and hubs.

| Assertion | Holds when |
|---|---|
| `centre-gap:LENGTH` | no centre name lies nearer another name than LENGTH (points, or em of the smaller type; an overlap is 0) |
| `centre-overlaps:N` | at most N centre names overlap another name |
| `centre-far:N` | at most N centre names lie further from their station than `label_far` allows |
| `centre-through:N` | at most N centre names have a line through them |
| `centre-spacing:LENGTH` | no two named centre stations (not of one hub) lie nearer each other than LENGTH (points or em) |

`check.CentreOf` gives the numbers themselves, and `go run ./internal/sheet` prints them for every
drawing. `go run ./internal/handmeasure -map MAP.toml HAND.svg` measures a hand-drawn SVG of the
same map the same way (station marks and names matched by name, boxes by InqWire's measurer), so
a hand map can be a target in numbers: `maplang/testdata/maps/centre-targets.txt` keeps such
targets, checked by `TestCentreTargets`.

An `only` name that is no line ID, mode or class but looks like some
lines (a network name, `mts` for lines `mts1`…`mts3`) is reported as
invalid with their mode suggested: `did you mean only:cacilhas:tram,ferry?`.

Besides assertions, every check reports labels that overlap, are
clipped, float away from their station, cover a station or have a line
through them, labels nearer each other than half a font size
(`label_gap`), names nearer another station than their own
(`label_ambiguous`), and labels the solver could not place, by name; a
legend over a station, name or line (`legend_overlap`,
`legend_over_line`); light lines without casing (`line_low_contrast`,
a note); and the
map's shape: a line turning back on itself at a stop (`line_loops_back`),
a junction the lines reach only by turning back from their trunk
(`junction_off_trunk`), a link drawn 1.5 times as long as the straight
way between its stops (`line_detour`), a station on land drawn in the
water (`water_over_station`), a stop the layout moved because a line
doubled back there in the given positions (`position_untangled`: the
positions or the stop order may be wrong), and, as notes, a land
station's name mostly on the water (`water_over_label`) and a feature's
name mostly off its feature that no `area:` or `water:` assertion asks
about (`area_label_off`). `inqwire codes` lists every code.

**Why a name is where it is.** When a name is not where it would be
alone on the map (its preferred side, on its own feature, by its
point), the problems about its place say what is in the way there: a
failed `area:`, `water:` or `terminus:` assertion, `label_far`,
`water_over_label` and `area_label_off` end with "its preferred place is taken by label Seixal,
edge ferry-seixal.1" (labels first, then lines, stations, hubs, the
legend, the canvas edge; four at most, and how many more), and
`label_offset_moved` names them too. A feature's name off its feature
with nothing in its way says that no place on it within reach has room
for the whole name. Move or shorten what is named, or
give the name a `prefer` or an `at` where it has room.

**A line through a name** (`edge_through_label`) means its centre line
crosses the letters: the name's box less the space above the capitals
and, for one line of text without descenders, the space under the
baseline. A line that only passes through that empty space is fine; one
whose centre misses the letters but whose stroke touches them is the
note `edge_touches_label`. The solver weighs the same measure, so what
it accepts is what the check reports. The box is measured for the
widest font the family may resolve to: in a narrower font the letters
have room to spare, and a line can look clear of a name it crosses.

## A complete example

```toml
[map]
title = "Harbour"
subtitle = "Lines and ferries"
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
context = "corridor"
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

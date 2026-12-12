# Proposal: declarative mapping/graphic language for InQuire

Pain tonight (make_maps_geo.py, ~350 lines imperative Python): hand-placed
labels (dx/dy per station), manual overlap hunting, water polygons traced
point by point, centre-expansion distortion breaking label placement,
no tests until we bolted on test_guide.py. A small declarative language
compiled to SVG (then embedded by InQuire) would fix the class.

## Sketch
```toml
[map]
projection = "equirect"        # lon/lat, x scaled cos(lat)
expand = { centre = "Lisboa", factor = 2.1, radius = 165 }  # TfL centre
rules = "tfl"                  # 45° bends, relative positions, river shape

[water.tagus]
coastline = [[-9.47,38.688], [-9.205,38.688], [-9.133,38.702], ...] # north shore
# south shore with named features the solver must keep legible:
feature = ["mar-da-palha", "baia-do-seixal", "barreiro-peninsula", "rio-coina"]

[line.fertagus]
colour = "#8E0045"; dash = "12 8"
stations = ["Roma-Areeiro", "Entrecampos", "Sete Rios", "Campolide",
            "Pragal", "Corroios", ..., "Setúbal"]
assert = ["not-via:Rossio", "not-via:Cais do Sodré"]   # Joop's catch, as code

[station.cacilhas]
at = [-9.148, 38.687]; modes = ["ferry", "mts"]       # NOT fertagus
label = { prefer = ["E", "SE"], sublabel = "ferry · MTS only" }

[hub.pragal]
capsule = "horizontal"; nodes = ["fertagus", "mts"]; sublabel = "Fertagus · MTS · CMet"

[ferry.alges]
route = ["Porto Brandão", "Trafaria", "Algés"]; style = "trial"
label = "Algés boat: weekday trial"
```

## Solver + tests (the point)
- Label placement: candidate positions per station (8 compass points,
  prefer list), scored on overlap with labels/lines/water, distance to
  station, consistency of offset; simulated annealing / greedy + local
  search. Hand dx/dy becomes hints, not truth.
- Constraints as assertions, run in CI: station on its line, terminus
  anchored, label within N px of station, no label overlap/clipping,
  line not via forbidden stations, hub capsule connects its nodes,
  water features present and named, legend complete.
- Same engine for diagrams (AML/AMP boxes, corridor charts): boxes,
  arrows, pills as first-class nodes with the same overlap solver.
- InQuire integration: ```map fenced block in .dj → SVG at render;
  `inquire check` reports solver warnings (unplaceable label, assertion
  failed) with station names, not pixel soup.
- Data in: GTFS stops/shapes or lat/lon table; geography simplified but
  recognisable (TfL rules), never over-straightened.

# The set: real maps

Maps written by people using InqWire for real work, kept as they wrote
them. A change to a layout or labelling rule must improve or keep this
set as a whole, never one map at the cost of others: `problems.txt`
holds what each map draws with (the set test, `go test ./maplang`), and
`go run ./internal/sheet -o DIR` draws them all side by side at pocket
size.

## Muĉjo's transit guide (Portugal)

`aml`, `amp`, `cp`, `cp-porto`, `interurban`, `lisbon-metro`,
`lisbon-suburban`, `mts` and `porto` are the nine maps of a transit
guide to Portugal, redrawn in InqWire v0.1.0 by Muĉjo, who shared them
for InqWire's tests (2026-12-12). They are his specs verbatim, comments
included. Coordinates are real (WGS84, `[lon, lat]`), except in `aml`
and `amp`, coverage diagrams whose coordinates are diagram units: the
language had no diagram construct then (see `aml-boxes.toml` in
maplang/testdata for the same diagram with boxes).

He adopted `cp`, `interurban`, `lisbon-metro`, `mts` and `porto`, and
kept hand-drawn maps for `lisbon-suburban`, `cp-porto`, `aml` and
`amp`; docs/DESIGN.md ("The guide round") says why and what changed.

`lisbon-suburban-ferries` is his `lisbon-suburban` again, as he
completed it in his redesign of the CP Lisboa map (2026-12-12), shared
by Muĉjo for InqWire's tests: the Seixal and Montijo ferries added, and
the Barreiro peninsula's point moved south, because with the ferries
its name had gone onto the water (docs/DESIGN.md, "Stable under
additions").

## Other networks

Added so the rules are not tuned to one country's maps; written on a
first try as a guide author would, then left alone.

`prague-metro` and `toronto-streetcar`: sources and licences are in each
file's header.

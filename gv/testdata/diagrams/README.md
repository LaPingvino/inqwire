# The diagram set: real DOT diagrams

Diagrams of different kinds and sizes, written from real structures so
that the DOT path is judged on more than one synthetic flow chart. Each
file's header says where its structure comes from. `problems.txt` holds
what each draws with (`go test ./gv`), and `go run ./internal/sheet`
draws them beside the maps.

| File | Kind | Size |
|---|---|---|
| `tcp-states.dot` | state machine with labelled transitions | 12 states |
| `un-system.dot` | organisation chart in clusters | 40 boxes |
| `inqwire-packages.dot` | architecture diagram in layers | 13 packages |
| `go-timeline.dot` | timeline, one rank per year | 16 boxes |
| `go-nethttp.dot` | dense dependency graph (DAG) | ~40 packages, ~190 imports |
| `arch-git-deps.dot` | package dependency tree with shared leaves | ~70 packages, ~190 edges |
| `go-types.dot` | dense dependency graph with a deep chain of ranks | 38 packages, 180 imports |
| `cmd-go.dot` | a large program's own package graph, deep paths | 47 packages, 246 imports |

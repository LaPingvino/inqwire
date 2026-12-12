// Package inqwire is a diagram and map library: one format-neutral
// scene model (package scene), a shared label solver (label), geometric
// checks and source assertions (check), deterministic SVG with real text
// (svg), DOT out (dot) and DOT in plus Graphviz layout (gv, the only
// package that carries Graphviz). Text sizes come through text.Measurer,
// so a caller with real fonts gets label boxes that match its page.
//
// The usual pipeline for DOT source is gv.Draw followed by svg.Render;
// the command inqwire wraps it. See README.md and docs/DESIGN.md.
package inqwire

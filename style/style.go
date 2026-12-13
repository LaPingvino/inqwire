// Package style reads style sheets and applies them to a scene: a spec
// says what a drawing is, a sheet how it looks (docs/STYLES.md).
//
// A sheet is TOML: a [style] table (name, extends, fit, asserts) and
// rules, each a selector and properties. Selectors name an element type
// (drawing, node, edge, line, group, area, legend), classes and an id:
// "node", "station", "station.interchange", "line.ferry", "#rossio",
// "*". A word that is no type is a class, so a map's kinds (station,
// hub, ferry, water) are classes of the diagram's elements. The cascade
// is CSS's: the more specific rule wins (ids, then classes, then the
// type), then the later; a sheet it extends comes first.
//
// Precedence: built-in defaults, then the sheet, then the source's own
// hints (its styles, a station's colour), then the host (knobs it
// sets). A sheet sets only what the source leaves unset.
//
// Every property is layout-shaping or paint (Props). Apply in the
// Layout phase writes only layout-shaping properties; the Paint phase,
// run once every position is fixed, adds the paint. A paint property
// can therefore never move anything, and the paint test holds that for
// every fixture.
package style

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/LaPingvino/inqwire/scene"
)

// Sheet is a parsed style sheet, its extends chain resolved.
type Sheet struct {
	Name    string
	Extends string
	// Rules are every rule of the chain, the extended sheets' first,
	// each sheet's in file order.
	Rules []Rule
	// Fit are the sheet's fitting defaults ([style.fit]).
	Fit Fit
	// Asserts are the style assertions ([style.asserts] all), the
	// extended sheets' first: checked after layout like a source's.
	Asserts []string
}

// Fit is a sheet's [style.fit]: the fitting vocabulary shared with
// InQuire (docs/STYLES.md, "Fitting").
type Fit struct {
	// Fit is how a drawing takes its frame: "frame" (fill the given
	// box), "width" (the width binds, any height), "content" (the size
	// it needs; the frame only says the size class); "" the host's.
	Fit string
	// Shrink is the least share of its size class's type the type may
	// shrink to (0.7 for "70%"); 0 no limit beyond min-type.
	Shrink float64
	// Grow is the most a drawing may grow past its own size (fit.grow).
	Grow float64
	// MinType, MaxType are type limits in points: min-type a hard floor.
	MinType, MaxType float64
	// Aspect is "keep" (the drawing keeps its proportions in a frame;
	// no reflow) or "free" (it may take the frame's and reflow); "" the
	// default (free).
	Aspect string
	// Reflow, when set, says whether a diagram may be laid out again
	// for its frame.
	Reflow *bool
	// Give is the order things give way in; nil the default, empty
	// nothing.
	Give []scene.GiveStep
}

// Rule is one selector and the properties it sets.
type Rule struct {
	Selector Selector
	Props    map[string]Value
	order    int // the rule's place in the whole chain
}

// Selector is a parsed selector: an element type ("" any), classes
// (all must be present) and an id ("" any).
type Selector struct {
	Source  string
	Type    string
	Classes []string
	ID      string
}

// Value is a property's parsed value.
type Value struct {
	Str     string
	Num     float64
	Em      bool // a length in em of the ordinary type
	Bool    bool
	List    []string
	Lengths []Length
}

// Length is a length: points, or em of the ordinary type.
type Length struct {
	V  float64
	Em bool
}

//go:embed sheets/*.toml
var shipped embed.FS

// Names lists the shipped sheets.
func Names() []string {
	es, _ := fs.ReadDir(shipped, "sheets")
	var out []string
	for _, e := range es {
		out = append(out, strings.TrimSuffix(e.Name(), ".toml"))
	}
	sort.Strings(out)
	return out
}

// Source is a shipped sheet's TOML.
func Source(name string) ([]byte, bool) {
	b, err := shipped.ReadFile("sheets/" + name + ".toml")
	return b, err == nil
}

// Lookup finds a sheet that is not shipped: a name ending in .toml, as
// a source's [map] style or a sheet's extends gives it. A host passes
// one over its own files (FSLookup); nil finds shipped sheets only.
type Lookup func(name string) ([]byte, error)

// FSLookup looks sheets up in fsys (os.DirFS(dir) for the folder of
// the document that names them).
func FSLookup(fsys fs.FS) Lookup {
	return func(name string) ([]byte, error) { return fs.ReadFile(fsys, path.Clean(name)) }
}

// ErrUnknown is returned for a sheet name that is neither shipped nor
// found by the lookup.
var ErrUnknown = errors.New("unknown style sheet")

// Resolve finds a sheet by name: a shipped sheet's name, or through
// lookup a file (a name ending in .toml).
func Resolve(name string, lookup Lookup) (*Sheet, error) {
	return resolve(name, lookup, nil)
}

func resolve(name string, lookup Lookup, seen []string) (*Sheet, error) {
	for _, s := range seen {
		if s == name {
			return nil, fmt.Errorf("style %q: extends itself (%s)", name, strings.Join(append(seen, name), " → "))
		}
	}
	var src []byte
	if b, ok := Source(name); ok && !strings.HasSuffix(name, ".toml") {
		src = b
	} else if lookup != nil && strings.HasSuffix(name, ".toml") {
		b, err := lookup(name)
		if err != nil {
			return nil, fmt.Errorf("style %q: %w", name, err)
		}
		src = b
	} else {
		return nil, fmt.Errorf("%w %q (shipped: %s; a sheet file is a name ending in .toml, found by the host)", ErrUnknown, name, strings.Join(Names(), ", "))
	}
	return parse(src, name, lookup, append(seen, name))
}

// Parse reads a sheet; its extends are resolved by Resolve (shipped
// names, or files through lookup).
func Parse(src []byte, lookup Lookup) (*Sheet, error) {
	return parse(src, "", lookup, nil)
}

// Error is a sheet error with its place ("rule.station.colour").
type Error struct {
	Sheet, Where, Msg string
}

func (e *Error) Error() string {
	if e.Sheet != "" {
		return fmt.Sprintf("style %s: %s: %s", e.Sheet, e.Where, e.Msg)
	}
	return fmt.Sprintf("style: %s: %s", e.Where, e.Msg)
}

func parse(src []byte, file string, lookup Lookup, seen []string) (*Sheet, error) {
	var raw map[string]any
	md, err := toml.NewDecoder(bytes.NewReader(src)).Decode(&raw)
	if err != nil {
		return nil, fmt.Errorf("style %s: %w", file, err)
	}
	bad := func(where, format string, a ...any) error {
		return &Error{file, where, fmt.Sprintf(format, a...)}
	}
	sh := &Sheet{}
	head, _ := raw["style"].(map[string]any)
	for k := range raw {
		if k != "style" && k != "rule" {
			return nil, bad(k, "unknown table (a sheet has [style] and [rule.SELECTOR])")
		}
	}
	for k, v := range head {
		switch k {
		case "name":
			sh.Name, _ = v.(string)
		case "extends":
			sh.Extends, _ = v.(string)
		case "fit", "asserts", "description":
		default:
			return nil, bad("style."+k, "unknown key (name, extends, description, fit, asserts)")
		}
		_ = v
	}
	if file == "" {
		file = sh.Name
	}
	if sh.Extends != "" {
		base, err := resolve(sh.Extends, lookup, seen)
		if err != nil {
			return nil, err
		}
		sh.Rules = append(sh.Rules, base.Rules...)
		sh.Fit = base.Fit
		sh.Asserts = append(sh.Asserts, base.Asserts...)
	}
	if f, ok := head["fit"]; ok {
		ft, ok := f.(map[string]any)
		if !ok {
			return nil, bad("style.fit", "wants a table")
		}
		if err := parseFit(&sh.Fit, ft, file); err != nil {
			return nil, err
		}
	}
	if a, ok := head["asserts"]; ok {
		at, ok := a.(map[string]any)
		if !ok {
			return nil, bad("style.asserts", "wants a table: all = [\"…\"]")
		}
		for k, v := range at {
			if k != "all" {
				return nil, bad("style.asserts."+k, "unknown key (all)")
			}
			xs, ok := strList(v)
			if !ok {
				return nil, bad("style.asserts.all", "wants a list of assertions")
			}
			sh.Asserts = append(sh.Asserts, xs...)
		}
	}
	rules, _ := raw["rule"].(map[string]any)
	if _, ok := raw["rule"]; ok && rules == nil {
		return nil, bad("rule", "wants tables: [rule.SELECTOR]")
	}
	// Rules in file order, from the TOML's own key order.
	var order []string
	seenSel := map[string]bool{}
	for _, k := range md.Keys() {
		if len(k) == 2 && k[0] == "rule" && !seenSel[k[1]] {
			seenSel[k[1]] = true
			order = append(order, k[1])
		}
	}
	base := len(sh.Rules)
	for i, selSrc := range order {
		body, ok := rules[selSrc].(map[string]any)
		if !ok {
			return nil, bad("rule."+selSrc, "wants a table of properties")
		}
		sel, err := ParseSelector(selSrc)
		if err != nil {
			return nil, bad("rule."+selSrc, "%v", err)
		}
		r := Rule{Selector: sel, Props: map[string]Value{}, order: base + i}
		body = flatten(body)
		keys := make([]string, 0, len(body))
		for k := range body {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			p, ok := prop(k)
			where := "rule." + selSrc + "." + k
			if !ok {
				return nil, bad(where, "unknown property (docs/STYLES.md lists them)")
			}
			if sel.Type != "" && !applies(p, sel.Type) {
				return nil, bad(where, "%s applies to %s, not %s", p.Name, quoteList(p.On), sel.Type)
			}
			if sel.Type == "" && len(p.On) == 1 && p.On[0] == EDrawing && sel.Source != "*" {
				return nil, bad(where, "%s applies to the drawing only: put it in [rule.\"*\"] or [rule.drawing]", p.Name)
			}
			v, err := parseValue(p, body[k])
			if err != nil {
				return nil, bad(where, "%v", err)
			}
			r.Props[p.Name] = v
		}
		sh.Rules = append(sh.Rules, r)
	}
	for i := range sh.Rules {
		sh.Rules[i].order = i
	}
	return sh, nil
}

func parseFit(f *Fit, t map[string]any, file string) error {
	bad := func(k, format string, a ...any) error {
		return &Error{file, "style.fit." + k, fmt.Sprintf(format, a...)}
	}
	for k, v := range t {
		switch k {
		case "fit":
			s, _ := v.(string)
			if s != "frame" && s != "width" && s != "content" {
				return bad(k, "wants frame, width or content")
			}
			f.Fit = s
		case "shrink", "grow":
			x, err := share(v)
			if err != nil || x <= 0 {
				return bad(k, "wants a share, e.g. \"70%%\" or 0.7")
			}
			if k == "shrink" {
				if x > 1 {
					return bad(k, "a shrink is at most 100%%")
				}
				f.Shrink = x
			} else {
				if x < 1 {
					return bad(k, "a grow is at least 100%%")
				}
				f.Grow = x
			}
		case "min-type", "max-type":
			l, err := length(v)
			if err != nil || l.Em || l.V <= 0 {
				return bad(k, "wants a type size in points, e.g. 5.5 or \"5.5pt\"")
			}
			if k == "min-type" {
				f.MinType = l.V
			} else {
				f.MaxType = l.V
			}
		case "aspect":
			s, _ := v.(string)
			if s != "keep" && s != "free" {
				return bad(k, "wants keep or free")
			}
			f.Aspect = s
		case "reflow":
			b, ok := v.(bool)
			if !ok {
				return bad(k, "wants true or false")
			}
			f.Reflow = &b
		case "give":
			xs, ok := strList(v)
			if !ok {
				return bad(k, "wants a list, e.g. [\"minor-labels\", \"detail\", \"spacing\", \"type\"]")
			}
			g, err := scene.ParseGive(strings.Join(xs, ","))
			if err != nil {
				return bad(k, "%v", err)
			}
			if g == nil {
				g = []scene.GiveStep{}
			}
			f.Give = g
		default:
			return bad(k, "unknown key (fit, shrink, grow, min-type, max-type, aspect, reflow, give)")
		}
	}
	if f.MinType > 0 && f.MaxType > 0 && f.MaxType < f.MinType {
		return bad("max-type", "is under min-type")
	}
	return nil
}

func share(v any) (float64, error) {
	switch x := v.(type) {
	case int64:
		return float64(x), nil
	case float64:
		return x, nil
	case string:
		s := strings.TrimSpace(x)
		if strings.HasSuffix(s, "%") {
			f, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
			return f / 100, err
		}
		return strconv.ParseFloat(s, 64)
	}
	return 0, errors.New("not a number")
}

func strList(v any) ([]string, bool) {
	xs, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(xs))
	for _, x := range xs {
		s, ok := x.(string)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// ParseSelector reads a selector: "*", "node", "station",
// "station.interchange", "line.ferry", "node#rossio", "#rossio".
func ParseSelector(src string) (Selector, error) {
	s := Selector{Source: src}
	t := strings.TrimSpace(src)
	if t == "*" {
		return s, nil
	}
	if t == "" {
		return s, errors.New("empty selector")
	}
	if i := strings.IndexByte(t, '#'); i >= 0 {
		s.ID = t[i+1:]
		t = t[:i]
		if s.ID == "" || strings.ContainsAny(s.ID, ".# ") {
			return s, errors.New("an id is one name after #")
		}
	}
	if t == "" {
		return s, nil
	}
	parts := strings.Split(t, ".")
	for i, p := range parts {
		if p == "" {
			if i == 0 {
				continue // ".class"
			}
			return s, errors.New("an empty class")
		}
		if strings.ContainsAny(p, " >,:[]") {
			return s, fmt.Errorf("%q: only type, .class and #id are built (no relations or lists)", src)
		}
		if i == 0 && isType(p) {
			s.Type = p
			continue
		}
		s.Classes = append(s.Classes, p)
	}
	return s, nil
}

func isType(t string) bool {
	for _, x := range Types {
		if x == t {
			return true
		}
	}
	return false
}

// specificity orders rules as CSS does: ids, classes, type.
func (s Selector) specificity() [3]int {
	t := 0
	if s.Type != "" {
		t = 1
	}
	id := 0
	if s.ID != "" {
		id = 1
	}
	return [3]int{id, len(s.Classes), t}
}

// matches reports whether the selector matches an element of type typ
// (and its other types: an edge of a line matches line selectors too)
// with these classes and ids.
func (s Selector) matches(types, classes, ids []string) bool {
	if s.Type != "" && !has(types, s.Type) {
		return false
	}
	if s.ID != "" && !has(ids, s.ID) {
		return false
	}
	for _, c := range s.Classes {
		if !has(classes, c) {
			return false
		}
	}
	return true
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func length(v any) (Length, error) {
	switch x := v.(type) {
	case int64:
		return Length{V: float64(x)}, nil
	case float64:
		return Length{V: x}, nil
	case string:
		s := strings.TrimSpace(x)
		em := strings.HasSuffix(s, "em")
		s = strings.TrimSuffix(strings.TrimSuffix(s, "em"), "pt")
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return Length{}, fmt.Errorf("%q is no length (a number of points, \"4pt\" or \"1.2em\")", x)
		}
		return Length{V: f, Em: em}, nil
	}
	return Length{}, fmt.Errorf("%v is no length (a number of points, \"4pt\" or \"1.2em\")", v)
}

func parseValue(p Prop, v any) (Value, error) {
	switch p.Type {
	case TColour:
		s, ok := v.(string)
		if !ok || s == "" {
			return Value{}, errors.New("wants a colour")
		}
		if p.Name == "casing" && s == "auto" {
			return Value{Str: s}, nil
		}
		if s != "none" {
			if _, ok := scene.Hex(s); !ok {
				return Value{}, fmt.Errorf("%q is no colour (#rgb, #rrggbb or a CSS name)", s)
			}
		}
		return Value{Str: s}, nil
	case TString:
		s, ok := v.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return Value{}, errors.New("wants text")
		}
		return Value{Str: s}, nil
	case TLength:
		l, err := length(v)
		if err != nil {
			return Value{}, err
		}
		if l.V < 0 {
			return Value{}, errors.New("a length is not negative")
		}
		return Value{Num: l.V, Em: l.Em}, nil
	case TNumber:
		f, err := share(v)
		if err != nil {
			return Value{}, errors.New("wants a number")
		}
		return Value{Num: f}, nil
	case TBool:
		b, ok := v.(bool)
		if !ok {
			return Value{}, errors.New("wants true or false")
		}
		return Value{Bool: b}, nil
	case TEnum:
		s, ok := v.(string)
		if ok && has(p.Values, s) {
			return Value{Str: s}, nil
		}
		return Value{}, fmt.Errorf("wants one of %s%s", quoteList(p.Values), unbuilt[p.Name])
	case TSides:
		xs, ok := strList(v)
		if !ok {
			return Value{}, errors.New("wants a list of sides, e.g. [\"e\", \"w\"]")
		}
		for _, x := range xs {
			if _, ok := scene.ParseCompass(x); !ok {
				return Value{}, fmt.Errorf("%q is no side (n, ne, e, … nw)", x)
			}
		}
		return Value{List: xs}, nil
	case TLengths:
		xs, ok := v.([]any)
		if !ok {
			return Value{}, errors.New("wants a list of lengths, e.g. [5, 3]")
		}
		var out []Length
		for _, x := range xs {
			l, err := length(x)
			if err != nil || l.V < 0 {
				return Value{}, errors.New("wants a list of lengths, e.g. [5, 3]")
			}
			out = append(out, l)
		}
		return Value{Lengths: out}, nil
	}
	return Value{}, fmt.Errorf("unknown type %s", p.Type)
}

// unbuilt names values a property will take but does not yet.
var unbuilt = map[string]string{
	"angles":       " (orthogonal, hexalinear and curved are not built; route-shape = \"smooth\" curves the lines)",
	"label-rule":   " (along-line and any are not built)",
	"edge-routing": " (orthogonal is not built)",
}

// flatten turns TOML's dotted keys (label.reach = 1.5 reads as a table
// label with a key reach) back into the property names they spell.
func flatten(m map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		if sub, ok := v.(map[string]any); ok {
			for k2, v2 := range flatten(sub) {
				out[k+"."+k2] = v2
			}
			continue
		}
		out[k] = v
	}
	return out
}

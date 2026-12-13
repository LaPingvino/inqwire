package dot

import (
	"errors"
	"strings"
)

// The sheet a DOT source names, read without Graphviz: a host lists the
// files a document needs (a DOT graph's style = "styles/guide.toml")
// without laying anything out, as maplang.Read tells a map's.

// graphvizStyles are the words of Graphviz's own style attribute.
var graphvizStyles = map[string]bool{"filled": true, "rounded": true, "dashed": true, "dotted": true, "bold": true, "solid": true,
	"invis": true, "invisible": true, "striped": true, "wedged": true, "radial": true, "diagonals": true, "tapered": true}

// SheetName reports whether a root graph's style attribute names an
// InqWire style sheet ("pocket-guide", "plain.toml") rather than
// Graphviz's style words (filled, rounded, …), which a root graph's
// style sets for its clusters.
func SheetName(v string) bool {
	v = strings.TrimSpace(v)
	if v == "" {
		return false
	}
	for w := range StyleWords(v) {
		if graphvizStyles[w] || strings.HasPrefix(w, "setlinewidth") {
			return false
		}
	}
	return true
}

// StyleWords are the words of a style attribute, lower case.
func StyleWords(v string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
		out[strings.TrimSpace(strings.ToLower(w))] = true
	}
	return out
}

// ErrNotDOT is NamedSheet's error for a source that is not a DOT graph.
var ErrNotDOT = errors.New("dot: not a DOT graph (graph or digraph, then a body in braces)")

// NamedSheet is the style sheet a DOT source names: its root graph's
// style attribute (style = … in the root's body, or graph [style = …]
// there; the last one set), when it names a sheet (SheetName), else
// "". It reads tokens only, as Graphviz's grammar has them (IDs,
// numerals, quoted strings joined by +, HTML strings, comments and #
// lines), never lays out, and agrees with what Graphviz reads (gv's
// Parse) on every source Graphviz reads; one it does not is not
// validated here (Draw then says why). A subgraph's or a cluster's
// style, node and edge attributes, and text in labels are not the
// root's.
func NamedSheet(src []byte) (string, error) {
	lx := &lexer{src: string(src)}
	// the header: [strict] (graph|digraph) [ID] {
	t := lx.next()
	if t.kind == tokID && strings.EqualFold(t.text, "strict") {
		t = lx.next()
	}
	if t.kind != tokID || !strings.EqualFold(t.text, "graph") && !strings.EqualFold(t.text, "digraph") {
		return "", ErrNotDOT
	}
	if t = lx.next(); t.kind == tokID {
		t = lx.next()
	}
	if t.kind != tokPunct || t.text != "{" {
		return "", ErrNotDOT
	}
	style, set := "", false
	depth := 1      // braces: 1 is the root's body
	inList := false // inside [ ] at the root's depth
	listOwner := "" // the statement keyword a list belongs to ("graph", or "" another)
	var prev [2]token
	for {
		t = lx.next()
		switch {
		case t.kind == tokEOF:
			if set && SheetName(style) {
				return strings.TrimSpace(style), nil
			}
			return "", nil
		case t.kind == tokPunct && t.text == "{":
			depth++
		case t.kind == tokPunct && t.text == "}":
			depth--
			if depth == 0 {
				if set && SheetName(style) {
					return strings.TrimSpace(style), nil
				}
				return "", nil
			}
		case depth != 1:
		case t.kind == tokPunct && t.text == "[":
			inList = true
			listOwner = ""
			if prev[1].kind == tokID && strings.EqualFold(prev[1].text, "graph") && !prev[1].quoted {
				listOwner = "graph"
			}
		case t.kind == tokPunct && t.text == "]":
			inList = false
		case t.kind == tokPunct && t.text == "=":
			// ID = value: in the root's body, or in its graph [ … ]
			k := prev[1]
			v := lx.next()
			if k.kind == tokID && k.text == "style" && v.kind == tokID && (!inList || listOwner == "graph") {
				style, set = v.text, true
			}
			prev = [2]token{k, v}
			continue
		}
		prev = [2]token{prev[1], t}
	}
}

type tokKind int

const (
	tokEOF tokKind = iota
	tokID          // an ID: name, numeral, quoted or HTML string
	tokPunct       // { } [ ] ; , = : and edge operators
)

type token struct {
	kind   tokKind
	text   string
	quoted bool // a quoted or HTML string (never a keyword)
}

type lexer struct {
	src string
	i   int
	bol bool // at the beginning of a line (for # lines)
}

func (lx *lexer) next() token {
	lx.skip()
	if lx.i >= len(lx.src) {
		return token{kind: tokEOF}
	}
	c := lx.src[lx.i]
	switch {
	case c == '"':
		s := lx.quoted()
		// "a" + "b" joins
		for {
			save := lx.i
			lx.skip()
			if lx.i < len(lx.src) && lx.src[lx.i] == '+' {
				lx.i++
				lx.skip()
				if lx.i < len(lx.src) && lx.src[lx.i] == '"' {
					s += lx.quoted()
					continue
				}
			}
			lx.i = save
			break
		}
		return token{kind: tokID, text: s, quoted: true}
	case c == '<':
		return token{kind: tokID, text: lx.html(), quoted: true}
	case c == '-' && lx.i+1 < len(lx.src) && (lx.src[lx.i+1] == '-' || lx.src[lx.i+1] == '>'):
		lx.i += 2
		return token{kind: tokPunct, text: "--"}
	case strings.IndexByte("{}[];,=:", c) >= 0:
		lx.i++
		return token{kind: tokPunct, text: string(c)}
	}
	j := lx.i
	switch {
	case idStart(c):
		for j < len(lx.src) && (idStart(lx.src[j]) || isDigit(lx.src[j])) {
			j++
		}
	case c == '-' || c == '.' || isDigit(c):
		// a numeral: -?(.[0-9]+ | [0-9]+(.[0-9]*)?)
		if c == '-' {
			j++
		}
		for j < len(lx.src) && isDigit(lx.src[j]) {
			j++
		}
		if j < len(lx.src) && lx.src[j] == '.' {
			j++
			for j < len(lx.src) && isDigit(lx.src[j]) {
				j++
			}
		}
	}
	if j == lx.i {
		j++ // a byte that is nothing: on its own
	}
	t := token{kind: tokID, text: lx.src[lx.i:j]}
	lx.i = j
	return t
}

// idStart is a byte an unquoted ID may start with (bytes from 0x80 are
// letters, as Graphviz takes them).
func idStart(c byte) bool {
	return c == '_' || c >= 0x80 || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z')
}

func isDigit(c byte) bool { return '0' <= c && c <= '9' }

// skip passes white space, comments and # lines.
func (lx *lexer) skip() {
	for lx.i < len(lx.src) {
		c := lx.src[lx.i]
		switch {
		case c == '\n':
			lx.i++
			lx.bol = true
			continue
		case c == ' ' || c == '\t' || c == '\r' || c == '\f' || c == '\v':
			lx.i++
			continue
		case c == '#' && (lx.bol || lx.i == 0 || lx.lineStart()):
			for lx.i < len(lx.src) && lx.src[lx.i] != '\n' {
				lx.i++
			}
			continue
		case strings.HasPrefix(lx.src[lx.i:], "//"):
			for lx.i < len(lx.src) && lx.src[lx.i] != '\n' {
				lx.i++
			}
			continue
		case strings.HasPrefix(lx.src[lx.i:], "/*"):
			if k := strings.Index(lx.src[lx.i+2:], "*/"); k >= 0 {
				lx.i += 2 + k + 2
			} else {
				lx.i = len(lx.src)
			}
			continue
		}
		lx.bol = false
		return
	}
}

// lineStart reports whether only blanks precede position i on its line.
func (lx *lexer) lineStart() bool {
	for k := lx.i - 1; k >= 0; k-- {
		switch lx.src[k] {
		case '\n':
			return true
		case ' ', '\t', '\r':
			continue
		}
		return false
	}
	return true
}

// quoted reads a quoted string at i: \" is a quote, a backslash before
// a newline joins the lines, every other backslash stays.
func (lx *lexer) quoted() string {
	var b strings.Builder
	lx.i++ // "
	for lx.i < len(lx.src) {
		c := lx.src[lx.i]
		switch {
		case c == '"':
			lx.i++
			return b.String()
		case c == '\\' && lx.i+1 < len(lx.src) && lx.src[lx.i+1] == '"':
			b.WriteByte('"')
			lx.i += 2
			continue
		case c == '\\' && lx.i+1 < len(lx.src) && lx.src[lx.i+1] == '\n':
			lx.i += 2
			continue
		case c == '\\' && strings.HasPrefix(lx.src[lx.i+1:], "\r\n"):
			lx.i += 3
			continue
		}
		b.WriteByte(c)
		lx.i++
	}
	return b.String()
}

// html reads an HTML string at i: < … > with nested angle brackets.
func (lx *lexer) html() string {
	start, depth := lx.i, 0
	for lx.i < len(lx.src) {
		switch lx.src[lx.i] {
		case '<':
			depth++
		case '>':
			depth--
			if depth == 0 {
				lx.i++
				return lx.src[start+1 : lx.i-1]
			}
		}
		lx.i++
	}
	return lx.src[start:]
}

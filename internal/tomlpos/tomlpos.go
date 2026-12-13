// Package tomlpos finds where a key is written in TOML source, so that
// an error naming a key path ("rule.station.colour") can say its line.
// The TOML decoder reports places for syntax errors only; a key it read
// that the reader then rejects has none.
package tomlpos

import (
	"regexp"
	"strings"
)

var index = regexp.MustCompile(`\[\d+\]`)

// Find is the line and column, from 1, where the key at path is
// written: path is dotted as an error names it, quotes dropped
// (`rule.*.colour`, a selector's own dots kept), array indices
// ("[3]") ignored. It is the line that writes the key, else the
// longest part of the path that a line writes (a table's header, a key
// whose value is an inline table or an array); 0, 0 when no line
// writes any part of it.
func Find(src []byte, path string) (line, col int) {
	path = index.ReplaceAllString(path, "")
	if path == "" {
		return 0, 0
	}
	var (
		table   string
		inMulti string // the quotes of a multi-line string being skipped
		best    int
	)
	for i, raw := range strings.Split(string(src), "\n") {
		l := raw
		if inMulti != "" {
			if strings.Contains(l, inMulti) {
				inMulti = "" // (the rest of the closing line is the value's)
			}
			continue
		}
		t := strings.TrimLeft(l, " \t")
		indent := len(l) - len(t)
		var full string
		switch {
		case strings.HasPrefix(t, "[["), strings.HasPrefix(t, "["):
			open := 1
			if strings.HasPrefix(t, "[[") {
				open = 2
			}
			parts, rest, ok := keyParts(t[open:])
			if !ok || !strings.HasPrefix(strings.TrimLeft(rest, " \t"), strings.Repeat("]", open)) {
				continue
			}
			table = strings.Join(parts, ".")
			full = table
		default:
			parts, rest, ok := keyParts(t)
			rest = strings.TrimLeft(rest, " \t")
			if !ok || !strings.HasPrefix(rest, "=") {
				continue
			}
			full = strings.Join(parts, ".")
			if table != "" {
				full = table + "." + full
			}
			v := strings.TrimLeft(rest[1:], " \t")
			for _, q := range []string{`"""`, `'''`} {
				if strings.HasPrefix(v, q) && !strings.Contains(v[3:], q) {
					inMulti = q
				}
			}
		}
		switch {
		case full == path:
			return i + 1, indent + 1
		case strings.HasPrefix(path, full+".") && len(full) > best:
			best, line, col = len(full), i+1, indent+1
		}
	}
	return line, col
}

// Of is the line and column, from 1, of byte offset start in src: the
// place the TOML decoder reports, counted from its byte offset (it
// puts an error at a line's end on the next line). Out of range, line
// and col as the decoder gave them.
func Of(src []byte, start, line, col int) (int, int) {
	if start < 0 || start > len(src) {
		return line, col
	}
	before := src[:start]
	nl := strings.LastIndexByte(string(before), '\n')
	return strings.Count(string(before), "\n") + 1, start - nl
}

// keyParts reads a dotted key (bare, "quoted" or 'literal' parts) from
// the start of s: its parts unquoted and what follows it.
func keyParts(s string) ([]string, string, bool) {
	var parts []string
	for {
		s = strings.TrimLeft(s, " \t")
		if s == "" {
			return nil, "", false
		}
		switch s[0] {
		case '"', '\'':
			q := s[0]
			var b strings.Builder
			j := 1
			for ; j < len(s) && s[j] != q; j++ {
				if q == '"' && s[j] == '\\' && j+1 < len(s) {
					j++
				}
				b.WriteByte(s[j])
			}
			if j >= len(s) {
				return nil, "", false
			}
			parts = append(parts, b.String())
			s = s[j+1:]
		default:
			j := 0
			for j < len(s) && (s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z' || s[j] >= '0' && s[j] <= '9' || s[j] == '_' || s[j] == '-') {
				j++
			}
			if j == 0 {
				return nil, "", false
			}
			parts = append(parts, s[:j])
			s = s[j:]
		}
		t := strings.TrimLeft(s, " \t")
		if !strings.HasPrefix(t, ".") {
			return parts, s, true
		}
		s = t[1:]
	}
}

// Package yamlx reads the block-style YAML of workflows and action files line by line, as plan 3.6 describes: each
// key line gets a path from the keys above it with less indentation, a "- " item adds "[]", and the lines of a
// block scalar are content, not keys. It isn't a YAML parser; the readers that use it fail closed on the forms it
// doesn't read.
package yamlx

import (
	"regexp"
	"strings"
)

// Line is one physical line.
type Line struct {
	N       int // 1-based
	Text    string
	Indent  int  // column of the first non-blank character, -1 for a blank line
	Comment bool // the first non-blank character is #
	Content bool // a line of a block scalar
	Key     string
	Path    []string // for a key line, the keys above it and its own
	Value   string   // for a key line, the value on the line, unquoted, without a trailing comment
	Quoted  bool     // the value was quoted
}

var keyRE = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_.-]*):(?:[ \t]|$)`)

var blockRE = regexp.MustCompile(`^[|>][0-9+-]*$`)

type frame struct {
	indent int
	name   string
	item   bool
}

// Parse splits text into lines and gives each key line its path.
func Parse(lines []string) []Line {
	out := make([]Line, len(lines))
	var stack []frame
	block := -1 // the key column of the block scalar being read, or -1
	for i, text := range lines {
		l := Line{N: i + 1, Text: text, Indent: -1}
		trimmed := strings.TrimLeft(text, " \t")
		if trimmed != "" {
			l.Indent = len(text) - len(trimmed)
		}
		if block >= 0 {
			if l.Indent < 0 || l.Indent > block {
				l.Content = true
				l.Comment = strings.HasPrefix(trimmed, "#")
				out[i] = l
				continue
			}
			block = -1
		}
		if l.Indent < 0 {
			out[i] = l
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			l.Comment = true
			out[i] = l
			continue
		}
		col := l.Indent
		rest := trimmed
		dash := false
		for rest == "-" || strings.HasPrefix(rest, "- ") {
			if !dash {
				for len(stack) > 0 && (stack[len(stack)-1].indent > col || (stack[len(stack)-1].indent == col && stack[len(stack)-1].item)) {
					stack = stack[:len(stack)-1]
				}
			}
			dash = true
			stack = append(stack, frame{indent: col, name: "[]", item: true})
			if rest == "-" {
				rest = ""
				break
			}
			after := strings.TrimLeft(rest[1:], " ")
			col += len(rest) - len(after)
			rest = after
		}
		m := keyRE.FindStringSubmatch(rest)
		if m == nil {
			out[i] = l
			continue
		}
		if !dash {
			for len(stack) > 0 && stack[len(stack)-1].indent >= col {
				stack = stack[:len(stack)-1]
			}
		}
		stack = append(stack, frame{indent: col, name: m[1]})
		l.Key = m[1]
		for _, f := range stack {
			l.Path = append(l.Path, f.name)
		}
		l.Value, l.Quoted = Value(strings.TrimLeft(rest[len(m[1])+1:], " \t"))
		if !l.Quoted && blockRE.MatchString(l.Value) {
			block = col
		}
		out[i] = l
	}
	return out
}

// Value returns a value, the text after a key or a scalar line's text, without matching quotes or a trailing
// comment. A quoted value that doesn't close is returned as written, unquoted false.
func Value(s string) (string, bool) {
	if s == "" || s[0] == '#' {
		return "", false
	}
	if s[0] == '"' || s[0] == '\'' {
		q := s[0]
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			c := s[i]
			if q == '\'' && c == '\'' && i+1 < len(s) && s[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			if q == '"' && c == '\\' && i+1 < len(s) {
				b.WriteByte(s[i+1])
				i++
				continue
			}
			if c == q {
				tail := strings.TrimLeft(s[i+1:], " \t")
				if tail == "" || strings.HasPrefix(tail, "#") {
					return b.String(), true
				}
				return s, false
			}
			b.WriteByte(c)
		}
		return s, false
	}
	for i := 1; i < len(s); i++ {
		if s[i] == '#' && (s[i-1] == ' ' || s[i-1] == '\t') {
			return strings.TrimRight(s[:i], " \t"), false
		}
	}
	return strings.TrimRight(s, " \t"), false
}

// PathIs reports whether a path matches a pattern, where "*" matches any one key other than "[]".
func PathIs(p []string, pattern ...string) bool {
	if len(p) != len(pattern) {
		return false
	}
	for i, want := range pattern {
		if p[i] == "[]" || (want != "*" && p[i] != want) {
			return false
		}
	}
	return true
}

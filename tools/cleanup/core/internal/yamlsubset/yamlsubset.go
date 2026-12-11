// Package yamlsubset reads the strict YAML subset of every YAML file the cleanup core reads (docs/plans/cleanup-core.md
// 3.6): block mappings and block sequences of plain or double-quoted scalars, ASCII and LF only, with no anchors,
// aliases, tags, flow collections, multi-line scalars or escapes. It refuses anything outside the subset, so a file
// means the same to it, to yamllint (YAML 1.1) and to every other reader.
package yamlsubset

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// MaxSize is the largest file the reader accepts, in bytes.
const MaxSize = 1 << 20

// maxInt is the largest integer scalar, 2^53, so every reader holds it exactly.
const maxInt = 1 << 53

// ErrTooLarge is returned for input over MaxSize.
var ErrTooLarge = errors.New("file over 1 MiB")

// Kind is what a node holds.
type Kind int

const (
	// Map is a block mapping.
	Map Kind = iota
	// Seq is a block sequence.
	Seq
	// Str is a string scalar.
	Str
	// Int is an integer scalar.
	Int
	// Bool is true or false.
	Bool
	// Null is null.
	Null
)

// Node is a node of the tree.
type Node struct {
	Kind   Kind
	Line   int              // the line of the key or item that holds the node
	Keys   []string         // Map: the keys, in file order
	Fields map[string]*Node // Map: the value of each key
	Items  []*Node          // Seq: the items, in order
	Str    string           // Str: the value, without quotes
	Int    int64            // Int
	Bool   bool             // Bool
}

// Get returns the value of key when n is a mapping that has it, or nil.
func (n *Node) Get(key string) *Node {
	if n == nil || n.Kind != Map {
		return nil
	}
	return n.Fields[key]
}

// Value returns the node as the generic values the profile checker reads: map[string]any, []any, string, int64, bool
// and nil.
func (n *Node) Value() any {
	switch n.Kind {
	case Map:
		m := make(map[string]any, len(n.Keys))
		for _, k := range n.Keys {
			m[k] = n.Fields[k].Value()
		}
		return m
	case Seq:
		s := make([]any, len(n.Items))
		for i, item := range n.Items {
			s[i] = item.Value()
		}
		return s
	case Str:
		return n.Str
	case Int:
		return n.Int
	case Bool:
		return n.Bool
	}
	return nil
}

// Error is the first line the reader refuses. Kind comes from a fixed list and never repeats text from the line,
// apart from a reserved word.
type Error struct {
	Line, Column int
	Kind         string
}

func (e *Error) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Kind)
}

// reserved are the words YAML 1.1 reads as booleans or null, in lower case.
var reserved = map[string]bool{
	"y": true, "n": true, "yes": true, "no": true, "on": true, "off": true, "true": true, "false": true, "null": true,
}

var (
	keyRe     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*:( |$)`)
	intRe     = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	cidrishRe = regexp.MustCompile(`^[0-9][0-9.]*/[0-9]+$`)
	digitsRe  = regexp.MustCompile(`^[0-9]+ .*[A-Za-z]{2}`)
)

// line is one entry line, split into its parts.
type line struct {
	num      int
	indent   int    // the number of leading spaces; for an item, the column of its dash minus one
	dash     bool   // a sequence item
	key      string // the key, or "" for a scalar item
	keyCol   int    // the key's column
	valueCol int    // the column after the key's colon
	scalar   *Node  // the scalar, or nil when a child follows
}

// Parse reads a document of the subset. The root is a mapping. It stops at the first line it refuses and returns an
// *Error, or ErrTooLarge.
func Parse(data []byte) (*Node, error) {
	if len(data) > MaxSize {
		return nil, ErrTooLarge
	}
	var lines []line
	for i, raw := range bytes.Split(data, []byte("\n")) {
		l, skip, err := split(raw, i+1)
		if err != nil {
			return nil, err
		}
		if !skip {
			lines = append(lines, l)
		}
	}
	if len(lines) == 0 {
		return nil, &Error{1, 1, "empty value"}
	}
	first := lines[0]
	if first.indent != 0 {
		return nil, &Error{first.num, first.indent + 1, "unexpected indent"}
	}
	if first.dash {
		return nil, &Error{first.num, 1, "not a key"}
	}
	p := &parser{lines: lines}
	root, err := p.mapping(0, nil)
	if err != nil {
		return nil, err
	}
	root.Line = first.num
	return root, nil
}

// split checks one line's bytes and splits an entry into its parts. skip is true for an empty or comment line.
func split(raw []byte, num int) (line, bool, error) {
	for i, b := range raw {
		switch {
		case b == '\t':
			return line{}, false, &Error{num, i + 1, "tab"}
		case b == '\r':
			return line{}, false, &Error{num, i + 1, "carriage return"}
		case b < 0x20 || b > 0x7e:
			return line{}, false, &Error{num, i + 1, fmt.Sprintf("byte 0x%02x", b)}
		}
	}
	if len(raw) == 0 {
		return line{}, true, nil
	}
	s := string(raw)
	if s[len(s)-1] == ' ' {
		return line{}, false, &Error{num, len(strings.TrimRight(s, " ")) + 1, "trailing space"}
	}
	indent := len(s) - len(strings.TrimLeft(s, " "))
	rest := s[indent:]
	if rest[0] == '#' {
		return line{}, true, nil
	}
	if indent%2 != 0 {
		return line{}, false, &Error{num, 1, "odd indent"}
	}
	l := line{num: num, indent: indent}
	col := indent + 1 // the column of rest's first byte
	if rest == "-" || strings.HasPrefix(rest, "- ") {
		l.dash = true
		if rest == "-" || rest[2] == '#' {
			return line{}, false, &Error{num, col, "empty value"}
		}
		if rest[2] == ' ' {
			return line{}, false, &Error{num, col + 2, "unexpected indent"}
		}
		rest, col = rest[2:], col+2
		if !keyRe.MatchString(rest) {
			n, err := scalar(rest, num, col)
			if err != nil {
				return line{}, false, err
			}
			l.scalar = n
			return l, false, nil
		}
	} else if !keyRe.MatchString(rest) {
		return line{}, false, &Error{num, col, "not a key"}
	}
	k := strings.IndexByte(rest, ':')
	l.key, l.keyCol, l.valueCol = rest[:k], col, col+k+1
	if reserved[strings.ToLower(l.key)] {
		return line{}, false, &Error{num, col, "reserved word " + l.key}
	}
	after := strings.TrimLeft(rest[k+1:], " ")
	if after == "" || after[0] == '#' {
		return l, false, nil
	}
	n, err := scalar(after, num, col+len(rest)-len(after))
	if err != nil {
		return line{}, false, err
	}
	l.scalar = n
	return l, false, nil
}

// scalar reads the scalar at the start of s, which may be followed by spaces and a comment.
func scalar(s string, num, col int) (*Node, error) {
	bad := &Error{num, col, "not a scalar"}
	if s[0] == '"' {
		end := strings.IndexByte(s[1:], '"')
		if end < 0 {
			return nil, bad
		}
		text, after := s[1:end+1], s[end+2:]
		if strings.ContainsRune(text, '\\') {
			return nil, bad
		}
		if after != "" && (after[0] != ' ' || !strings.HasPrefix(strings.TrimLeft(after, " "), "#")) {
			return nil, bad
		}
		return &Node{Kind: Str, Str: text}, nil
	}
	text := s
	if i := strings.Index(s, " #"); i >= 0 {
		text = strings.TrimRight(s[:i], " ")
	}
	c := text[0]
	switch {
	case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
		if !plainOK(text) {
			return nil, bad
		}
		lower := strings.ToLower(text)
		switch {
		case text == "true" || text == "false":
			return &Node{Kind: Bool, Bool: text == "true"}, nil
		case text == "null":
			return &Node{Kind: Null}, nil
		case reserved[lower]:
			return nil, &Error{num, col, "reserved word " + text}
		}
		return &Node{Kind: Str, Str: text}, nil
	case c >= '0' && c <= '9':
		switch {
		case intRe.MatchString(text):
			if len(text) > 16 || parseInt(text) > maxInt {
				return nil, bad
			}
			return &Node{Kind: Int, Int: parseInt(text)}, nil
		case cidrishRe.MatchString(text):
			return &Node{Kind: Str, Str: text}, nil
		case digitsRe.MatchString(text) && plainOK(text):
			return &Node{Kind: Str, Str: text}, nil
		}
	}
	return nil, bad
}

// plainOK reports whether a plain scalar holds none of the characters the subset keeps out of plain scalars.
func plainOK(text string) bool {
	return !strings.ContainsAny(text, "\"'[]{}\\`") && !strings.Contains(text, ": ") && !strings.HasSuffix(text, ":")
}

// parseInt reads a canonical integer of at most 16 digits.
func parseInt(text string) int64 {
	var n int64
	for _, c := range text {
		n = n*10 + int64(c-'0')
	}
	return n
}

type parser struct {
	lines []line
	pos   int
}

func (p *parser) peek() *line {
	if p.pos == len(p.lines) {
		return nil
	}
	return &p.lines[p.pos]
}

// mapping reads the entries of a mapping whose keys sit at indent. first is the entry of an item's dash line, or nil.
func (p *parser) mapping(indent int, first *line) (*Node, error) {
	m := &Node{Kind: Map, Fields: map[string]*Node{}}
	if first != nil {
		if err := p.entry(m, first, indent); err != nil {
			return nil, err
		}
	}
	for {
		l := p.peek()
		if l == nil || l.indent < indent {
			return m, nil
		}
		if l.indent > indent {
			return nil, &Error{l.num, l.indent + 1, "child under a scalar"}
		}
		if l.dash {
			return nil, &Error{l.num, l.indent + 1, "not a key"}
		}
		p.pos++
		if err := p.entry(m, l, indent); err != nil {
			return nil, err
		}
	}
}

// entry adds one key to m, with its scalar or the child block at exactly two more spaces.
func (p *parser) entry(m *Node, l *line, indent int) error {
	if first, dup := m.Fields[l.key]; dup {
		return &Error{l.num, l.keyCol, fmt.Sprintf("duplicate key (first on line %d)", first.Line)}
	}
	v := l.scalar
	if v == nil {
		next := p.peek()
		if next == nil || next.indent <= indent {
			return &Error{l.num, l.valueCol, "empty value"}
		}
		if next.indent != indent+2 {
			return &Error{next.num, next.indent + 1, "unexpected indent"}
		}
		var err error
		if next.dash {
			v, err = p.sequence(indent + 2)
		} else {
			v, err = p.mapping(indent+2, nil)
		}
		if err != nil {
			return err
		}
	}
	v.Line = l.num
	m.Keys = append(m.Keys, l.key)
	m.Fields[l.key] = v
	return nil
}

// sequence reads the items of a sequence whose dashes sit at indent: all scalars or all mappings.
func (p *parser) sequence(indent int) (*Node, error) {
	s := &Node{Kind: Seq}
	for {
		l := p.peek()
		if l == nil || l.indent < indent {
			return s, nil
		}
		if l.indent > indent {
			return nil, &Error{l.num, l.indent + 1, "child under a scalar"}
		}
		if !l.dash {
			return nil, &Error{l.num, l.indent + 1, "unexpected indent"}
		}
		p.pos++
		if len(s.Items) > 0 && (s.Items[0].Kind == Map) != (l.key != "") {
			return nil, &Error{l.num, l.indent + 1, "mixed sequence"}
		}
		item := l.scalar
		if l.key != "" {
			var err error
			if item, err = p.mapping(indent+2, l); err != nil {
				return nil, err
			}
		}
		item.Line = l.num
		s.Items = append(s.Items, item)
	}
}

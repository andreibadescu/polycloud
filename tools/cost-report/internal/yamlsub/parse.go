// Package yamlsub parses the strict YAML subset every file the cost report reads follows (cost-report plan 3.4,
// naming-tags plan 3.3): block mappings, block sequences and scalars, which YAML 1.1 and 1.2 read the same way.
// Anything else is rejected with its line, never with the text of the line.
package yamlsub

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// MaxSize is the largest file the parser reads, in bytes.
const MaxSize = 1 << 20

// Kind is what a node holds.
type Kind int

const (
	// Map is a block mapping.
	Map Kind = iota
	// Seq is a block sequence.
	Seq
	// Str is a string scalar: double-quoted, or plain and neither an integer nor a boolean.
	Str
	// Int is a plain scalar in the form 0 or [1-9][0-9]*, an integer in YAML 1.1 and 1.2 alike.
	Int
	// Bool is the plain scalar true or false.
	Bool
)

// Node is a node of the parsed tree.
type Node struct {
	Kind   Kind
	Line   int              // the line of the node; for a block under a key, the key's line
	Keys   []string         // Map: the keys, in file order
	Fields map[string]*Node // Map: the value of each key
	Items  []*Node          // Seq: the items, in file order
	Text   string           // Str, Int, Bool: the value, without quotes
	Quoted bool             // Str: written between double quotes
}

// Get returns the value of key when n is a mapping that has it, or nil.
func (n *Node) Get(key string) *Node {
	if n == nil || n.Kind != Map {
		return nil
	}
	return n.Fields[key]
}

// KeyLine returns the line of key in the mapping n, or n's own line when the key is absent.
func (n *Node) KeyLine(key string) int {
	if n == nil {
		return 0
	}
	if v := n.Get(key); v != nil {
		return v.Line
	}
	return n.Line
}

// SyntaxError is the first line the parser rejects. Problem comes from a fixed list and never repeats text from the
// file.
type SyntaxError struct {
	Line    int
	Problem string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Problem)
}

var (
	keyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	intRe = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
)

// otherTypes are the plain scalars that YAML 1.1 (type repository) or YAML 1.2 (core schema) reads as something
// other than a string. The forms 0 and [1-9][0-9]*, and lowercase true and false, are taken out before these are
// tried, since both versions read them the same way.
var otherTypes = []*regexp.Regexp{
	// Booleans and null.
	regexp.MustCompile(`^(y|Y|yes|Yes|YES|n|N|no|No|NO|true|True|TRUE|false|False|FALSE|on|On|ON|off|Off|OFF)$`),
	regexp.MustCompile(`^(~|null|Null|NULL)$`),
	// YAML 1.1 integers: binary, octal, decimal with underscores, hexadecimal, base 60.
	regexp.MustCompile(`^[-+]?0b[0-1_]+$`),
	regexp.MustCompile(`^[-+]?0[0-7_]+$`),
	regexp.MustCompile(`^[-+]?(0|[1-9][0-9_]*)$`),
	regexp.MustCompile(`^[-+]?0x[0-9a-fA-F_]+$`),
	regexp.MustCompile(`^[-+]?[1-9][0-9_]*(:[0-5]?[0-9])+$`),
	// YAML 1.2 integers.
	regexp.MustCompile(`^[-+]?[0-9]+$`),
	regexp.MustCompile(`^0o[0-7]+$`),
	regexp.MustCompile(`^0x[0-9a-fA-F]+$`),
	// YAML 1.1 floats, in the specification's form and in the common resolver's.
	regexp.MustCompile(`^[-+]?([0-9][0-9_]*)?\.[0-9.]*([eE][-+][0-9]+)?$`),
	regexp.MustCompile(`^[-+]?[0-9][0-9_]*\.[0-9_]*([eE][-+][0-9]+)?$`),
	regexp.MustCompile(`^\.[0-9_]+([eE][-+][0-9]+)?$`),
	regexp.MustCompile(`^[-+]?[0-9][0-9_]*(:[0-5]?[0-9])+\.[0-9_]*$`),
	regexp.MustCompile(`^[-+]?\.(inf|Inf|INF)$`),
	regexp.MustCompile(`^\.(nan|NaN|NAN)$`),
	// YAML 1.2 floats.
	regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`),
	// YAML 1.1 timestamps.
	regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}(([Tt]| +)[0-9]{1,2}:[0-9]{2}:[0-9]{2}(\.[0-9]*)?( *Z|[-+][0-9]{1,2}(:[0-9]{2})?)?)?$`),
	// YAML 1.1 merge and value keys.
	regexp.MustCompile(`^(<<|=)$`),
}

func otherType(s string) bool {
	for _, re := range otherTypes {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// plainStart holds the characters a plain scalar may not start with.
const plainStart = "-?:,[]{}#&*!|>'\"%@`"

// line is a content line: neither blank nor a comment.
type line struct {
	num    int
	indent int
	text   string // the line from its first non-space character
}

type parser struct {
	lines []line
	pos   int
}

// Parse reads a document in the subset. The root must be a mapping. It returns a *SyntaxError for the first line it
// rejects.
func Parse(data []byte) (*Node, error) {
	if len(data) > MaxSize {
		return nil, &SyntaxError{1, "file too large"}
	}
	var lines []line
	for i, raw := range bytes.Split(data, []byte("\n")) {
		num := i + 1
		for _, b := range raw {
			switch {
			case b == '\t':
				return nil, &SyntaxError{num, "tab"}
			case b == '\r':
				return nil, &SyntaxError{num, "carriage return"}
			case b < 0x20 || b > 0x7e:
				return nil, &SyntaxError{num, "not printable ASCII"}
			}
		}
		if len(raw) == 0 {
			continue
		}
		if raw[len(raw)-1] == ' ' {
			return nil, &SyntaxError{num, "trailing space"}
		}
		indent := 0
		for raw[indent] == ' ' {
			indent++
		}
		text := string(raw[indent:])
		if text[0] == '#' {
			continue
		}
		lines = append(lines, line{num, indent, text})
	}
	if len(lines) == 0 {
		return nil, &SyntaxError{1, "empty document"}
	}
	p := &parser{lines: lines}
	first := lines[0]
	if first.indent != 0 {
		return nil, &SyntaxError{first.num, "unexpected indent"}
	}
	if isItem(first.text) {
		return nil, &SyntaxError{first.num, "the document is not a mapping"}
	}
	root, err := p.mapping(0)
	if err != nil {
		return nil, err
	}
	if p.pos < len(p.lines) {
		return nil, &SyntaxError{p.lines[p.pos].num, "unexpected indent"}
	}
	return root, nil
}

func isItem(text string) bool {
	return text == "-" || strings.HasPrefix(text, "- ")
}

// splitKey reads "key:" or "key: rest" at the start of text. ok is false when text doesn't start with a key.
func splitKey(text string) (key, rest string, ok bool) {
	i := strings.IndexByte(text, ':')
	if i <= 0 {
		return "", "", false
	}
	key, rest = text[:i], text[i+1:]
	if !keyRe.MatchString(key) || (rest != "" && rest[0] != ' ') {
		return "", "", false
	}
	return key, rest, true
}

// mapping reads the entries at indent, starting at the current line, which must be a key.
func (p *parser) mapping(indent int) (*Node, error) {
	node := &Node{Kind: Map, Line: p.lines[p.pos].num, Fields: map[string]*Node{}}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent < indent {
			break
		}
		if l.indent > indent {
			return nil, &SyntaxError{l.num, "unexpected indent"}
		}
		if isItem(l.text) {
			return nil, &SyntaxError{l.num, "a sequence item where a key is expected"}
		}
		key, rest, ok := splitKey(l.text)
		if !ok {
			return nil, &SyntaxError{l.num, "not a key"}
		}
		if otherType(key) {
			return nil, &SyntaxError{l.num, "a key YAML could read as another type"}
		}
		if _, dup := node.Fields[key]; dup {
			return nil, &SyntaxError{l.num, "repeated key"}
		}
		value, err := scalar(rest, l.num)
		if err != nil {
			return nil, err
		}
		p.pos++
		if value != nil {
			if p.pos < len(p.lines) && p.lines[p.pos].indent > indent {
				return nil, &SyntaxError{p.lines[p.pos].num, "a child under a scalar"}
			}
		} else {
			value, err = p.children(indent, l.num)
			if err != nil {
				return nil, err
			}
			value.Line = l.num
		}
		node.Keys = append(node.Keys, key)
		node.Fields[key] = value
	}
	return node, nil
}

// children reads the block under a key at indent that has no value on its own line: a deeper mapping or sequence,
// or a sequence at the key's own indentation.
func (p *parser) children(indent, keyLine int) (*Node, error) {
	if p.pos >= len(p.lines) {
		return nil, &SyntaxError{keyLine, "a key with neither a value nor children"}
	}
	next := p.lines[p.pos]
	switch {
	case next.indent > indent && isItem(next.text):
		return p.sequence(next.indent)
	case next.indent > indent:
		return p.mapping(next.indent)
	case next.indent == indent && isItem(next.text):
		return p.sequence(indent)
	}
	return nil, &SyntaxError{keyLine, "a key with neither a value nor children"}
}

// sequence reads the items at indent, starting at the current line, which must be an item.
func (p *parser) sequence(indent int) (*Node, error) {
	node := &Node{Kind: Seq, Line: p.lines[p.pos].num}
	for p.pos < len(p.lines) {
		l := p.lines[p.pos]
		if l.indent != indent || !isItem(l.text) {
			if l.indent > indent {
				return nil, &SyntaxError{l.num, "unexpected indent"}
			}
			break
		}
		if l.text == "-" {
			return nil, &SyntaxError{l.num, "a sequence item with no value"}
		}
		spaces := 1
		for l.text[1+spaces] == ' ' {
			spaces++
		}
		content := l.text[1+spaces:]
		if _, _, ok := splitKey(content); ok {
			// A mapping item: its first key sits after the dash, and its further keys align with that key.
			keyIndent := indent + 1 + spaces
			p.lines[p.pos] = line{l.num, keyIndent, content}
			item, err := p.mapping(keyIndent)
			if err != nil {
				return nil, err
			}
			node.Items = append(node.Items, item)
			continue
		}
		item, err := scalar(" "+content, l.num)
		if err != nil {
			return nil, err
		}
		if item == nil {
			return nil, &SyntaxError{l.num, "a sequence item with no value"}
		}
		p.pos++
		if p.pos < len(p.lines) && p.lines[p.pos].indent > indent {
			return nil, &SyntaxError{p.lines[p.pos].num, "a child under a scalar"}
		}
		node.Items = append(node.Items, item)
	}
	return node, nil
}

// scalar reads the value after a key's colon: empty or only a comment gives nil, else one scalar with an optional
// comment after it.
func scalar(rest string, num int) (*Node, error) {
	if rest == "" {
		return nil, nil
	}
	v := strings.TrimLeft(rest, " ")
	if v == "" || v[0] == '#' {
		return nil, nil
	}
	if v[0] == '"' {
		end := strings.IndexByte(v[1:], '"')
		if end < 0 {
			return nil, &SyntaxError{num, "an unterminated quoted scalar"}
		}
		text := v[1 : 1+end]
		if strings.IndexByte(text, '\\') >= 0 {
			return nil, &SyntaxError{num, "a backslash in a quoted scalar"}
		}
		after := v[2+end:]
		if after != "" {
			trimmed := strings.TrimLeft(after, " ")
			if trimmed == after || trimmed[0] != '#' {
				return nil, &SyntaxError{num, "text after a quoted scalar"}
			}
		}
		return &Node{Kind: Str, Line: num, Text: text, Quoted: true}, nil
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimRight(v[:i], " ")
	}
	if strings.ContainsRune(plainStart, rune(v[0])) {
		return nil, &SyntaxError{num, "a scalar that starts with an indicator"}
	}
	if strings.Contains(v, ": ") || strings.HasSuffix(v, ":") {
		return nil, &SyntaxError{num, "a colon and space in a plain scalar"}
	}
	switch {
	case v == "true" || v == "false":
		return &Node{Kind: Bool, Line: num, Text: v}, nil
	case intRe.MatchString(v):
		return &Node{Kind: Int, Line: num, Text: v}, nil
	case otherType(v):
		return nil, &SyntaxError{num, "a plain scalar YAML could read as another type"}
	}
	return &Node{Kind: Str, Line: num, Text: v}, nil
}

// Package addressplan checks contracts/sites.yaml, the site registry and address plan (address-plan plan 3.2 to
// 3.4).
package addressplan

import (
	"bytes"
	"fmt"
	"regexp"
)

// MaxSize is the largest contract the checker reads, in bytes.
const MaxSize = 1 << 20

// Kind is what a node holds.
type Kind int

const (
	// Map is a block mapping.
	Map Kind = iota
	// Int is an INT scalar.
	Int
	// Str is a NAME, CIDRISH or QUOTED scalar.
	Str
)

// Node is a node of the parsed tree: a mapping or a scalar.
type Node struct {
	Kind   Kind
	Line   int              // the line of the key that holds the node; 0 for the root
	Keys   []string         // Map: the keys, in file order
	Fields map[string]*Node // Map: the value of each key
	Text   string           // Int and Str: the value, without quotes
	Quoted bool             // Str: written between double quotes
}

// Get returns the value of key when n is a mapping that has it, or nil.
func (n *Node) Get(key string) *Node {
	if n == nil || n.Kind != Map {
		return nil
	}
	return n.Fields[key]
}

// SyntaxError is the first line the parser rejects. Kind comes from a fixed list and never repeats text from the
// line, apart from a word of the reserved list.
type SyntaxError struct {
	Line, Column int
	Kind         string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Column, e.Kind)
}

// reservedWords are the YAML 1.1 booleans and null in lower case, rejected as keys and as values.
var reservedWords = map[string]bool{
	"y": true, "n": true, "yes": true, "no": true, "on": true, "off": true, "true": true, "false": true, "null": true,
}

var (
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	intRe     = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	cidrishRe = regexp.MustCompile(`^[0-9][0-9.]*/[0-9]+$`)
	quotedRe  = regexp.MustCompile(`^"[a-z0-9./-]+"$`)
)

// parseScalar reads one scalar by the subset's rules. It returns the rejection kind when the token isn't one.
func parseScalar(tok string) (*Node, string) {
	switch {
	case intRe.MatchString(tok):
		return &Node{Kind: Int, Text: tok}, ""
	case nameRe.MatchString(tok):
		if reservedWords[tok] {
			return nil, "reserved word " + tok
		}
		return &Node{Kind: Str, Text: tok}, ""
	case cidrishRe.MatchString(tok):
		return &Node{Kind: Str, Text: tok}, ""
	case quotedRe.MatchString(tok):
		return &Node{Kind: Str, Text: tok[1 : len(tok)-1], Quoted: true}, ""
	}
	return nil, "not a scalar"
}

func isKeyByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '-'
}

// checkBytes allows printable ASCII only.
func checkBytes(line []byte, ln int) error {
	for i, b := range line {
		switch {
		case b == '\t':
			return &SyntaxError{ln, i + 1, "tab"}
		case b == '\r':
			return &SyntaxError{ln, i + 1, "carriage return"}
		case b < 0x20 || b > 0x7e:
			return &SyntaxError{ln, i + 1, fmt.Sprintf("byte 0x%02x", b)}
		}
	}
	return nil
}

// Parse reads a document in the strict subset: block mappings and scalars, ASCII and LF only. It walks every line
// of the whole buffer, with no line-length limit, and stops at the first line it rejects, returning a
// *SyntaxError.
func Parse(data []byte) (*Node, error) {
	root := &Node{Kind: Map, Fields: map[string]*Node{}}
	stack := []*Node{root} // stack[d] is the mapping that holds the entries at indent 2*d
	var open *Node         // the entry that opened a mapping and has no child yet
	openIndent, openCol := 0, 0
	prevIndent, entries := 0, 0

	for i, line := range bytes.Split(data, []byte("\n")) {
		ln := i + 1
		if err := checkBytes(line, ln); err != nil {
			return nil, err
		}
		if len(line) == 0 {
			continue
		}
		if line[len(line)-1] == ' ' {
			j := len(line)
			for j > 0 && line[j-1] == ' ' {
				j--
			}
			return nil, &SyntaxError{ln, j + 1, "trailing space"}
		}
		indent := 0
		for line[indent] == ' ' {
			indent++
		}
		rest := line[indent:]
		if rest[0] == '#' {
			continue
		}
		if indent%2 != 0 {
			return nil, &SyntaxError{ln, 1, "odd indent"}
		}

		k := 0
		for k < len(rest) && isKeyByte(rest[k]) {
			k++
		}
		if rest[0] < 'a' || rest[0] > 'z' || k == len(rest) || rest[k] != ':' {
			return nil, &SyntaxError{ln, indent + 1, "not a key"}
		}
		key := string(rest[:k])
		if reservedWords[key] {
			return nil, &SyntaxError{ln, indent + 1, "reserved word " + key}
		}
		after := rest[k+1:]
		col := indent + k + 2 // the column of the byte after the colon
		var scalar *Node
		if len(after) > 0 {
			if after[0] != ' ' {
				return nil, &SyntaxError{ln, indent + 1, "not a key"}
			}
			j := 0
			for after[j] == ' ' {
				j++
			}
			if after[j] != '#' {
				end := j
				for end < len(after) && after[end] != ' ' {
					end++
				}
				n, kind := parseScalar(string(after[j:end]))
				if kind != "" {
					return nil, &SyntaxError{ln, col + j, kind}
				}
				if end < len(after) {
					m := end
					for after[m] == ' ' {
						m++
					}
					if after[m] != '#' {
						return nil, &SyntaxError{ln, col + j, "not a scalar"}
					}
				}
				scalar = n
			}
		}

		switch {
		case entries == 0 && indent != 0:
			return nil, &SyntaxError{ln, indent + 1, "unexpected indent"}
		case open != nil && indent > openIndent+2:
			return nil, &SyntaxError{ln, indent + 1, "unexpected indent"}
		case open != nil && indent <= openIndent:
			return nil, &SyntaxError{open.Line, openCol, "empty value"}
		case open == nil && entries > 0 && indent > prevIndent:
			return nil, &SyntaxError{ln, indent + 1, "child under a scalar"}
		}
		depth := indent / 2
		stack = stack[:depth+1]
		parent := stack[depth]
		if first, dup := parent.Fields[key]; dup {
			return nil, &SyntaxError{ln, indent + 1, fmt.Sprintf("duplicate key (first on line %d)", first.Line)}
		}
		node := scalar
		if node == nil {
			node = &Node{Kind: Map, Fields: map[string]*Node{}}
		}
		node.Line = ln
		parent.Keys = append(parent.Keys, key)
		parent.Fields[key] = node
		open = nil
		if scalar == nil {
			open, openIndent, openCol = node, indent, col
			stack = append(stack, node)
		}
		prevIndent = indent
		entries++
	}
	if open != nil {
		return nil, &SyntaxError{open.Line, openCol, "empty value"}
	}
	if entries == 0 {
		return nil, &SyntaxError{1, 1, "empty document"}
	}
	return root, nil
}

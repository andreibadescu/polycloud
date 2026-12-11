package plancheck

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Kind is what a YAML node holds.
type Kind int

// The node kinds of the contract YAML subset (3.4).
const (
	KindMap Kind = iota
	KindSeq
	KindStr
	KindInt
	KindBool
	KindNull
)

// Node is one node of a document in the contract YAML subset (3.4). Line and Col, from 1 and Col in characters, are
// where the entry that holds the node starts: a mapping value's key or a sequence item's dash. The root has 0 for
// both.
type Node struct {
	Kind  Kind
	Line  int
	Col   int
	Keys  []string         // KindMap: the keys, in file order
	Map   map[string]*Node // KindMap: the value of each key
	Items []*Node          // KindSeq: the items, in file order
	Str   string           // KindStr
	Int   int64            // KindInt
	Bool  bool             // KindBool
}

// get returns the value of key when n is a mapping that holds it, or nil.
func (n *Node) get(key string) *Node {
	if n == nil || n.Kind != KindMap {
		return nil
	}
	return n.Map[key]
}

// str returns n's text when n is a string.
func (n *Node) str() (string, bool) {
	if n == nil || n.Kind != KindStr {
		return "", false
	}
	return n.Str, true
}

// YAMLError is the first place the parser rejects. Kind is one of the fixed kinds below and never repeats text from
// the file.
type YAMLError struct {
	Line, Col int
	Kind      string
}

func (e *YAMLError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Col, e.Kind)
}

// The kinds of YAMLError: a closed list, which cli_test.go's error grammar repeats (3.10).
const (
	yamlInvalidUTF8    = "invalid UTF-8"
	yamlBOM            = "byte-order mark"
	yamlTab            = "tab"
	yamlCR             = "carriage return"
	yamlNUL            = "NUL"
	yamlControl        = "control character"
	yamlTrailingSpace  = "trailing space"
	yamlOddIndent      = "odd indent"
	yamlUnexpected     = "unexpected indent"
	yamlChildOfScalar  = "child under a scalar"
	yamlMixedBlock     = "mapping and sequence entries in one block"
	yamlEmptyValue     = "empty value"
	yamlEmptyDocument  = "empty document"
	yamlDuplicateKey   = "duplicate key"
	yamlInvalidKey     = "invalid key"
	yamlReservedKey    = "reserved word as a key"
	yamlNoSpace        = "no space after a colon"
	yamlDocumentMarker = "document marker"
	yamlDirective      = "directive"
	yamlFlow           = "flow collection"
	yamlAnchor         = "anchor"
	yamlAlias          = "alias"
	yamlTag            = "tag"
	yamlBlockScalar    = "block scalar"
	yamlSingleQuote    = "single quote"
	yamlMergeKey       = "merge key"
	yamlIndicator      = "plain scalar starts with an indicator"
	yamlColonSpace     = "plain scalar holds a colon and a space"
	yamlEndsWithColon  = "plain scalar ends with a colon"
	yamlBackslash      = "backslash"
	yamlUnterminated   = "unterminated quoted scalar"
	yamlAfterQuote     = "text after a quoted scalar"
	yamlAmbiguous      = "ambiguous plain scalar; quote it"
	yamlIntegerRange   = "integer out of range"
	yamlSequenceInSeq  = "sequence in a sequence"
	yamlTooDeep        = "nested deeper than 16 levels"
)

// maxYAMLDepth is the deepest nesting the subset allows, in levels of collections, the root's included.
const maxYAMLDepth = 16

// mergeKey is YAML 1.1's merge key, refused as a key and as a plain scalar.
const mergeKey = "<<"

// reservedWords are the YAML 1.1 booleans and null, in lower case: refused as keys in any case, and as plain
// scalars in any case but the exact true, false and null.
var reservedWords = map[string]bool{
	"y": true, "n": true, "yes": true, "no": true, "on": true, "off": true, "true": true, "false": true, "null": true,
}

var (
	integerRe = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	intLikeRe = regexp.MustCompile(`^[-+]?[0-9][0-9_]*$`)
	// The other forms YAML 1.1 or 1.2 reads as something other than a string (3.4).
	ambiguousRes = []*regexp.Regexp{
		regexp.MustCompile(`^[-+]?0[oxb]`),
		regexp.MustCompile(`^[-+]?([0-9][0-9_]*)?\.[0-9_]*([eE][-+]?[0-9]+)?$`),
		regexp.MustCompile(`^[-+]?[0-9][0-9_]*[eE][-+]?[0-9]+$`),
		regexp.MustCompile(`^[-+]?\.(inf|Inf|INF)$`),
		regexp.MustCompile(`^\.(nan|NaN|NAN)$`),
		regexp.MustCompile(`^[-+]?[0-9][0-9_]*(:[0-5]?[0-9])+(\.[0-9_]*)?$`),
		regexp.MustCompile(`^[0-9]{4}-[0-9]{1,2}-[0-9]{1,2}`),
	}
)

// ambiguous reports a plain scalar that another YAML version or library could read as another type. The caller has
// already taken the exact null, true and false, and the integers.
func ambiguous(t string) bool {
	if reservedWords[strings.ToLower(t)] || t == "~" || t == "=" || t == mergeKey {
		return true
	}
	if intLikeRe.MatchString(t) {
		digits := strings.TrimLeft(t, "+-")
		return strings.ContainsAny(t, "+_") || len(digits) > 1 && digits[0] == '0'
	}
	for _, re := range ambiguousRes {
		if re.MatchString(t) {
			return true
		}
	}
	return false
}

// indicatorKind is the rejection kind of a scalar or entry that starts with b, or "" when b may start one.
func indicatorKind(b byte) string {
	switch b {
	case '[', ']', '{', '}':
		return yamlFlow
	case '&':
		return yamlAnchor
	case '*':
		return yamlAlias
	case '!':
		return yamlTag
	case '|', '>':
		return yamlBlockScalar
	case '\'':
		return yamlSingleQuote
	case '%':
		return yamlDirective
	case '-', '?', ':', ',', '#', '@', '`':
		return yamlIndicator
	}
	return ""
}

func isLetter(b byte) bool { return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' }

func isKeyByte(b byte) bool { return isLetter(b) || b >= '0' && b <= '9' || b == '_' || b == '-' }

// column is the column, in characters from 1, of byte i of line.
func column(line []byte, i int) int { return utf8.RuneCount(line[:i]) + 1 }

// checkLineBytes refuses invalid UTF-8, a byte-order mark and every control character, LF aside, which never reaches
// here: tabs, CR, NUL, the C0 and C1 controls, DEL, and the Unicode line and paragraph separators YAML 1.1 reads as
// line breaks.
func checkLineBytes(ln int, line []byte) error {
	col := 1
	for i := 0; i < len(line); col++ {
		b := line[i]
		if b < utf8.RuneSelf {
			kind := ""
			switch {
			case b == '\t':
				kind = yamlTab
			case b == '\r':
				kind = yamlCR
			case b == 0:
				kind = yamlNUL
			case b < 0x20 || b == 0x7f:
				kind = yamlControl
			}
			if kind != "" {
				return &YAMLError{ln, col, kind}
			}
			i++
			continue
		}
		r, size := utf8.DecodeRune(line[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			return &YAMLError{ln, col, yamlInvalidUTF8}
		case r == 0xfeff:
			return &YAMLError{ln, col, yamlBOM}
		case r >= 0x80 && r <= 0x9f || r == 0x2028 || r == 0x2029:
			return &YAMLError{ln, col, yamlControl}
		}
		i += size
	}
	return nil
}

// yamlFrame is an open collection: its entries start at indent.
type yamlFrame struct {
	node   *Node
	indent int
	depth  int
}

type yamlParser struct {
	root   *Node
	frames []yamlFrame
	// open is a key's value whose nested block hasn't started: openIndent is the key's indent, openDepth the depth
	// of the mapping holding it, and openLine and openCol the place right after the colon.
	open                                     *Node
	openIndent, openDepth, openLine, openCol int
}

// parseYAML reads a document in the contract YAML subset (3.4) and stops at the first place it rejects, with a
// *YAMLError. It reads every line of the buffer, with no line-length limit.
func parseYAML(data []byte) (*Node, error) {
	p := &yamlParser{}
	for i, line := range bytes.Split(data, []byte("\n")) {
		if err := p.line(i+1, line); err != nil {
			return nil, err
		}
	}
	if p.open != nil {
		return nil, &YAMLError{p.openLine, p.openCol, yamlEmptyValue}
	}
	if p.root == nil {
		return nil, &YAMLError{1, 1, yamlEmptyDocument}
	}
	return p.root, nil
}

func (p *yamlParser) line(ln int, line []byte) error {
	if err := checkLineBytes(ln, line); err != nil {
		return err
	}
	if len(line) == 0 {
		return nil
	}
	if line[len(line)-1] == ' ' {
		i := len(line)
		for i > 0 && line[i-1] == ' ' {
			i--
		}
		return &YAMLError{ln, column(line, i), yamlTrailingSpace}
	}
	indent := 0
	for line[indent] == ' ' {
		indent++
	}
	c := line[indent:]
	switch {
	case c[0] == '#':
		return nil
	case indent%2 != 0:
		return &YAMLError{ln, indent + 1, yamlOddIndent}
	case bytes.HasPrefix(c, []byte("---")) || bytes.HasPrefix(c, []byte("...")):
		return &YAMLError{ln, indent + 1, yamlDocumentMarker}
	case c[0] == '-' && (len(c) == 1 || c[1] == ' '):
		return p.seqEntry(ln, line, indent)
	}
	key, after, err := parseKey(ln, line, indent)
	if err != nil {
		return err
	}
	parent, depth, err := p.place(ln, indent, KindMap)
	if err != nil {
		return err
	}
	return p.addKey(ln, line, parent, depth, indent, key, after)
}

// seqEntry reads "- <scalar>", "- <key>: <scalar>" or "- <key>:".
func (p *yamlParser) seqEntry(ln int, line []byte, indent int) error {
	if len(line) == indent+1 {
		return &YAMLError{ln, indent + 1, yamlEmptyValue}
	}
	at := indent + 2
	c := line[at:] // not empty: the line doesn't end with a space
	switch {
	case c[0] == ' ':
		return &YAMLError{ln, at + 1, yamlUnexpected}
	case c[0] == '#':
		return &YAMLError{ln, indent + 1, yamlEmptyValue}
	case c[0] == '-' && (len(c) == 1 || c[1] == ' '):
		return &YAMLError{ln, at + 1, yamlSequenceInSeq}
	}
	parent, depth, err := p.place(ln, indent, KindSeq)
	if err != nil {
		return err
	}
	if !isKeyEntry(c) {
		n := &Node{Line: ln, Col: indent + 1}
		if err := parseScalar(ln, line, at, n); err != nil {
			return err
		}
		parent.Items = append(parent.Items, n)
		return nil
	}
	key, after, err := parseKey(ln, line, at)
	if err != nil {
		return err
	}
	if depth+1 > maxYAMLDepth {
		return &YAMLError{ln, indent + 1, yamlTooDeep}
	}
	item := &Node{Kind: KindMap, Line: ln, Col: indent + 1, Map: map[string]*Node{}}
	parent.Items = append(parent.Items, item)
	p.frames = append(p.frames, yamlFrame{item, at, depth + 1})
	return p.addKey(ln, line, item, depth+1, at, key, after)
}

// isKeyEntry reports a sequence item that starts with "<key>:" followed by a space or the line's end.
func isKeyEntry(c []byte) bool {
	if !isLetter(c[0]) {
		return false
	}
	k := 1
	for k < len(c) && isKeyByte(c[k]) {
		k++
	}
	return k < len(c) && c[k] == ':' && (k+1 == len(c) || c[k+1] == ' ')
}

// parseKey reads the key that starts at byte at of line, and returns it with the index of the byte after its colon.
func parseKey(ln int, line []byte, at int) (string, int, error) {
	c := line[at:]
	if !isLetter(c[0]) {
		kind := indicatorKind(c[0])
		switch {
		case bytes.HasPrefix(c, []byte(mergeKey)):
			kind = yamlMergeKey
		case kind == "":
			kind = yamlInvalidKey
		}
		return "", 0, &YAMLError{ln, column(line, at), kind}
	}
	k := 1
	for k < len(c) && isKeyByte(c[k]) {
		k++
	}
	if k == len(c) || c[k] != ':' {
		return "", 0, &YAMLError{ln, column(line, at), yamlInvalidKey}
	}
	if k+1 < len(c) && c[k+1] != ' ' {
		return "", 0, &YAMLError{ln, column(line, at+k), yamlNoSpace}
	}
	key := string(c[:k])
	if reservedWords[strings.ToLower(key)] {
		return "", 0, &YAMLError{ln, column(line, at), yamlReservedKey}
	}
	return key, at + k + 1, nil
}

// place finds the collection an entry at indent belongs to, creating it for the first entry of the document or of
// an open key's nested block, and returns it with its depth.
func (p *yamlParser) place(ln, indent int, kind Kind) (*Node, int, error) {
	if p.root == nil {
		if indent != 0 {
			return nil, 0, &YAMLError{ln, indent + 1, yamlUnexpected}
		}
		p.root = &Node{Kind: kind}
		if kind == KindMap {
			p.root.Map = map[string]*Node{}
		}
		p.frames = []yamlFrame{{p.root, 0, 1}}
		return p.root, 1, nil
	}
	if p.open != nil {
		switch {
		case indent > p.openIndent+2:
			return nil, 0, &YAMLError{ln, indent + 1, yamlUnexpected}
		case indent < p.openIndent+2:
			return nil, 0, &YAMLError{p.openLine, p.openCol, yamlEmptyValue}
		}
		depth := p.openDepth + 1
		if depth > maxYAMLDepth {
			return nil, 0, &YAMLError{ln, indent + 1, yamlTooDeep}
		}
		n := p.open
		p.open = nil
		n.Kind = kind
		if kind == KindMap {
			n.Map = map[string]*Node{}
		}
		p.frames = append(p.frames, yamlFrame{n, indent, depth})
		return n, depth, nil
	}
	for len(p.frames) > 1 && p.frames[len(p.frames)-1].indent > indent {
		p.frames = p.frames[:len(p.frames)-1]
	}
	f := p.frames[len(p.frames)-1]
	switch {
	case indent > f.indent:
		return nil, 0, &YAMLError{ln, indent + 1, yamlChildOfScalar}
	case indent < f.indent:
		return nil, 0, &YAMLError{ln, indent + 1, yamlUnexpected}
	case f.node.Kind != kind:
		return nil, 0, &YAMLError{ln, indent + 1, yamlMixedBlock}
	}
	return f.node, f.depth, nil
}

// addKey adds key, at keyIndent, to the mapping m at depth, with the scalar after the colon at byte after, or opens
// its nested block when only a comment or nothing follows.
func (p *yamlParser) addKey(ln int, line []byte, m *Node, depth, keyIndent int, key string, after int) error {
	if _, dup := m.Map[key]; dup {
		return &YAMLError{ln, keyIndent + 1, yamlDuplicateKey}
	}
	n := &Node{Line: ln, Col: keyIndent + 1}
	j := after
	for j < len(line) && line[j] == ' ' {
		j++
	}
	if j == len(line) || line[j] == '#' {
		p.open, p.openIndent, p.openDepth, p.openLine, p.openCol = n, keyIndent, depth, ln, column(line, after)
	} else if err := parseScalar(ln, line, j, n); err != nil {
		return err
	}
	m.Keys = append(m.Keys, key)
	m.Map[key] = n
	return nil
}

// parseScalar reads the scalar that starts at byte at of line and runs to the line's end or a comment, into n.
func parseScalar(ln int, line []byte, at int, n *Node) error {
	v := line[at:]
	if v[0] == '"' {
		end := bytes.IndexByte(v[1:], '"')
		if end < 0 {
			return &YAMLError{ln, column(line, at), yamlUnterminated}
		}
		text := v[1 : 1+end]
		if i := bytes.IndexByte(text, '\\'); i >= 0 {
			return &YAMLError{ln, column(line, at+1+i), yamlBackslash}
		}
		if rest := v[2+end:]; len(rest) > 0 {
			if t := bytes.TrimLeft(rest, " "); len(t) == len(rest) || t[0] != '#' {
				return &YAMLError{ln, column(line, at+2+end), yamlAfterQuote}
			}
		}
		n.Kind, n.Str = KindStr, string(text)
		return nil
	}
	if kind := indicatorKind(v[0]); kind != "" {
		return &YAMLError{ln, column(line, at), kind}
	}
	if i := bytes.Index(v, []byte(" #")); i >= 0 {
		v = v[:i]
	}
	v = bytes.TrimRight(v, " ")
	if i := bytes.Index(v, []byte(": ")); i >= 0 {
		return &YAMLError{ln, column(line, at+i), yamlColonSpace}
	}
	if i := bytes.IndexByte(v, '\\'); i >= 0 {
		return &YAMLError{ln, column(line, at+i), yamlBackslash}
	}
	if v[len(v)-1] == ':' {
		return &YAMLError{ln, column(line, at+len(v)-1), yamlEndsWithColon}
	}
	t := string(v)
	switch {
	case t == "null":
		n.Kind = KindNull
	case t == "true" || t == "false":
		n.Kind, n.Bool = KindBool, t == "true"
	case integerRe.MatchString(t):
		i, err := strconv.ParseInt(t, 10, 64)
		if err != nil {
			return &YAMLError{ln, column(line, at), yamlIntegerRange}
		}
		n.Kind, n.Int = KindInt, i
	case ambiguous(t):
		return &YAMLError{ln, column(line, at), yamlAmbiguous}
	default:
		n.Kind, n.Str = KindStr, t
	}
	return nil
}

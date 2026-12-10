package addressplan

import (
	"errors"
	"strings"
	"testing"
)

func TestSubsetAccepts(t *testing.T) {
	doc := "# a whole-line comment\n" +
		"#\n" +
		"top:  # an inline comment on a mapping\n" +
		"  name: value  # an inline comment\n" +
		"  quoted: \"1\"\n" +
		"  count: 42\n" +
		"  nested:\n" +
		"    deep: 10.0.0.0/8\n" +
		"\n" +
		"last: x\n"
	root, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := strings.Join(root.Keys, ","); got != "top,last" || root.Line != 0 {
		t.Fatalf("root keys %q line %d, want top,last and 0", got, root.Line)
	}
	top := root.Get("top")
	if top.Kind != Map || top.Line != 3 || strings.Join(top.Keys, ",") != "name,quoted,count,nested" {
		t.Fatalf("top: kind %d line %d keys %v", top.Kind, top.Line, top.Keys)
	}
	cases := []struct {
		node   *Node
		kind   Kind
		text   string
		quoted bool
		line   int
	}{
		{top.Get("name"), Str, "value", false, 4},
		{top.Get("quoted"), Str, "1", true, 5},
		{top.Get("count"), Int, "42", false, 6},
		{top.Get("nested").Get("deep"), Str, "10.0.0.0/8", false, 8},
		{root.Get("last"), Str, "x", false, 10},
	}
	for _, c := range cases {
		if c.node == nil {
			t.Fatalf("missing node for %q", c.text)
		}
		if c.node.Kind != c.kind || c.node.Text != c.text || c.node.Quoted != c.quoted || c.node.Line != c.line {
			t.Errorf("node %q: got kind %d text %q quoted %v line %d, want %d %q %v %d", c.text, c.node.Kind,
				c.node.Text, c.node.Quoted, c.node.Line, c.kind, c.text, c.quoted, c.line)
		}
	}
	if n := top.Get("nested"); n.Kind != Map || n.Line != 7 {
		t.Errorf("nested: kind %d line %d, want a mapping on line 7", n.Kind, n.Line)
	}
}

func TestSubsetRejects(t *testing.T) {
	cases := []struct {
		name, doc string
		line      int
		kind      string
	}{
		{"tab", "a:\n\tb: c\n", 2, "tab"},
		{"carriage return", "a: b\r\n", 1, "carriage return"},
		{"nul", "a: b\x00\n", 1, "byte 0x00"},
		{"byte-order mark", "\xef\xbb\xbfa: b\n", 1, "byte 0xef"},
		{"non-ascii", "a: b\nc: \xc3\xa9\n", 2, "byte 0xc3"},
		{"line of spaces", "a: b\n   \nc: d\n", 2, "trailing space"},
		{"trailing space after a scalar", "a: b \n", 1, "trailing space"},
		{"trailing space after a comment line", "# c \na: b\n", 1, "trailing space"},
		{"trailing space after an inline comment", "a: b  # c \n", 1, "trailing space"},
		{"trailing space after a key that opens a mapping", "a: \n  b: c\n", 1, "trailing space"},
		{"odd indent", "a:\n   b: c\n", 2, "odd indent"},
		{"indent of 4", "a:\n    b: c\n", 2, "unexpected indent"},
		{"indented first entry", "  a: b\n", 1, "unexpected indent"},
		{"sequence item", "a:\n  - item\n", 2, "not a key"},
		{"flow mapping", "a: {a: b}\n", 1, "not a scalar"},
		{"flow sequence", "a: [a]\n", 1, "not a scalar"},
		{"anchor", "a: &a b\n", 1, "not a scalar"},
		{"alias", "a: *a\n", 1, "not a scalar"},
		{"merge key", "a:\n  <<: *a\n", 2, "not a key"},
		{"tag", "a: !!str x\n", 1, "not a scalar"},
		{"literal block", "a: |\n  text\n", 1, "not a scalar"},
		{"folded block", "a: >\n  text\n", 1, "not a scalar"},
		{"document start", "---\na: b\n", 1, "not a key"},
		{"document end", "a: b\n...\n", 2, "not a key"},
		{"directive", "%YAML 1.2\na: b\n", 1, "not a key"},
		{"single quotes", "a: 'single'\n", 1, "not a scalar"},
		{"escape", "a: \"a\\\"b\"\n", 1, "not a scalar"},
		{"upper case in quotes", "a: \"A\"\n", 1, "not a scalar"},
		{"no space after the colon", "key:value\n", 1, "not a key"},
		{"upper-case key", "Key: a\n", 1, "not a key"},
		{"key with a space", "my key: a\n", 1, "not a key"},
		{"duplicate key", "a: b\nc: d\na: e\n", 3, "duplicate key (first on line 1)"},
		{"no value and no children", "a:\nb: c\n", 1, "empty value"},
		{"child under a scalar", "a: b\n  c: d\n", 2, "child under a scalar"},
		{"continuation line", "a: b\n  c\n", 2, "not a key"},
		{"value yes", "a: yes\n", 1, "reserved word yes"},
		{"value on", "a: on\n", 1, "reserved word on"},
		{"value null", "a: null\n", 1, "reserved word null"},
		{"value tilde", "a: ~\n", 1, "not a scalar"},
		{"value 010", "a: 010\n", 1, "not a scalar"},
		{"value 1e3", "a: 1e3\n", 1, "not a scalar"},
		{"value 1.5", "a: 1.5\n", 1, "not a scalar"},
		{"value 0x10", "a: 0x10\n", 1, "not a scalar"},
		{"key on", "on: a\n", 1, "reserved word on"},
		{"empty file", "", 1, "empty document"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.doc))
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("got %v, want a syntax error on line %d", err, c.line)
			}
			if se.Line != c.line || se.Kind != c.kind {
				t.Errorf("got line %d %q, want line %d %q", se.Line, se.Kind, c.line, c.kind)
			}
		})
	}
}

func TestSubsetLongLine(t *testing.T) {
	doc := "#" + strings.Repeat("x", 100*1024) + "\na:\tb\n"
	r := Check([]byte(doc))
	if len(r.Findings) != 1 || r.Findings[0].Rule != "syntax" || r.Findings[0].Line != 2 {
		t.Fatalf("got %+v, want one syntax finding on line 2", r.Findings)
	}
}

func TestSubsetMessages(t *testing.T) {
	r := Check([]byte("a: b\nc: SECRETTOKEN\x1b\n"))
	if len(r.Findings) != 1 {
		t.Fatalf("got %+v, want one finding", r.Findings)
	}
	msg := FormatFinding("f.yaml", r.Findings[0])
	if strings.Contains(msg, "SECRETTOKEN") || strings.Contains(msg, "\x1b") {
		t.Errorf("message %q repeats text from the line", msg)
	}
	if want := "f.yaml:2: syntax: line 2, column 15: byte 0x1b"; msg != want {
		t.Errorf("got %q, want %q", msg, want)
	}
	r = Check([]byte("a: yes\n"))
	if len(r.Findings) != 1 || r.Findings[0].Message != "line 1, column 4: reserved word yes" {
		t.Errorf("got %+v, want reserved word yes on line 1", r.Findings)
	}
}

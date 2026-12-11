package yamlsub

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccepts(t *testing.T) {
	doc := "# a whole-line comment\n" +
		"top:  # an inline comment on a mapping\n" +
		"  name: Some words, (and) punctuation's  # an inline comment\n" +
		"  quoted: \"null\"\n" +
		"  colon: \"polycloud: \"\n" +
		"  empty: \"\"\n" +
		"  count: 42\n" +
		"  zero: 0\n" +
		"  url: http://example.com/a#b\n" +
		"  cidr: 10.0.0.0/8\n" +
		"  Name: aws\n" +
		"  homelab-services: x\n" +
		"  _under: y_z\n" +
		"  flag: true\n" +
		"  other: false\n" +
		"\n" +
		"deeper:\n" +
		"  - a\n" +
		"  - \"b\"  # quoted item\n" +
		"  - true\n" +
		"same:\n" +
		"- c\n" +
		"- false\n" +
		"items:\n" +
		"  - first: 1\n" +
		"    second: two\n" +
		"  - list:\n" +
		"      - x\n" +
		"  - compact:\n" +
		"    - w\n" +
		"  -   spaced: z\n" +
		"last: x\n"
	root, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if got := strings.Join(root.Keys, ","); got != "top,deeper,same,items,last" {
		t.Fatalf("root keys %q", got)
	}
	top := root.Get("top")
	if top.Kind != Map || top.Line != 2 {
		t.Fatalf("top: kind %d line %d, want a mapping on line 2", top.Kind, top.Line)
	}
	scalars := []struct {
		node   *Node
		kind   Kind
		text   string
		quoted bool
		line   int
	}{
		{top.Get("name"), Str, "Some words, (and) punctuation's", false, 3},
		{top.Get("quoted"), Str, "null", true, 4},
		{top.Get("colon"), Str, "polycloud: ", true, 5},
		{top.Get("empty"), Str, "", true, 6},
		{top.Get("count"), Int, "42", false, 7},
		{top.Get("zero"), Int, "0", false, 8},
		{top.Get("url"), Str, "http://example.com/a#b", false, 9},
		{top.Get("cidr"), Str, "10.0.0.0/8", false, 10},
		{top.Get("Name"), Str, "aws", false, 11},
		{top.Get("homelab-services"), Str, "x", false, 12},
		{top.Get("_under"), Str, "y_z", false, 13},
		{top.Get("flag"), Bool, "true", false, 14},
		{top.Get("other"), Bool, "false", false, 15},
		{root.Get("last"), Str, "x", false, 32},
	}
	for _, c := range scalars {
		if c.node == nil {
			t.Fatalf("missing node for %q", c.text)
		}
		if c.node.Kind != c.kind || c.node.Text != c.text || c.node.Quoted != c.quoted || c.node.Line != c.line {
			t.Errorf("node %q: got kind %d text %q quoted %v line %d, want %d %q %v %d", c.text, c.node.Kind,
				c.node.Text, c.node.Quoted, c.node.Line, c.kind, c.text, c.quoted, c.line)
		}
	}
	seqs := []struct {
		key   string
		kinds []Kind
		texts []string
	}{
		{"deeper", []Kind{Str, Str, Bool}, []string{"a", "b", "true"}},
		{"same", []Kind{Str, Bool}, []string{"c", "false"}},
	}
	for _, s := range seqs {
		n := root.Get(s.key)
		if n.Kind != Seq || len(n.Items) != len(s.kinds) {
			t.Fatalf("%s: kind %d with %d items", s.key, n.Kind, len(n.Items))
		}
		for i, it := range n.Items {
			if it.Kind != s.kinds[i] || it.Text != s.texts[i] {
				t.Errorf("%s[%d]: kind %d text %q, want %d %q", s.key, i, it.Kind, it.Text, s.kinds[i], s.texts[i])
			}
		}
	}
	items := root.Get("items")
	if items.Kind != Seq || len(items.Items) != 4 {
		t.Fatalf("items: kind %d with %d items", items.Kind, len(items.Items))
	}
	if m := items.Items[0]; m.Kind != Map || strings.Join(m.Keys, ",") != "first,second" || m.Line != 25 {
		t.Errorf("items[0]: %+v", m)
	}
	if l := items.Items[1].Get("list"); l == nil || l.Kind != Seq || len(l.Items) != 1 || l.Items[0].Text != "x" {
		t.Errorf("items[1].list: %+v", l)
	}
	if l := items.Items[2].Get("compact"); l == nil || l.Kind != Seq || len(l.Items) != 1 || l.Items[0].Text != "w" {
		t.Errorf("items[2].compact: %+v", l)
	}
	if v := items.Items[3].Get("spaced"); v == nil || v.Text != "z" {
		t.Errorf("items[3].spaced: %+v", v)
	}
}

// TestRealFiles parses the repository's own files that the cost report reads, or that share their rules.
func TestRealFiles(t *testing.T) {
	repo := "../../../../"
	paths := []string{
		"contracts/sites.yaml",
		"contracts/tenants.yaml",
		"contracts/cost-policy.yaml",
		"infra/modules/naming/rules.yaml",
	}
	for _, pattern := range []string{"contracts/examples/accounts/*.yaml", "contracts/examples/runs/*.yaml"} {
		matches, err := filepath.Glob(filepath.Join(repo, pattern))
		if err != nil || len(matches) == 0 {
			t.Fatalf("glob %s: %v, %d matches", pattern, err, len(matches))
		}
		for _, m := range matches {
			rel, _ := filepath.Rel(repo, m)
			paths = append(paths, rel)
		}
	}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(repo, p))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Parse(data); err != nil {
				t.Fatalf("Parse: %v", err)
			}
		})
	}
}

func TestRejects(t *testing.T) {
	cases := []struct {
		name, doc string
		line      int
		problem   string
	}{
		{"empty file", "", 1, "empty document"},
		{"only comments", "# c\n\n", 1, "empty document"},
		{"tab", "a: 1\nb:\tx\n", 2, "tab"},
		{"carriage return", "a: 1\r\n", 1, "carriage return"},
		{"NUL", "a: 1\nb: \x00\n", 2, "not printable ASCII"},
		{"byte-order mark", "\xef\xbb\xbfa: 1\n", 1, "not printable ASCII"},
		{"non-ASCII", "a: caf\xc3\xa9\n", 1, "not printable ASCII"},
		{"trailing space", "a: 1\nb: 2 \n", 2, "trailing space"},
		{"blank line of spaces", "a: 1\n  \n", 2, "trailing space"},
		{"top-level sequence", "- a\n", 1, "the document is not a mapping"},
		{"indented first line", "  a: 1\n", 1, "unexpected indent"},
		{"document start", "---\na: 1\n", 1, "not a key"},
		{"document end", "a: 1\n...\n", 2, "not a key"},
		{"directive", "%YAML 1.2\na: 1\n", 1, "not a key"},
		{"no space after colon", "a:1\n", 1, "not a key"},
		{"bad key", "a b: 1\n", 1, "not a key"},
		{"quoted key", "\"a\": 1\n", 1, "not a key"},
		{"key starting with a digit", "1a: 1\n", 1, "not a key"},
		{"key YAML reads as a boolean", "on: 1\n", 1, "a key YAML could read as another type"},
		{"key YAML reads as null", "null: 1\n", 1, "a key YAML could read as another type"},
		{"repeated key", "a: 1\nb: 2\na: 3\n", 3, "repeated key"},
		{"key without value or children", "a:\nb: 1\n", 1, "a key with neither a value nor children"},
		{"last key without value", "a: 1\nb:\n", 2, "a key with neither a value nor children"},
		{"child under a scalar", "a: 1\n  b: 2\n", 2, "a child under a scalar"},
		{"child under a sequence scalar", "a:\n  - x\n    y: 1\n", 3, "a child under a scalar"},
		{"siblings at two indents", "a:\n    b: 1\n  c: 2\n", 3, "unexpected indent"},
		{"sequence at two indents", "a:\n  - x\n - y\n", 3, "unexpected indent"},
		{"item where a key is expected", "a: 1\n- x\n", 2, "a sequence item where a key is expected"},
		{"item with no value", "a:\n  -\n", 2, "a sequence item with no value"},
		{"item with only a comment", "a:\n  - # c\n", 2, "a sequence item with no value"},
		{"nested sequence", "a:\n  - - x\n", 2, "a scalar that starts with an indicator"},
		{"flow sequence", "a: [1, 2]\n", 1, "a scalar that starts with an indicator"},
		{"flow mapping", "a: {b: 1}\n", 1, "a scalar that starts with an indicator"},
		{"anchor", "a: &x 1\n", 1, "a scalar that starts with an indicator"},
		{"alias", "a: *x\n", 1, "a scalar that starts with an indicator"},
		{"tag", "a: !!str 1\n", 1, "a scalar that starts with an indicator"},
		{"literal block scalar", "a: |\n  x\n", 1, "a scalar that starts with an indicator"},
		{"folded block scalar", "a: >\n  x\n", 1, "a scalar that starts with an indicator"},
		{"single quotes", "a: 'x'\n", 1, "a scalar that starts with an indicator"},
		{"plain starting with a percent sign", "a: %x\n", 1, "a scalar that starts with an indicator"},
		{"plain starting with an at sign", "a: @x\n", 1, "a scalar that starts with an indicator"},
		{"plain starting with a backtick", "a: `x\n", 1, "a scalar that starts with an indicator"},
		{"negative number", "a: -1\n", 1, "a scalar that starts with an indicator"},
		{"colon and space in plain", "a: b: c\n", 1, "a colon and space in a plain scalar"},
		{"colon at the end of plain", "a: b:\n", 1, "a colon and space in a plain scalar"},
		{"backslash in quotes", "a: \"x\\n\"\n", 1, "a backslash in a quoted scalar"},
		{"unterminated quotes", "a: \"x\n", 1, "an unterminated quoted scalar"},
		{"text after quotes", "a: \"x\"y\n", 1, "text after a quoted scalar"},
		{"comment after quotes without a space", "a: \"x\"#c\n", 1, "text after a quoted scalar"},
		{"True", "a: True\n", 1, "a plain scalar YAML could read as another type"},
		{"TRUE", "a: TRUE\n", 1, "a plain scalar YAML could read as another type"},
		{"yes", "a: yes\n", 1, "a plain scalar YAML could read as another type"},
		{"no", "a: no\n", 1, "a plain scalar YAML could read as another type"},
		{"on", "a: on\n", 1, "a plain scalar YAML could read as another type"},
		{"off", "a: off\n", 1, "a plain scalar YAML could read as another type"},
		{"y", "a: y\n", 1, "a plain scalar YAML could read as another type"},
		{"n", "a:\n  - n\n", 2, "a plain scalar YAML could read as another type"},
		{"null", "a: null\n", 1, "a plain scalar YAML could read as another type"},
		{"tilde", "a: ~\n", 1, "a plain scalar YAML could read as another type"},
		{"octal", "a: 010\n", 1, "a plain scalar YAML could read as another type"},
		{"exponent", "a: 1e3\n", 1, "a plain scalar YAML could read as another type"},
		{"float", "a: 1.5\n", 1, "a plain scalar YAML could read as another type"},
		{"hexadecimal", "a: 0x10\n", 1, "a plain scalar YAML could read as another type"},
		{"base 60", "a: 1:30\n", 1, "a plain scalar YAML could read as another type"},
		{"underscores", "a: 1_000\n", 1, "a plain scalar YAML could read as another type"},
		{"infinity", "a: .inf\n", 1, "a plain scalar YAML could read as another type"},
		{"timestamp", "a: 2026-12-15T18:00:00Z\n", 1, "a plain scalar YAML could read as another type"},
		{"date", "a: 2026-12-15\n", 1, "a plain scalar YAML could read as another type"},
		{"merge", "a: <<\n", 1, "a plain scalar YAML could read as another type"},
		{"too large", "a: " + strings.Repeat("x", MaxSize) + "\n", 1, "file too large"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.doc))
			var se *SyntaxError
			if !errors.As(err, &se) {
				t.Fatalf("got %v, want a *SyntaxError", err)
			}
			if se.Line != c.line || se.Problem != c.problem {
				t.Errorf("got line %d %q, want line %d %q", se.Line, se.Problem, c.line, c.problem)
			}
		})
	}
}

// TestMessagesHoldNoText checks that an error names the line and a fixed problem, never the file's text.
func TestMessagesHoldNoText(t *testing.T) {
	_, err := Parse([]byte("a: 1\nsecret-value: \"x\"y\n"))
	if err == nil || strings.Contains(err.Error(), "secret-value") || err.Error() != "line 2: text after a quoted scalar" {
		t.Fatalf("got %v", err)
	}
}

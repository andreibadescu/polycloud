package plancheck

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot is the repository, from the module's directory.
const repoRoot = "../.."

func TestYAMLAccepts(t *testing.T) {
	doc := "# a whole-line comment\n" +
		"#\n" +
		"top:  # a comment after a key\n" +
		"  plain: words, commas (and parentheses)  # an inline comment\n" +
		"  quoted: \"a: b # c 'd' [e] && f\"\n" +
		"  cidr: 10.0.0.0/8\n" +
		"  count: 42\n" +
		"  zero: 0\n" +
		"  yes_flag: true\n" +
		"  no_flag: false\n" +
		"  nothing: null\n" +
		"  deeper:\n" +
		"    deepest:\n" +
		"      leaf: x\n" +
		"list:\n" +
		"  - first\n" +
		"  - key: v  # a comment\n" +
		"    other: \"\"\n" +
		"    nested:\n" +
		"      inner: w\n" +
		"    items:\n" +
		"      - u\n" +
		"      - k: z\n" +
		"        more:\n" +
		"          - 7\n" +
		"\n" +
		"last: \"1\"\n"
	root, err := parseYAML([]byte(doc))
	if err != nil {
		t.Fatalf("parseYAML: %v", err)
	}
	if got := strings.Join(root.Keys, ","); root.Kind != KindMap || got != "top,list,last" || root.Line != 0 {
		t.Fatalf("root: kind %d keys %q line %d, want a mapping top,list,last on line 0", root.Kind, got, root.Line)
	}
	top := root.get("top")
	if got := strings.Join(top.Keys, ","); top.Kind != KindMap || top.Line != 3 ||
		got != "plain,quoted,cidr,count,zero,yes_flag,no_flag,nothing,deeper" {
		t.Fatalf("top: kind %d line %d keys %q", top.Kind, top.Line, got)
	}
	list := root.get("list")
	if list.Kind != KindSeq || len(list.Items) != 2 || list.Line != 15 {
		t.Fatalf("list: kind %d, %d items, line %d; want a sequence of 2 on line 15", list.Kind, len(list.Items),
			list.Line)
	}
	item := list.Items[1]
	items := item.get("items")
	cases := []struct {
		name      string
		n         *Node
		kind      Kind
		str       string
		i         int64
		b         bool
		line, col int
	}{
		{"plain", top.get("plain"), KindStr, "words, commas (and parentheses)", 0, false, 4, 3},
		{"quoted", top.get("quoted"), KindStr, "a: b # c 'd' [e] && f", 0, false, 5, 3},
		{"cidr", top.get("cidr"), KindStr, "10.0.0.0/8", 0, false, 6, 3},
		{"count", top.get("count"), KindInt, "", 42, false, 7, 3},
		{"zero", top.get("zero"), KindInt, "", 0, false, 8, 3},
		{"true", top.get("yes_flag"), KindBool, "", 0, true, 9, 3},
		{"false", top.get("no_flag"), KindBool, "", 0, false, 10, 3},
		{"null", top.get("nothing"), KindNull, "", 0, false, 11, 3},
		{"deeper", top.get("deeper"), KindMap, "", 0, false, 12, 3},
		{"deepest", top.get("deeper").get("deepest"), KindMap, "", 0, false, 13, 5},
		{"leaf", top.get("deeper").get("deepest").get("leaf"), KindStr, "x", 0, false, 14, 7},
		{"first", list.Items[0], KindStr, "first", 0, false, 16, 3},
		{"item", item, KindMap, "", 0, false, 17, 3},
		{"key", item.get("key"), KindStr, "v", 0, false, 17, 5},
		{"empty", item.get("other"), KindStr, "", 0, false, 18, 5},
		{"nested", item.get("nested"), KindMap, "", 0, false, 19, 5},
		{"inner", item.get("nested").get("inner"), KindStr, "w", 0, false, 20, 7},
		{"items", items, KindSeq, "", 0, false, 21, 5},
		{"u", items.Items[0], KindStr, "u", 0, false, 22, 7},
		{"k", items.Items[1].get("k"), KindStr, "z", 0, false, 23, 9},
		{"more", items.Items[1].get("more"), KindSeq, "", 0, false, 24, 9},
		{"7", items.Items[1].get("more").Items[0], KindInt, "", 7, false, 25, 11},
		{"last", root.get("last"), KindStr, "1", 0, false, 27, 1},
	}
	for _, c := range cases {
		if c.n == nil {
			t.Errorf("%s: missing", c.name)
			continue
		}
		if c.n.Kind != c.kind || c.n.Str != c.str || c.n.Int != c.i || c.n.Bool != c.b || c.n.Line != c.line ||
			c.n.Col != c.col {
			t.Errorf("%s: kind %d str %q int %d bool %v at %d:%d; want %d %q %d %v at %d:%d", c.name, c.n.Kind,
				c.n.Str, c.n.Int, c.n.Bool, c.n.Line, c.n.Col, c.kind, c.str, c.i, c.b, c.line, c.col)
		}
	}
	if got := strings.Join(item.Keys, ","); got != "key,other,nested,items" {
		t.Errorf("item keys %q, want key,other,nested,items", got)
	}
}

// nested is a document of levels mappings nested in each other: levels-1 keys opening a block, then a scalar.
func nested(levels int) string {
	var b strings.Builder
	for i := 0; i < levels-1; i++ {
		b.WriteString(strings.Repeat("  ", i) + "a:\n")
	}
	b.WriteString(strings.Repeat("  ", levels-1) + "a: x\n")
	return b.String()
}

// nestedItems is "a:" over seven levels of "- k:" items, then last: each item's sequence and its mapping are a level
// each, so the seventh item's nested sequence is level 16.
func nestedItems(last string) string {
	doc := "a:\n"
	for j := 0; j < 7; j++ {
		doc += strings.Repeat(" ", 2+4*j) + "- k:\n"
	}
	return doc + strings.Repeat(" ", 30) + last + "\n"
}

func TestYAMLDepth(t *testing.T) {
	if _, err := parseYAML([]byte(nested(16))); err != nil {
		t.Errorf("16 levels of mappings: %v, want accepted", err)
	}
	if _, err := parseYAML([]byte(nestedItems("- x"))); err != nil {
		t.Errorf("16 levels with sequences: %v, want accepted", err)
	}
	_, err := parseYAML([]byte(nestedItems("- k: x")))
	if want := "line 9, column 31: nested deeper than 16 levels"; err == nil || err.Error() != want {
		t.Errorf("17 levels with sequences: %v, want %s", err, want)
	}
}

func TestYAMLRejects(t *testing.T) {
	cases := []struct {
		name, doc string
		line, col int
		kind      string
	}{
		{"tab", "a: x\n\tb: w\n", 2, 1, "tab"},
		{"CR", "a: x\r\n", 1, 5, "carriage return"},
		{"NUL", "a: x\x00\n", 1, 5, "NUL"},
		{"byte-order mark", "\xef\xbb\xbfa: x\n", 1, 1, "byte-order mark"},
		{"invalid UTF-8", "a: \"x\xff\"\n", 1, 6, "invalid UTF-8"},
		{"a C1 control", "a: \"x\u0085\"\n", 1, 6, "control character"},
		{"a line separator", "a: \"x\u2028\"\n", 1, 6, "control character"},
		{"a line of spaces", "a: x\n  \nb: w\n", 2, 1, "trailing space"},
		{"trailing space after a scalar", "a: x \n", 1, 5, "trailing space"},
		{"trailing space after a comment", "a: x  # c \n", 1, 10, "trailing space"},
		{"trailing space after a key", "a: \n  b: x\n", 1, 3, "trailing space"},
		{"odd indent", "a:\n   b: x\n", 2, 4, "odd indent"},
		{"indent of plus four", "a:\n    b: x\n", 2, 5, "unexpected indent"},
		{"indented first entry", "  a: x\n", 1, 3, "unexpected indent"},
		{"[a]", "a: [a]\n", 1, 4, "flow collection"},
		{"{a: b}", "a: {a: b}\n", 1, 4, "flow collection"},
		{"&a", "a: &a x\n", 1, 4, "anchor"},
		{"*a", "a: *a\n", 1, 4, "alias"},
		{"<<: *a", "a: x\n<<: *a\n", 2, 1, "merge key"},
		{"!!str x", "a: !!str x\n", 1, 4, "tag"},
		{"|", "a: |\n  x\n", 1, 4, "block scalar"},
		{">", "a: >\n  x\n", 1, 4, "block scalar"},
		{"---", "---\na: x\n", 1, 1, "document marker"},
		{"...", "a: x\n...\n", 2, 1, "document marker"},
		{"%YAML 1.2", "%YAML 1.2\na: x\n", 1, 1, "directive"},
		{"'single'", "a: 'single'\n", 1, 4, "single quote"},
		{`"a\"b"`, "a: \"a\\\"b\"\n", 1, 6, "backslash"},
		{"key:value", "key:value\n", 1, 4, "no space after a colon"},
		{"my key: a", "my key: a\n", 1, 1, "invalid key"},
		{"duplicate key", "a: x\nb: w\na: z\n", 3, 1, "duplicate key"},
		{"empty value", "a:\nb: x\n", 1, 3, "empty value"},
		{"empty value at the end", "a: x\nb:\n", 2, 3, "empty value"},
		{"- - x", "a:\n  - - x\n", 2, 5, "sequence in a sequence"},
		{"a child under a scalar", "a: x\n  b: w\n", 2, 3, "child under a scalar"},
		{"a child under a scalar item", "a:\n  - x\n    w: z\n", 3, 5, "child under a scalar"},
		{"mixed block", "a:\n  b: x\n  - w\n", 3, 3, "mapping and sequence entries in one block"},
		{"yes", "a: yes\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"On", "a: On\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"~", "a: ~\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"NULL", "a: NULL\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"+1", "a: +1\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"1_000", "a: 1_000\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"010", "a: 010\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"0x1F", "a: 0x1F\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"1.5", "a: 1.5\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"1e3", "a: 1e3\n", 1, 4, "ambiguous plain scalar; quote it"},
		{".inf", "a: .inf\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"1:30", "a: 1:30\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"2026-12-15", "a: 2026-12-15\n", 1, 4, "ambiguous plain scalar; quote it"},
		{"an item yes", "a:\n  - yes\n", 2, 5, "ambiguous plain scalar; quote it"},
		{"a reserved key", "True: x\n", 1, 1, "reserved word as a key"},
		{"a plain scalar starting -x", "a: -x\n", 1, 4, "plain scalar starts with an indicator"},
		{"a plain scalar holding ': '", "a: b: c\n", 1, 5, "plain scalar holds a colon and a space"},
		{"a plain scalar ending with ':'", "a: b:\n", 1, 5, "plain scalar ends with a colon"},
		{"a backslash in a plain scalar", "a: b\\c\n", 1, 5, "backslash"},
		{"an unterminated quote", "a: \"b\n", 1, 4, "unterminated quoted scalar"},
		{"text after a quote", "a: \"b\" c\n", 1, 7, "text after a quoted scalar"},
		{"an integer out of range", "a: 9223372036854775808\n", 1, 4, "integer out of range"},
		{"a dash alone", "a:\n  -\n", 2, 3, "empty value"},
		{"two spaces after a dash", "a:\n  -  x\n", 2, 5, "unexpected indent"},
		{"an empty document", "# only a comment\n", 1, 1, "empty document"},
		{"17 levels of nesting", nested(17), 17, 33, "nested deeper than 16 levels"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := parseYAML([]byte(c.doc))
			var ye *YAMLError
			if !errors.As(err, &ye) {
				t.Fatalf("got %v, want line %d, column %d: %s", err, c.line, c.col, c.kind)
			}
			if ye.Line != c.line || ye.Col != c.col || ye.Kind != c.kind {
				t.Errorf("got %v, want line %d, column %d: %s", ye, c.line, c.col, c.kind)
			}
		})
	}
}

func TestYAMLRealFiles(t *testing.T) {
	files := []string{
		"contracts/sites.yaml", "contracts/tenants.yaml", "contracts/cost-policy.yaml",
		"contracts/tag-examples.yaml", "infra/modules/naming/rules.yaml",
	}
	for _, dir := range []string{"contracts/examples/runs", "contracts/examples/accounts", "contracts/examples/stacks",
		"contracts/accounts"} {
		matches, err := filepath.Glob(filepath.Join(repoRoot, dir, "*"))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range matches {
			rel, err := filepath.Rel(repoRoot, m)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	if len(files) < 5+13 {
		t.Fatalf("found %d files, want the 5 contracts and the 13 examples at least", len(files))
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(repoRoot, f))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := parseYAML(data); err != nil {
				t.Errorf("parseYAML: %v", err)
			}
		})
	}
}

package yamlsubset

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
)

// TestCommittedFiles parses every committed YAML file the core reads or tests with (docs/plans/cleanup-core.md 3.6).
func TestCommittedFiles(t *testing.T) {
	root, err := reporoot.FromWorkingDirectory()
	if err != nil {
		t.Fatal(err)
	}
	files := []string{
		"contracts/cost-policy.yaml",
		"contracts/sites.yaml",
		"contracts/tenants.yaml",
		"contracts/tag-examples.yaml",
		"infra/modules/naming/rules.yaml",
	}
	for _, dir := range []string{
		"contracts/examples",
		"infra/modules/naming/testdata/invalid",
		"tools/cleanup/core/testdata/invalid/cleanup",
		"tools/cleanup/core/testdata/invalid/cleanup-semantic",
	} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(path, ".yaml") {
				rel, _ := filepath.Rel(root, path)
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(root, f))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Parse(data); err != nil {
				t.Errorf("%s: %v", f, err)
			}
		})
	}
	for _, dir := range []string{"contracts/examples/cleanup", "infra/modules/naming/testdata/invalid/runs"} {
		found := false
		for _, f := range files {
			found = found || strings.HasPrefix(f, dir+"/")
		}
		if !found {
			t.Errorf("no YAML file found under %s", dir)
		}
	}
}

func TestTree(t *testing.T) {
	doc := strings.Join([]string{
		"# A header comment.",
		"version: 1",
		"name: Shared platform services, omitted from names  # a comment",
		"quoted: \"a: b # c [d]\"",
		"empty: \"\"",
		"on_key: \"On\"",
		"flags:",
		"  yes_please: true",
		"  nope: false",
		"  nothing: null",
		"cidr: 10.0.0.0/8",
		"why: 30 February",
		"big: 9007199254740992",
		"list:",
		"  - 25",
		"  - plain",
		"  # an indented comment",
		"  - \"quoted\"",
		"items:",
		"  - key: project",
		"    value: polycloud",
		"  - pairs:",
		"      project: polycloud",
		"      updatedBy: null",
		"    why: stack missing",
		"nested:",
		"  child:",
		"    leaf: x",
		"",
	}, "\n")
	n, err := Parse([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"version": int64(1),
		"name":    "Shared platform services, omitted from names",
		"quoted":  "a: b # c [d]",
		"empty":   "",
		"on_key":  "On",
		"flags":   map[string]any{"yes_please": true, "nope": false, "nothing": nil},
		"cidr":    "10.0.0.0/8",
		"why":     "30 February",
		"big":     int64(9007199254740992),
		"list":    []any{int64(25), "plain", "quoted"},
		"items": []any{
			map[string]any{"key": "project", "value": "polycloud"},
			map[string]any{"pairs": map[string]any{"project": "polycloud", "updatedBy": nil}, "why": "stack missing"},
		},
		"nested": map[string]any{"child": map[string]any{"leaf": "x"}},
	}
	if got := n.Value(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}
	wantKeys := []string{"version", "name", "quoted", "empty", "on_key", "flags", "cidr", "why", "big", "list", "items", "nested"}
	if !reflect.DeepEqual(n.Keys, wantKeys) {
		t.Errorf("keys %v, want %v", n.Keys, wantKeys)
	}
	if l := n.Get("items").Items[1].Get("pairs").Line; l != 22 {
		t.Errorf("pairs on line %d, want 22", l)
	}
	if l := n.Get("list").Items[2].Line; l != 18 {
		t.Errorf("third item on line %d, want 18", l)
	}
}

func TestErrors(t *testing.T) {
	cases := []struct {
		name, doc, want string
	}{
		{"tab", "a: 1\nb:\t2\n", "line 2, column 3: tab"},
		{"carriage_return", "a: 1\r\n", "line 1, column 5: carriage return"},
		{"nul", "a: \x00\n", "line 1, column 4: byte 0x00"},
		{"byte_order_mark", "\xef\xbb\xbfa: 1\n", "line 1, column 1: byte 0xef"},
		{"non_ascii", "a: caf\xc3\xa9\n", "line 1, column 7: byte 0xc3"},
		{"trailing_space", "a: 1 \n", "line 1, column 5: trailing space"},
		{"line_of_spaces", "a: 1\n   \nb: 2\n", "line 2, column 1: trailing space"},
		{"odd_indent", "a:\n   b: 1\n", "line 2, column 1: odd indent"},
		{"first_line_indented", "  a: 1\n", "line 1, column 3: unexpected indent"},
		{"child_too_deep", "a:\n    b: 1\n", "line 2, column 5: unexpected indent"},
		{"item_child_too_deep", "a:\n  - b:\n        c: 1\n", "line 3, column 9: unexpected indent"},
		{"key_in_sequence", "a:\n  - x\n  b: 1\n", "line 3, column 3: unexpected indent"},
		{"two_spaces_after_dash", "a:\n  -  x\n", "line 2, column 5: unexpected indent"},
		{"root_sequence", "- a\n", "line 1, column 1: not a key"},
		{"no_colon", "a: 1\nplain words\n", "line 2, column 1: not a key"},
		{"no_space_after_colon", "a:1\n", "line 1, column 1: not a key"},
		{"quoted_key", "\"a\": 1\n", "line 1, column 1: not a key"},
		{"dash_in_mapping", "a:\n  b: 1\n  - c\n", "line 3, column 3: not a key"},
		{"leading_dash_value", "a: -x\n", "line 1, column 4: not a scalar"},
		{"float", "a: 1.5\n", "line 1, column 4: not a scalar"},
		{"leading_zero", "a: 012\n", "line 1, column 4: not a scalar"},
		{"date", "a: 2026-12-15\n", "line 1, column 4: not a scalar"},
		{"over_2_53", "a: 9007199254740993\n", "line 1, column 4: not a scalar"},
		{"single_quoted", "a: 'b'\n", "line 1, column 4: not a scalar"},
		{"flow_sequence", "a: [b]\n", "line 1, column 4: not a scalar"},
		{"flow_mapping", "a: {b: 1}\n", "line 1, column 4: not a scalar"},
		{"colon_space", "a: b: c\n", "line 1, column 4: not a scalar"},
		{"ends_in_colon_item", "a:\n  - x\n  - b c:\n", "line 3, column 5: not a scalar"},
		{"backslash_quoted", "a: \"b\\n\"\n", "line 1, column 4: not a scalar"},
		{"backslash_plain", "a: b\\c\n", "line 1, column 4: not a scalar"},
		{"unterminated_quote", "a: \"b\n", "line 1, column 4: not a scalar"},
		{"text_after_quote", "a: \"b\" c\n", "line 1, column 4: not a scalar"},
		{"anchor", "a: &x b\n", "line 1, column 4: not a scalar"},
		{"alias", "a: *x\n", "line 1, column 4: not a scalar"},
		{"tag", "a: !str b\n", "line 1, column 4: not a scalar"},
		{"block_scalar", "a: |\n  b\n", "line 1, column 4: not a scalar"},
		{"tilde", "a: ~\n", "line 1, column 4: not a scalar"},
		{"digits_without_letters", "a: 30 2\n", "line 1, column 4: not a scalar"},
		{"nested_sequence", "a:\n  - - b\n", "line 2, column 5: not a scalar"},
		{"duplicate_key", "a: 1\nb: 2\na: 3\n", "line 3, column 1: duplicate key (first on line 1)"},
		{"duplicate_item_key", "a:\n  - b: 1\n    b: 2\n", "line 3, column 5: duplicate key (first on line 2)"},
		{"empty_value_end", "a: 1\nb:\n", "line 2, column 3: empty value"},
		{"empty_value_sibling", "a:\nb: 1\n", "line 1, column 3: empty value"},
		{"empty_value_sequence_at_same_indent", "a:\n- b\n", "line 1, column 3: empty value"},
		{"empty_item", "a:\n  -\n", "line 2, column 3: empty value"},
		{"empty_item_comment", "a:\n  - # c\n", "line 2, column 3: empty value"},
		{"empty_item_key", "a:\n  - b:\n    c: 1\n", "line 2, column 7: empty value"},
		{"empty_document", "# only a comment\n", "line 1, column 1: empty value"},
		{"child_under_scalar", "a: 1\n  b: 2\n", "line 2, column 3: child under a scalar"},
		{"child_under_scalar_item", "a:\n  - b\n    - c\n", "line 3, column 5: child under a scalar"},
		{"mixed_sequence", "a:\n  - b\n  - c: 1\n", "line 3, column 3: mixed sequence"},
		{"mixed_sequence_map_first", "a:\n  - c: 1\n  - b\n", "line 3, column 3: mixed sequence"},
		{"reserved_key", "on: 1\n", "line 1, column 1: reserved word on"},
		{"reserved_key_case", "NULL: 1\n", "line 1, column 1: reserved word NULL"},
		{"reserved_key_item", "a:\n  - Off: 1\n", "line 2, column 5: reserved word Off"},
		{"reserved_value_yes", "a: yes\n", "line 1, column 4: reserved word yes"},
		{"reserved_value_n", "a: n\n", "line 1, column 4: reserved word n"},
		{"reserved_value_case", "a: True\n", "line 1, column 4: reserved word True"},
		{"reserved_item", "a:\n  - ON\n", "line 2, column 5: reserved word ON"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.doc))
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want %s", err, c.want)
			}
			if e.Error() != c.want {
				t.Errorf("got %q, want %q", e.Error(), c.want)
			}
		})
	}
}

// TestErrorHoldsNoLineText checks that an error never repeats the line's text.
func TestErrorHoldsNoLineText(t *testing.T) {
	for _, doc := range []string{"a: secret-value: x\n", "secret value\n", "a: \"secret\" value\n", "a: 1\na: secret\n"} {
		_, err := Parse([]byte(doc))
		if err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q gave %v", doc, err)
		}
	}
}

func TestTooLarge(t *testing.T) {
	data := []byte("a: " + strings.Repeat("x", MaxSize) + "\n")
	if _, err := Parse(data); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v, want ErrTooLarge", err)
	}
	ok := []byte("a: " + strings.Repeat("x", MaxSize-4) + "\n")
	if _, err := Parse(ok); err != nil {
		t.Errorf("a file of exactly 1 MiB gave %v", err)
	}
}

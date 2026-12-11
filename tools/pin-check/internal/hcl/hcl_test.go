package hcl

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func mustParse(t *testing.T, src string) *Body {
	t.Helper()
	b, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return b
}

// TestStructure reads a module like the infra image's sample: blocks with labels, nested blocks, attributes whose
// values span lines, comments of all three kinds, and one-line blocks.
func TestStructure(t *testing.T) {
	src := `# a comment
terraform {
  required_version = "1.17.3" // why

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "6.74.0"
    }
  }
}

/* a comment
   over lines */
variable "name" {
  validation {
    condition     = can(regex("^[a-z0-9-]{3,63}$", var.name))
    error_message = "100% \"quoted\""
  }
}

variable "empty" {}
locals { n = [for i in range(3) : i * 2] }
resource aws_s3_bucket "b" {
  tags = {
    stack = "sample"
  }
}
`
	b := mustParse(t, src)
	var got []string
	for _, it := range b.Items {
		got = append(got, it.Name+" "+strings.Join(it.Labels, ",")+" "+strconv.Itoa(it.Line))
	}
	want := []string{"terraform  2", "variable name 15", "variable empty 22", "locals  23", "resource aws_s3_bucket,b 24"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("items %q", got)
	}
	tf := b.Items[0].Body.Items
	if v, ok := tf[0].Expr.Literal(); !ok || v != "1.17.3" || tf[0].Line != 3 {
		t.Errorf("required_version %q %v line %d", v, ok, tf[0].Line)
	}
	entry := tf[1].Body.Items[0]
	items, ok := entry.Expr.Object()
	if !ok || len(items) != 2 || items[0].Key != "source" || items[1].Key != "version" || items[1].Line != 8 {
		t.Fatalf("entry %+v %v", items, ok)
	}
	if v, _ := items[1].Value.Literal(); v != "6.74.0" {
		t.Errorf("version %q", v)
	}
	msg := b.Items[1].Body.Items[0].Body.Items[1]
	if v, ok := msg.Expr.Literal(); !ok || v != `100% "quoted"` {
		t.Errorf("error_message %q %v", v, ok)
	}
	if n := b.Items[3].Body.Items; len(n) != 1 || n[0].Name != "n" {
		t.Errorf("one-line block %+v", n)
	}
}

// TestTemplatesAndHeredocs: a template makes a string no literal, $${ is a literal ${, escapes decode, and a
// heredoc ends only at its marker on a line that doesn't start inside a template.
func TestTemplatesAndHeredocs(t *testing.T) {
	src := `a = "1.17.${var.patch}"
b = "$${x} %%{y}"
c = "6.74\u002e0\t"
d = "${"}"}"
e = <<EOT
${
EOT
}
EOT
f = <<-EOT
    text
    EOT
g = "after"
`
	b := mustParse(t, src)
	lit := func(i int) (string, bool) { return b.Items[i].Expr.Literal() }
	if _, ok := lit(0); ok {
		t.Error("a template is a literal")
	}
	if v, ok := lit(1); !ok || v != "${x} %{y}" {
		t.Errorf("escaped templates %q %v", v, ok)
	}
	if v, ok := lit(2); !ok || v != "6.74.0\t" {
		t.Errorf("escapes %q %v", v, ok)
	}
	if _, ok := lit(3); ok || len(b.Items[3].Expr.Toks) != 1 {
		t.Errorf("nested string in a template: %+v", b.Items[3].Expr.Toks)
	}
	if tok := b.Items[4].Expr.Toks; len(tok) != 1 || tok[0].Kind != Heredoc || !tok[0].Template {
		t.Errorf("heredoc %+v", tok)
	}
	if g := b.Items[6]; g.Name != "g" || g.Line != 13 {
		t.Errorf("after the heredocs: %s at %d", g.Name, g.Line)
	}
}

func TestListAndObject(t *testing.T) {
	b := mustParse(t, `h = [
  "h1:a",
  "zh:b",
]
one = ["x"]
nolist = ["x" "y"]
notlit = ["x", var.y]
o = { a = "1", "b" : "2"
  c = [x.y] }
dup = { a = "1",, b = "2" }
bad = { (k) = "1" }
`)
	if l, ok := b.Items[0].Expr.List(); !ok || !reflect.DeepEqual(l, []string{"h1:a", "zh:b"}) {
		t.Errorf("list %q %v", l, ok)
	}
	if l, ok := b.Items[1].Expr.List(); !ok || len(l) != 1 {
		t.Errorf("one %q %v", l, ok)
	}
	for _, i := range []int{2, 3} {
		if _, ok := b.Items[i].Expr.List(); ok {
			t.Errorf("%s read as a list", b.Items[i].Name)
		}
	}
	items, ok := b.Items[4].Expr.Object()
	if !ok || len(items) != 3 || items[1].Key != "b" || items[2].Key != "c" || items[2].Line != 9 {
		t.Fatalf("object %+v %v", items, ok)
	}
	if _, ok := items[2].Value.Literal(); ok {
		t.Error("a reference list is a literal")
	}
	for _, i := range []int{5, 6} {
		if _, ok := b.Items[i].Expr.Object(); ok {
			t.Errorf("%s read as an object", b.Items[i].Name)
		}
	}
}

// TestErrors: whatever pin-check can't read with certainty is an error at its line.
func TestErrors(t *testing.T) {
	cases := []struct {
		src  string
		line int
		why  string
	}{
		{"a = \"x\n", 1, "doesn't close on its line"},
		{"a = \"x", 1, "doesn't close"},
		{"a {\n  b = 1\n", 3, "block that doesn't close"},
		{"}\n", 1, "outside any block"},
		{"a {\n  b = 1 }\n", 2, "no newline after an attribute"},
		{"a {} b = 1\n", 1, "no newline after a block"},
		{"a = 1 @\n", 1, "character"},
		{"a = <<EOT\nx\n", 1, "closing EOT"},
		{"a = <<EOT x\nEOT\n", 1, "doesn't start a heredoc"},
		{"a = \"\\q\"\n", 1, "escape"},
		{"a = (1]\n", 1, "don't match"},
		{"a = [1,\n2\n", 1, "doesn't close"},
		{"a { b = 1, c = 2 }\n", 1, "comma"},
		{"a { b {} }\n", 1, "at most one attribute"},
		{"/* x\n", 1, "comment"},
		{"a = \"${x", 1, "template"},
		{"\"a\" = 1\n", 1, "neither"},
		{"a = \n", 1, "without a value"},
		{"a b c\n", 1, "neither an attribute nor a block"},
		{"x = 1\n\n\ny = 1e\n", 4, "exponent"},
	}
	for _, c := range cases {
		_, err := Parse(c.src)
		if err == nil || err.Line != c.line || !strings.Contains(err.Why, c.why) {
			t.Errorf("%q: %v, want line %d %q", c.src, err, c.line, c.why)
		}
	}
}

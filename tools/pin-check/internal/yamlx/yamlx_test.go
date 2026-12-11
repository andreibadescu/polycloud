package yamlx

import (
	"strings"
	"testing"
)

const workflow = `name: ci
on:
  push:
env:
  KEY: "quoted value"  # a comment
jobs:
  build:
    container:
      image: x
    services:
      db:
        image: 'y'
    steps:
      - uses: a
        with:
          k: v
      - run: |
          image: not-a-key
          uses: still content

      - name: z
    other: >-
      text
steps:
- uses: b
  with: c
after: d
`

func TestParsePaths(t *testing.T) {
	lines := Parse(strings.Split(strings.TrimSuffix(workflow, "\n"), "\n"))
	want := map[int]string{
		5:  "env.KEY",
		9:  "jobs.build.container.image",
		12: "jobs.build.services.db.image",
		14: "jobs.build.steps.[].uses",
		15: "jobs.build.steps.[].with",
		16: "jobs.build.steps.[].with.k",
		17: "jobs.build.steps.[].run",
		21: "jobs.build.steps.[].name",
		22: "jobs.build.other",
		25: "steps.[].uses",
		26: "steps.[].with",
		27: "after",
	}
	for n, w := range want {
		l := lines[n-1]
		if got := strings.Join(l.Path, "."); got != w {
			t.Errorf("line %d %q: path %q, want %q", n, l.Text, got, w)
		}
	}
	for _, n := range []int{18, 19, 23} {
		if lines[n-1].Key != "" {
			t.Errorf("line %d %q read as a key", n, lines[n-1].Text)
		}
	}
	if !lines[17].Content || !lines[18].Content || !lines[19].Content || !lines[22].Content {
		t.Error("block scalar lines not content")
	}
	if lines[4].Value != "quoted value" || !lines[4].Quoted {
		t.Errorf("quoted value: %q %v", lines[4].Value, lines[4].Quoted)
	}
	if lines[11].Value != "y" {
		t.Errorf("single-quoted value: %q", lines[11].Value)
	}
	if lines[13].Indent != 6 || lines[13].Key != "uses" {
		t.Errorf("dash line: indent %d, key %q", lines[13].Indent, lines[13].Key)
	}
}

func TestValue(t *testing.T) {
	cases := []struct {
		in, out string
		quoted  bool
	}{
		{"", "", false},
		{"# only a comment", "", false},
		{"plain  # c", "plain", false},
		{"a#b", "a#b", false},
		{`"a \"b\""`, `a "b"`, true},
		{`'it''s'`, "it's", true},
		{`"open`, `"open`, false},
		{`"a" junk`, `"a" junk`, false},
		{"|", "|", false},
	}
	for _, c := range cases {
		out, quoted := Value(c.in)
		if out != c.out || quoted != c.quoted {
			t.Errorf("Value(%q) = %q, %v", c.in, out, quoted)
		}
	}
}

func TestPathIs(t *testing.T) {
	if !PathIs([]string{"jobs", "b", "container"}, "jobs", "*", "container") {
		t.Error("wildcard")
	}
	if PathIs([]string{"jobs", "[]", "container"}, "jobs", "*", "container") {
		t.Error("[] matched a wildcard")
	}
	if PathIs([]string{"jobs", "b"}, "jobs", "*", "container") {
		t.Error("length")
	}
}

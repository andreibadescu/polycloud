package gomod

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/pin"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

func hash(c string) string { return "h1:" + strings.Repeat(c, 43) + "=" }

func write(t *testing.T, root, rel, data string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

// read reads m/go.mod with m/go.sum when sum isn't "-", against containers/pins.yaml's go 1.27.4.
func read(t *testing.T, root, mod, sum string) ([]pin.Occurrence, []string) {
	t.Helper()
	var s *scan.File
	if sum != "-" {
		s = &scan.File{Rel: "m/go.sum", Data: sum}
	}
	occs, finds := Read(scan.File{Rel: "m/go.mod", Data: mod}, s, root, "1.27.4", true)
	return occs, lines(finds)
}

func lines(finds []report.Finding) []string {
	r := &report.Report{}
	for _, f := range finds {
		r.Add(f)
	}
	return r.Lines()
}

func TestParse(t *testing.T) {
	good := strings.Join([]string{
		"// Package comment",
		`module "example.com/m" // Deprecated: no`,
		"",
		"go 1.27",
		"toolchain go1.27.4",
		"godebug default=go1.21",
		"godebug (",
		"	panicnil=1",
		")",
		"require (",
		`	"example.com/a" "v1.0.0"`,
		"	example.com/b v0.0.0-20260101000000-0123456789ab // indirect",
		") // end",
		"exclude example.com/a v0.9.0",
		"retract [v1.0.0, v1.0.1] // broken",
		"retract v0.1.0",
		"tool example.com/a/cmd/x",
		"ignore ./node_modules",
	}, "\n")
	r := &reader{path: "go.mod"}
	stmts, ok := r.parse(strings.Split(good, "\n"))
	if !ok || len(r.finds) != 0 {
		t.Fatalf("parse failed: %+v", r.finds)
	}
	if len(stmts) != 12 || stmts[0].args[0].text != "example.com/m" || stmts[5].args[1].text != "v1.0.0" || stmts[6].comment != "indirect" {
		t.Errorf("stmts %+v", stmts)
	}

	bad := []struct{ line, why string }{
		{"frobnicate x", "the unknown directive frobnicate"},
		{"require example.com/a", "not the form of a require directive"},
		{"require `example.com/a` v1.0.0", "a raw string in ` quotes"},
		{`require "example.com/a v1.0.0`, "a quoted string that doesn't close"},
		{"require example.com/a v1.0.0 /* x */", "a /* */ comment"},
		{"go (", "a ( block of go"},
		{"replace example.com/a => example.com/b v1 v2", "not replace <module> [<version>] => <path> | <module> <version>"},
		{"replace example.com/a example.com/b", "not replace <module> [<version>] => <path> | <module> <version>"},
		{"(", "not a directive"},
		{"retract [v1.0.0 v1.0.1]", "not the form of a retract directive"},
	}
	for _, b := range bad {
		r := &reader{path: "go.mod"}
		if _, ok := r.parse([]string{b.line}); ok || len(r.finds) != 1 || r.finds[0].Detail != "a go.mod line pin-check can't read: "+b.why {
			t.Errorf("parse(%q): %+v", b.line, r.finds)
		}
	}

	r = &reader{path: "go.mod"}
	if _, ok := r.parse([]string{"go 1.27", "go 1.27"}); ok || r.finds[0].Line != 2 {
		t.Errorf("a second go directive: %+v", r.finds)
	}
	r = &reader{path: "go.mod"}
	if _, ok := r.parse([]string{"module x", "require (", "	example.com/a v1.0.0"}); ok || r.finds[0].Line != 2 {
		t.Errorf("an unclosed block: %+v", r.finds)
	}
}

func TestUnreadableStops(t *testing.T) {
	occs, got := read(t, t.TempDir(), "module m\nrequire example.com/a v1.0.0 extra\n", "-")
	want := []string{"m/go.mod:2: unreadable: -: a go.mod line pin-check can't read: not the form of a require directive"}
	if occs != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%q %+v", got, occs)
	}
}

func TestGoVersion(t *testing.T) {
	cases := []struct{ mod, want string }{
		{"go 1.27", ""},
		{"go 1.27.4", ""},
		{"go 1.26.9", ""},
		{"go 1.27.5", "m/go.mod:1: go-module: go@1.27.5: newer than containers/pins.yaml's go 1.27.4, which the go image runs"},
		{"go 1.28", "m/go.mod:1: go-module: go@1.28: newer than containers/pins.yaml's go 1.27.4, which the go image runs"},
		{"go 1.27rc1", "m/go.mod:1: go-module: go@1.27rc1: a Go pre-release"},
		{"go 1", "m/go.mod:1: go-module: go@1: not a Go version 1.N[.P]"},
		{"toolchain go1.27.4", ""},
		{"toolchain go1.28.0", "m/go.mod:1: go-module: go@1.28.0: newer than containers/pins.yaml's go 1.27.4, which the go image runs"},
		{"toolchain default", "m/go.mod:1: go-module: -: toolchain default isn't go<version>"},
	}
	for _, c := range cases {
		_, got := read(t, t.TempDir(), c.mod+"\n", "-")
		if strings.Join(got, "\n") != c.want {
			t.Errorf("%s: %q", c.mod, got)
		}
	}
	_, finds := Read(scan.File{Rel: "go.mod", Data: "module m\n\ngo 1.27\n"}, nil, t.TempDir(), "", false)
	if got := lines(finds); len(got) != 1 || got[0] != "go.mod:3: go-module: go@1.27: containers/pins.yaml has no go entry to compare it with" {
		t.Errorf("no go entry: %q", got)
	}
}

func TestRequirementsAndSum(t *testing.T) {
	mod := strings.Join([]string{
		"module m",
		"require (",
		"	example.com/direct v1.0.0",
		"	example.com/indirect v1.1.0 // indirect",
		"	example.com/bad v1.2",
		"	example.com/inc v2.0.0+incompatible",
		"	example.com/pseudo v0.0.0-20260101000000-0123456789ab",
		"	example.com/nozip v1.3.0",
		")",
	}, "\n") + "\n"
	sum := strings.Join([]string{
		"example.com/direct v1.0.0 " + hash("a"),
		"example.com/direct v1.0.0/go.mod " + hash("b"),
		"",
		"example.com/indirect v1.1.0/go.mod " + hash("c"),
		"example.com/inc v2.0.0+incompatible " + hash("d"),
		"example.com/inc v2.0.0+incompatible/go.mod " + hash("e"),
		"example.com/pseudo v0.0.0-20260101000000-0123456789ab " + hash("f"),
		"example.com/pseudo v0.0.0-20260101000000-0123456789ab/go.mod " + hash("g"),
		"example.com/nozip v1.3.0/go.mod " + hash("h"),
		"example.com/graph v0.1.0/go.mod " + hash("i"),
		"example.com/two fields",
		"example.com/x v1 " + hash("j"),
	}, "\n") + "\n"
	occs, got := read(t, t.TempDir(), mod, sum)
	want := []string{
		"m/go.mod:5: go-module: example.com/bad@v1.2: not an exact module version: a semantic version or a pseudo-version",
		"m/go.mod:8: go-sum: example.com/nozip@v1.3.0: go.sum has no line example.com/nozip v1.3.0 h1:<hash>",
		"m/go.sum:11: go-sum: -: not <module> <version>[/go.mod] h1:<hash>",
		"m/go.sum:12: go-sum: -: not <module> <version>[/go.mod] h1:<hash>",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	var mods, sums []string
	for _, o := range occs {
		switch o.Kind {
		case pin.GoModule:
			mods = append(mods, o.Pin)
			if !o.Dated || o.Ecosystem != "go" || o.Package+"@" != o.Pin[:len(o.Package)+1] {
				t.Errorf("occurrence %+v", o)
			}
		case pin.GoSum:
			sums = append(sums, o.Path+":"+string(rune('0'+o.Line)))
		}
	}
	wantMods := []string{"example.com/direct@v1.0.0", "example.com/indirect@v1.1.0", "example.com/inc@v2.0.0+incompatible", "example.com/pseudo@v0.0.0-20260101000000-0123456789ab"}
	if !reflect.DeepEqual(mods, wantMods) {
		t.Errorf("modules %q", mods)
	}
	// Every line of a required version is compared; the graph's line (10) isn't.
	if want := []string{"m/go.sum:1", "m/go.sum:2", "m/go.sum:4", "m/go.sum:5", "m/go.sum:6", "m/go.sum:7", "m/go.sum:8", "m/go.sum:9"}; !reflect.DeepEqual(sums, want) {
		t.Errorf("go.sum occurrences %q", sums)
	}

	_, got = read(t, t.TempDir(), "module m\nrequire example.com/a v1.0.0\n", "-")
	if want := []string{"m/go.mod:2: go-sum: example.com/a@v1.0.0: no go.sum in the go.mod's directory"}; !reflect.DeepEqual(got, want) {
		t.Errorf("no go.sum: %q", got)
	}
	_, got = read(t, t.TempDir(), "module m\nrequire example.com/a v1.0.0\n", "example.com/a v1.0.0/go.mod h1:short\n")
	want = []string{
		"m/go.mod:2: go-sum: example.com/a@v1.0.0: go.sum has no line example.com/a v1.0.0/go.mod h1:<hash>",
		"m/go.sum:1: go-sum: example.com/a@v1.0.0: the hash isn't h1: and 44 base64 characters",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("malformed: %q", got)
	}
}

func TestReplace(t *testing.T) {
	root := t.TempDir()
	write(t, root, "lib/go.mod", "module example.com/lib\n")
	write(t, root, "empty/x.go", "package x\n")
	write(t, root, "m/testdata/lib/go.mod", "module example.com/lib\n")
	mod := strings.Join([]string{
		"module m",
		"require (",
		"	example.com/lib v1.0.0",
		"	example.com/fork v1.0.0",
		"	example.com/pinned v1.0.0",
		"	example.com/gone v1.0.0",
		")",
		"replace example.com/lib => ../lib",
		"replace example.com/fork => example.com/fork2 v1.0.1",
		"replace example.com/pinned => example.com/any v9.0.0",
		"replace example.com/pinned v1.0.0 => example.com/exact v1.0.2",
		"replace example.com/gone => ./missing",
		"replace example.com/x => ../empty",
		"replace example.com/y => /abs",
		"replace example.com/z => example.com/z2",
		"replace example.com/t => ./testdata/lib",
		"replace example.com/u => ../../outside",
		"replace example.com/v => example.com/v2 v2",
	}, "\n") + "\n"
	sum := strings.Join([]string{
		"example.com/fork2 v1.0.1 " + hash("a"),
		"example.com/fork2 v1.0.1/go.mod " + hash("b"),
	}, "\n") + "\n"
	occs, got := read(t, root, mod, sum)
	want := []string{
		"m/go.mod:11: go-sum: example.com/exact@v1.0.2: go.sum has no line example.com/exact v1.0.2/go.mod h1:<hash>",
		"m/go.mod:12: go-module: ./missing: the replace target holds no go.mod",
		"m/go.mod:13: go-module: ../empty: the replace target holds no go.mod",
		"m/go.mod:14: go-module: /abs: the replace target is neither a relative path (./ or ../) nor a module version",
		"m/go.mod:15: go-module: example.com/z2: the replace target is neither a relative path (./ or ../) nor a module version",
		"m/go.mod:16: go-module: ./testdata/lib: the replace target has a testdata component",
		"m/go.mod:17: go-module: ../../outside: the replace target leaves the root",
		"m/go.mod:18: go-module: example.com/v2@v2: not an exact module version: a semantic version or a pseudo-version",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 3 || occs[0].Kind != pin.GoModule || occs[0].Pin != "example.com/fork2@v1.0.1" || occs[0].Line != 9 || occs[0].Package != "example.com/fork2" {
		t.Errorf("occurrences %+v", occs)
	}
}

func TestReplaceSymlink(t *testing.T) {
	root := t.TempDir()
	write(t, root, "real/go.mod", "module example.com/real\n")
	if err := os.Symlink(filepath.Join(root, "real"), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	_, got := read(t, root, "module m\nreplace example.com/a => ../link\n", "-")
	if want := []string{"m/go.mod:2: go-module: ../link: the replace target passes through a symlink"}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

func TestFacts(t *testing.T) {
	src, err := meta.ParseRecorded([]byte(`{"go": {
		"example.com/a@v1.0.0": {"released": "2026-10-01", "gosum": ["example.com/a v1.0.0 ` + hash("a") + `", "example.com/a  v1.0.0/go.mod ` + hash("b") + `"]},
		"example.com/b@v1.0.0": {"released": "2026-10-02"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	mod := "module m\nrequire (\n	example.com/a v1.0.0\n	example.com/b v1.0.0\n	example.com/c v1.0.0\n)\n"
	sum := strings.Join([]string{
		"example.com/a v1.0.0 " + hash("x"),
		"example.com/a v1.0.0/go.mod " + hash("b"),
		"example.com/b v1.0.0 " + hash("c"),
		"example.com/b v1.0.0/go.mod " + hash("d"),
		"example.com/c v1.0.0 " + hash("e"),
		"example.com/c v1.0.0/go.mod " + hash("f"),
	}, "\n") + "\n"
	occs, got := read(t, t.TempDir(), mod, sum)
	if len(got) != 0 {
		t.Fatalf("lines %q", got)
	}
	var results []string
	for _, o := range occs {
		res := o.Facts(src)
		results = append(results, o.Path+" "+res.Rule+" "+res.Date+" "+res.Detail)
	}
	want := []string{
		"m/go.mod  2026-10-01 ",
		"m/go.mod  2026-10-02 ",
		"m/go.mod metadata  not in the recorded metadata",
		"m/go.sum go-sum  differs from Go's checksum database for example.com/a@v1.0.0",
		"m/go.sum   ",
		"m/go.sum   ",
		"m/go.sum   ",
		"m/go.sum   ",
		"m/go.sum   ",
	}
	if !reflect.DeepEqual(results, want) {
		t.Errorf("results =\n%q\nwant\n%q", results, want)
	}
}

func TestWork(t *testing.T) {
	got := lines(Work(scan.File{Rel: "a/go.work", Data: "go 1.27\n"}))
	if want := []string{"a/go.work:1: go-module: -: a go.work file, where design 3.10 builds each module on its own"}; !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

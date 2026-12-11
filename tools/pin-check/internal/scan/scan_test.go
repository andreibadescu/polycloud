package scan

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := map[string][]Kind{
		".github/workflows/ci.yml":      {Workflow},
		".github/workflows/ci.yaml":     {Workflow},
		".github/workflows/sub/ci.yml":  nil,
		"x/.github/workflows/ci.yml":    nil,
		"tools/act/action.yml":          {ActionFile},
		"action.yaml":                   {ActionFile},
		".github/workflows/action.yml":  {Workflow},
		"Dockerfile":                    {BuildFile},
		"a/dockerfile":                  {BuildFile},
		"a/ci.Dockerfile":               {BuildFile},
		"a/ciDockerfile":                {BuildFile},
		"containers/go/Containerfile":   {BuildFile},
		"Containerfile.go":              {BuildFile},
		"a/Dockerfile-old":              nil,
		"Makefile":                      {MakeFile},
		"x/Makefile":                    nil,
		"make/containers.mk":            {MakeFile},
		"make/sub/x.mk":                 nil,
		"containers/images.lock":        {ImagesLock},
		"containers/pins.yaml":          {Pins},
		"x/containers/pins.yaml":        nil,
		"tools/x/go.mod":                {GoMod},
		"go.sum":                        {GoSum},
		"go.work":                       {GoWork},
		"infra/a/main.tf":               {TerraformFile},
		"infra/a/versions.tf.json":      {TerraformJSON},
		"infra/a/.terraform.lock.hcl":   {TerraformLock},
		"contracts/pin-exceptions.yaml": {Exceptions},
		"docs/plans/pin-check.md":       nil,
		"contracts/sites.yaml":          nil,
	}
	for rel, want := range cases {
		if got := Classify(rel); !reflect.DeepEqual(got, want) {
			t.Errorf("Classify(%q) = %v, want %v", rel, got, want)
		}
	}
}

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

func TestWalk(t *testing.T) {
	root := t.TempDir()
	write(t, root, "Makefile", "X := 1\n")
	write(t, root, "containers/testdata/probe/Containerfile", "FROM x\n")
	write(t, root, "a/testdata/go.mod", "module x\n")
	write(t, root, "testdata/Makefile", "x\n")
	write(t, root, ".work/go.mod", "module x\n")
	write(t, root, "build/go.mod", "module x\n")
	write(t, root, "x/build/go.mod", "module x\n")
	write(t, root, "x/.terraform/main.tf", "x\n")
	write(t, root, ".git/config.tf", "x\n")
	write(t, root, "docs/readme.md", "x\n")
	write(t, root, "crlf/go.mod", "module x\n\ngo 1.27\r\n")
	write(t, root, "big/go.mod", strings.Repeat("a", MaxSize+1))
	write(t, root, "edge/go.mod", strings.Repeat("a", MaxSize))
	if err := os.Symlink("../Makefile", filepath.Join(root, "make.mk")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "link"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../Makefile", filepath.Join(root, "link", "go.mod")); err != nil {
		t.Fatal(err)
	}
	files, finds, err := Walk(root)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		got = append(got, f.Rel)
	}
	if want := []string{"Makefile", "edge/go.mod", "x/build/go.mod"}; !reflect.DeepEqual(got, want) {
		t.Errorf("files = %q, want %q", got, want)
	}
	var lines []string
	for _, f := range finds {
		lines = append(lines, f.String())
	}
	want := []string{
		"big/go.mod:1: unreadable: -: larger than 1048576 bytes",
		"crlf/go.mod:3: unreadable: -: holds a CR byte",
		"link/go.mod:1: unreadable: -: a symlink, which pin-check never follows",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Errorf("findings =\n%q\nwant\n%q", lines, want)
	}
}

func TestRootIsNotSkipped(t *testing.T) {
	root := filepath.Join(t.TempDir(), "testdata", "fixture")
	write(t, root, "Makefile", "X := 1\n")
	files, _, err := Walk(root)
	if err != nil || len(files) != 1 {
		t.Errorf("a root under testdata/ wasn't read: %v %v", files, err)
	}
}

func TestInside(t *testing.T) {
	cases := []struct{ in, clean, problem string }{
		{"tools/act", "tools/act", ""},
		{"a/../b", "b", ""},
		{".", ".", ""},
		{"../x", "", "leaves the root"},
		{"a/../../x", "", "leaves the root"},
		{"x/testdata/act", "", "has a testdata component"},
		{"testdata/../x", "", "has a testdata component"},
		{"/etc", "", "is absolute"},
	}
	for _, c := range cases {
		clean, problem := Inside(c.in)
		if clean != c.clean || problem != c.problem {
			t.Errorf("Inside(%q) = %q, %q", c.in, clean, problem)
		}
	}
}

func TestSymlinked(t *testing.T) {
	root := t.TempDir()
	write(t, root, "real/action.yml", "x\n")
	if err := os.Symlink("real", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	if !Symlinked(root, "alias/action.yml") || !Symlinked(root, "alias") {
		t.Error("symlink not seen")
	}
	if Symlinked(root, "real/action.yml") || Symlinked(root, "missing/x") || Symlinked(root, ".") {
		t.Error("symlink seen where there is none")
	}
}

func TestSplitLines(t *testing.T) {
	if got := SplitLines("a\nb\n"); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("%q", got)
	}
	if got := SplitLines("a\n\n"); !reflect.DeepEqual(got, []string{"a", ""}) {
		t.Errorf("%q", got)
	}
	if got := SplitLines(""); got != nil {
		t.Errorf("%q", got)
	}
}

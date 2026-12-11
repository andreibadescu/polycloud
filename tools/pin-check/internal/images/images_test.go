package images

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/report"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var (
	hexA = strings.Repeat("a", 64)
	hexB = strings.Repeat("b", 64)
)

func TestParseRef(t *testing.T) {
	cases := []struct {
		in        string
		ok, canon bool
		repo, tag string
	}{
		{"docker.io/library/debian@sha256:" + hexA, true, true, "docker.io/library/debian", ""},
		{"ghcr.io/sigstore/cosign/cosign@sha256:" + hexA, true, true, "ghcr.io/sigstore/cosign/cosign", ""},
		{"registry.example.com:5000/a/b:v1", true, false, "registry.example.com:5000/a/b", "v1"},
		{"registry.example.com:5000/a/b@sha256:" + hexA, true, true, "registry.example.com:5000/a/b", ""},
		{"docker.io/library/debian:trixie@sha256:" + hexA, true, false, "docker.io/library/debian", "trixie"},
		{"docker.io/alpine@sha256:" + hexA, true, false, "docker.io/alpine", ""},
		{"docker.io/library/alpine", true, false, "docker.io/library/alpine", ""},
		{"ghcr.io/andreibadescu/polycloud-infra@sha256:%", false, false, "", ""},
		{"ghcr.io/x/y@sha256:<digest>", false, false, "", ""},
		{"ghcr.io/x/y@sha256:" + strings.ToUpper(hexA), false, false, "", ""},
		{"node:24", false, false, "", ""},
		{"localhost:5000/x", false, false, "", ""},
		{"docker.io/Library/x:1", false, false, "", ""},
		{"docker.io/x/y:1.0;", false, false, "", ""},
		{"https://github.com/x", false, false, "", ""},
	}
	for _, c := range cases {
		r, ok := ParseRef(c.in)
		if ok != c.ok || (ok && (r.Canonical() != c.canon || r.Repo != c.repo || r.Tag != c.tag)) {
			t.Errorf("ParseRef(%q) = %+v, %v", c.in, r, ok)
		}
	}
}

func TestParseComment(t *testing.T) {
	good := []string{
		"# docker.io/library/debian:trixie-20261123-slim released 2026-11-23",
		"  # docker.io/moby/buildkit:v0.35.1 released 2026-11-19",
		"# ghcr.io/andreibadescu/polycloud-go:git-bf4a0be2ad79-48539800253-1 built 2026-12-10 from " + strings.Repeat("b", 40),
		"# ghcr.io/andreibadescu/polycloud-go: not published yet",
	}
	for _, g := range good {
		if _, ok := ParseComment(g); !ok {
			t.Errorf("ParseComment(%q) failed", g)
		}
	}
	bad := []string{
		"# docker.io/library/debian released 2026-11-23",
		"# docker.io/library/debian:trixie released 2026-02-30",
		"# docker.io/library/debian:trixie released 2026-11-23 ",
		"#docker.io/library/debian:trixie released 2026-11-23",
		"# Image pins: the comment line directly above each image reference",
	}
	for _, b := range bad {
		if _, ok := ParseComment(b); ok {
			t.Errorf("ParseComment(%q) accepted", b)
		}
	}
	c, _ := ParseComment("    # docker.io/library/x:1 released 2026-01-02")
	if c.Indent != 4 || c.Repo != "docker.io/library/x" || c.Tag != "1" || c.Kind != Released || c.Date != "2026-01-02" {
		t.Errorf("fields: %+v", c)
	}
}

func TestTokens(t *testing.T) {
	line := `run: x=docker.io/a/b:1 "ghcr.io/c/d@sha256:` + hexA + `" (quay.io/e/f:$(V)) $REG/g:h https://github.com/x/y docker://docker.io/i/j:1`
	var got []string
	for _, tk := range tokens(line) {
		got = append(got, tk)
	}
	want := []string{"docker.io/a/b:1", "ghcr.io/c/d@sha256:" + hexA, "quay.io/e/f:$(V"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("tokens = %q, want %q", got, want)
	}
}

func file(rel, data string, kinds ...scan.Kind) scan.File {
	return scan.File{Rel: rel, Kinds: kinds, Data: data}
}

func lines(fs []report.Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.String())
	}
	return out
}

func TestReadMake(t *testing.T) {
	data := strings.Join([]string{
		"# docker.io/library/debian:trixie released 2026-11-23",
		"DEBIAN_IMAGE := docker.io/library/debian@sha256:" + hexA,
		"# docker.io/library/curl:8 released 2026-10-28",
		"CURL_IMAGE ?= docker.io/library/curl@sha256:" + hexB,
		"\t$(CONTAINER_CLI) run docker.io/library/debian@sha256:" + hexA + " true",
		"X := $(patsubst ghcr.io/andreibadescu/polycloud-infra@sha256:%,%,$(value Y))",
		"$(error must be ghcr.io/andreibadescu/polycloud-go@sha256:<digest>)",
		"BUILT ?= polycloud-infra:local",
		" # docker.io/library/x:1 released 2026-01-01",
		"X_IMAGE := docker.io/library/x@sha256:" + hexA,
		"# docker.io/library/y:1 released 2026-01-01",
	}, "\n") + "\n"
	occs, finds := ReadMake(file("make/x.mk", data, scan.MakeFile))
	want := []string{
		"make/x.mk:5: image-comment: docker.io/library/debian@sha256:" + hexA + ": a digest outside a pair: pin it as the whole value of a line directly under its comment line",
		"make/x.mk:10: image-comment: docker.io/library/x@sha256:" + hexA + ": the comment line above doesn't start in the column of this line",
		"make/x.mk:11: image-comment: -: a comment line for docker.io/library/y with no pin on the next line",
	}
	if got := lines(finds); !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 2 || occs[0].Line != 2 || occs[0].Date != "2026-11-23" || !occs[0].Dated || occs[1].Line != 4 {
		t.Errorf("occurrences: %+v", occs)
	}
}

func TestReadYAMLIndentation(t *testing.T) {
	data := strings.Join([]string{
		"env:",
		"  # docker.io/library/a:1 released 2026-01-01",
		"  A: docker.io/library/a@sha256:" + hexA,
		"# docker.io/library/b:1 released 2026-01-01",
		"  B: docker.io/library/b@sha256:" + hexB,
		"jobs:",
		"  j:",
		"    steps:",
		"      # docker.io/library/a:1 released 2026-01-01",
		"      - uses: docker://docker.io/library/a@sha256:" + hexA,
		"      - uses: docker://docker.io/library/a:1",
		"      - uses: docker://docker.io/library/a@sha256:" + hexA,
		"      - run: |",
		"          docker run docker.io/library/a:2",
	}, "\n") + "\n"
	occs, finds := ReadYAML(file(".github/workflows/ci.yml", data, scan.Workflow), t.TempDir())
	want := []string{
		".github/workflows/ci.yml:5: image-comment: docker.io/library/b@sha256:" + hexB + ": the comment line above doesn't start in the column of this line",
		".github/workflows/ci.yml:11: image-digest: docker.io/library/a:1: not <repo>@sha256:<digest>",
		".github/workflows/ci.yml:12: image-comment: docker.io/library/a@sha256:" + hexA + `: no comment line "# <repo>:<tag> released <YYYY-MM-DD>" directly above`,
		".github/workflows/ci.yml:14: image-digest: docker.io/library/a:2: a tag without a digest; pin <repo>@sha256:<digest>",
	}
	if got := lines(finds); !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 2 || occs[0].Line != 3 || occs[1].Line != 10 {
		t.Errorf("occurrences: %+v", occs)
	}
}

func TestReadYAMLPositions(t *testing.T) {
	data := strings.Join([]string{
		"jobs:",
		"  a:",
		"    container: docker.io/library/a:1",
		"  b:",
		"    container:",
		"      image:",
		"  c:",
		"    container: {image: x}",
		"  d:",
		"    services:",
		"      s:",
		"        image: *anchor",
		"  e:",
		"    container:",
		"      # docker.io/library/e:1 released 2026-01-01",
		"      image: \"docker.io/library/e@sha256:" + hexA + "\"",
		"  f:",
		"    container:",
		"      # an image on the next line, in block form",
		"      node:24",
		"  g:",
		"    container:",
		"      \"docker.io/library/g@sha256:" + hexA + "\"",
		"  h:",
		"    container:",
		"      credentials:",
		"        username: u",
		"  i:",
		"    container:",
		"    runs-on: ubuntu-24.04",
		"  j:",
		"    container:",
		"      - image: x",
		"  k:",
		"    container:",
		"      *anchor",
		"  l:",
		"    container:",
		"      - x",
	}, "\n") + "\n"
	occs, finds := ReadYAML(file(".github/workflows/ci.yml", data, scan.Workflow), t.TempDir())
	want := []string{
		".github/workflows/ci.yml:3: image-digest: docker.io/library/a:1: not <repo>@sha256:<digest>",
		".github/workflows/ci.yml:6: unreadable: -: an empty value in an image position",
		".github/workflows/ci.yml:8: unreadable: -: a flow collection, alias or block scalar in an image position",
		".github/workflows/ci.yml:12: unreadable: -: a flow collection, alias or block scalar in an image position",
		".github/workflows/ci.yml:20: image-digest: node:24: a block-form container holding a scalar, not an image: key with <repo>@sha256:<digest>",
		".github/workflows/ci.yml:23: image-digest: docker.io/library/g@sha256:" + hexA + ": a block-form container holding a scalar, not an image: key with <repo>@sha256:<digest>",
		".github/workflows/ci.yml:25: image-digest: -: a block-form container with no image: key",
		".github/workflows/ci.yml:29: unreadable: -: an empty value in an image position",
		".github/workflows/ci.yml:32: image-digest: -: a block-form container with no image: key",
		".github/workflows/ci.yml:36: unreadable: -: a flow collection, alias or block scalar in an image position",
		".github/workflows/ci.yml:39: image-digest: -: a block-form container holding a sequence, not an image: key with <repo>@sha256:<digest>",
	}
	got := lines(finds)
	// line 3 is reported twice, by the position and by rule 2, with the same pin; the engine keeps one.
	var r report.Report
	for _, f := range finds {
		r.Add(f)
	}
	if got = r.Lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 1 || occs[0].Line != 16 {
		t.Errorf("occurrences: %+v", occs)
	}
}

func TestReadYAMLRunsImageLocalPath(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"act/Dockerfile", "act/build.sh", "testdata/Dockerfile"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("FROM scratch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("Dockerfile", filepath.Join(root, "act", "link.Dockerfile")); err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"Dockerfile":              "",
		"./Dockerfile":            "",
		"build.sh":                "neither docker://<pin> nor a local Dockerfile path",
		"missing/Dockerfile":      "no Dockerfile at act/missing/Dockerfile",
		"../testdata/Dockerfile":  "the Dockerfile path has a testdata component",
		"../../Dockerfile":        "the Dockerfile path leaves the root",
		"link.Dockerfile":         "the Dockerfile path passes through a symlink",
		"/abs/Dockerfile":         "neither docker://<pin> nor a local Dockerfile path",
		"docker.io/library/x:1":   "neither docker://<pin> nor a local Dockerfile path",
		"https://x.io/Dockerfile": "neither docker://<pin> nor a local Dockerfile path",
	}
	for v, want := range cases {
		if got := localDockerfile(root, "act/action.yml", v); got != want {
			t.Errorf("localDockerfile(%q) = %q, want %q", v, got, want)
		}
	}
}

func TestReadLock(t *testing.T) {
	built := " built 2026-12-10 from " + strings.Repeat("b", 40)
	data := strings.Join([]string{
		"# ghcr.io/andreibadescu/polycloud-infra:git-1" + built,
		"POLYCLOUD_INFRA_IMAGE := ghcr.io/andreibadescu/polycloud-infra@sha256:" + hexA,
		"# ghcr.io/andreibadescu/polycloud-go: not published yet",
		"POLYCLOUD_GO_IMAGE :=",
		"POLYCLOUD_X_IMAGE :=",
		"# docker.io/library/debian:1" + built,
		"POLYCLOUD_D_IMAGE := docker.io/library/debian@sha256:" + hexA,
		"# ghcr.io/andreibadescu/polycloud-y:1 released 2026-01-01",
		"POLYCLOUD_Y_IMAGE := ghcr.io/andreibadescu/polycloud-y@sha256:" + hexB,
		"",
		"# ghcr.io/andreibadescu/polycloud-z:1" + built,
	}, "\n") + "\n"
	occs, finds := ReadLock(file("containers/images.lock", data, scan.ImagesLock))
	want := []string{
		`containers/images.lock:5: image-comment: -: an empty value needs "# <repo>: not published yet" directly above`,
		`containers/images.lock:6: image-comment: -: "built" is only for ghcr.io/andreibadescu/polycloud-* images`,
		"containers/images.lock:7: image-comment: docker.io/library/debian@sha256:" + hexA + ": not a canonical pin of an ghcr.io/andreibadescu/polycloud-* image",
		"containers/images.lock:8: image-comment: -: not a line of containers/images.lock: a built or not-published-yet comment line, or POLYCLOUD_<NAME>_IMAGE :=",
		"containers/images.lock:9: image-comment: ghcr.io/andreibadescu/polycloud-y@sha256:" + hexB + `: the comment line above isn't "# <repo>:<tag> built <YYYY-MM-DD> from <commit>"`,
		"containers/images.lock:10: image-comment: -: not a line of containers/images.lock: a built or not-published-yet comment line, or POLYCLOUD_<NAME>_IMAGE :=",
		"containers/images.lock:11: image-comment: -: a comment line for ghcr.io/andreibadescu/polycloud-z with no pin on the next line",
	}
	if got := lines(finds); !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	if len(occs) != 1 || occs[0].Line != 2 || occs[0].Dated || occs[0].Value != "built 2026-12-10" {
		t.Errorf("occurrences: %+v", occs)
	}
}

type fakeSource struct {
	*meta.Recorded
	image meta.Image
}

func (f fakeSource) Image(string) (meta.Image, error) { return f.image, nil }

func TestRegistryFacts(t *testing.T) {
	ref, _ := Canonical("docker.io/library/debian@sha256:" + hexA)
	c := Comment{Repo: ref.Repo, Tag: "1", Kind: Released, Date: "2026-11-23"}
	o := NewOccurrence("Makefile", 2, ref, c)
	cases := []struct {
		image meta.Image
		rule  string
	}{
		{meta.Image{Index: true, Platforms: []string{"linux/amd64", "linux/arm64"}, Created: "2026-11-23"}, ""},
		{meta.Image{Index: true, Platforms: []string{"linux/amd64", "linux/arm64"}, Created: "1970-01-01"}, ""},
		{meta.Image{Index: true, Platforms: []string{"linux/amd64", "linux/arm64"}, Created: "2026-11-24"}, "image-comment"},
		{meta.Image{Index: true, Platforms: []string{"linux/amd64"}}, "image-digest"},
		{meta.Image{Index: false}, "image-digest"},
	}
	for _, x := range cases {
		if got := o.Facts(fakeSource{image: x.image}); got.Rule != x.rule {
			t.Errorf("facts %+v: rule %q, want %q (%s)", x.image, got.Rule, x.rule, got.Detail)
		}
	}
	builtRef, _ := Canonical("ghcr.io/andreibadescu/polycloud-go@sha256:" + hexA)
	b := NewOccurrence("containers/images.lock", 2, builtRef, Comment{Repo: builtRef.Repo, Kind: Built, Date: "2026-12-10"})
	if b.Dated || b.Facts(fakeSource{image: meta.Image{Index: true, Platforms: []string{"linux/amd64", "linux/arm64"}, Created: "2026-12-11"}}).Rule != "" {
		t.Error("a built image is dated or its created date is checked")
	}
}

package check

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
)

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

var (
	sha  = strings.Repeat("1", 40)
	hexA = strings.Repeat("a", 64)
)

func run(t *testing.T, root, metadata, today string) ([]string, Counts) {
	t.Helper()
	src, err := meta.ParseRecorded([]byte(metadata))
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(root, src, today)
	if err != nil {
		t.Fatal(err)
	}
	return res.Report.Lines(), res.Counts
}

// TestAgeBoundary injects the date: a release passes on the seventh day after it, not on the sixth.
func TestAgeBoundary(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".github/workflows/ci.yml", "jobs:\n  a:\n    steps:\n      - uses: actions/checkout@"+sha+"  # v1\n")
	md := `{"actions": {"actions/checkout@` + sha + `": {"tag": "v1", "released": "2026-12-03"}}}`
	if got, c := run(t, root, md, "2026-12-10"); got != nil || c.Actions != 1 {
		t.Errorf("7 days: %q %+v", got, c)
	}
	want := []string{".github/workflows/ci.yml:4: age: actions/checkout@" + sha + ": dated 2026-12-03, 6 days old, under 7"}
	if got, _ := run(t, root, md, "2026-12-09"); !reflect.DeepEqual(got, want) {
		t.Errorf("6 days: %q", got)
	}
}

func TestConsistencyAndExceptions(t *testing.T) {
	root := t.TempDir()
	img := "docker.io/library/a@sha256:" + hexA
	write(t, root, "Makefile", "# docker.io/library/a:1 released 2026-12-08\nA_IMAGE := "+img+"\n")
	write(t, root, "make/b.mk", "# docker.io/library/a:1 released 2026-12-08\nA_IMAGE := "+img+"\n")
	write(t, root, "make/c.mk", "# docker.io/library/a:1 released 2026-12-01\nA_IMAGE := "+img+"\n")
	write(t, root, "contracts/pin-exceptions.yaml", "exceptions:\n  - pin: "+img+"\n    advisory: https://github.com/advisories/GHSA-2345-6789-cfgh\n")
	md := `{"images": {"` + img + `": {"platforms": ["linux/amd64", "linux/arm64"]}},
		"advisories": {"GHSA-2345-6789-cfgh": {"severity": "critical", "withdrawn": false}}}`
	got, c := run(t, root, md, "2026-12-10")
	want := []string{
		"pin-check: age exception: " + img + " https://github.com/advisories/GHSA-2345-6789-cfgh",
		"pin-check: age exception: " + img + " https://github.com/advisories/GHSA-2345-6789-cfgh",
		`make/c.mk:2: image-comment: ` + img + `: comment "released 2026-12-01" differs from "released 2026-12-08" at Makefile:2`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	if c.Images != 1 || c.Exceptions != 1 {
		t.Errorf("counts %+v", c)
	}

	// Once the pin is old, the exception is no longer needed.
	got, _ = run(t, root, md, "2026-12-20")
	want = []string{
		"contracts/pin-exceptions.yaml:2: exceptions: " + img + ": no longer needed: every occurrence of the pin is at least 7 days old",
		`make/c.mk:2: image-comment: ` + img + `: comment "released 2026-12-01" differs from "released 2026-12-08" at Makefile:2`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("old: lines =\n%q\nwant\n%q", got, want)
	}
}

func TestInvalidExceptionLeavesAge(t *testing.T) {
	root := t.TempDir()
	write(t, root, ".github/workflows/ci.yml", "jobs:\n  a:\n    steps:\n      - uses: actions/checkout@"+sha+"  # v1\n")
	pin := "actions/checkout@" + sha
	write(t, root, "contracts/pin-exceptions.yaml", "exceptions:\n  - pin: "+pin+"\n    advisory: https://github.com/advisories/GHSA-2345-6789-cfgh\n")
	md := `{"actions": {"` + pin + `": {"tag": "v1", "released": "2099-01-01"}},
		"advisories": {"GHSA-2345-6789-cfgh": {"severity": "critical", "withdrawn": false, "packages": [{"ecosystem": "go", "name": "x.io/y"}]}}}`
	got, _ := run(t, root, md, "2026-12-10")
	want := []string{
		".github/workflows/ci.yml:4: age: " + pin + ": dated 2099-01-01, in the future",
		"contracts/pin-exceptions.yaml:2: exceptions: " + pin + ": advisory GHSA-2345-6789-cfgh doesn't name actions actions/checkout",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
}

func TestUnreadableRoot(t *testing.T) {
	src, _ := meta.ParseRecorded([]byte(`{}`))
	if _, err := Run(filepath.Join(t.TempDir(), "missing"), src, "2026-12-10"); err == nil {
		t.Error("a missing root was read")
	}
}

func TestCountsString(t *testing.T) {
	c := Counts{Actions: 5, Images: 9, OSPackages: 10, AptSnapshots: 1, Tools: 10, GoModFiles: 2, TerraformModules: 1, Providers: 1}
	want := "actions 5, images 9, os-packages 10, apt-snapshots 1, tools 10, go-mod-files 2, go-modules 0, terraform-modules 1, providers 1, exceptions 0"
	if c.String() != want {
		t.Errorf("%q", c.String())
	}
}

// TestContainerfilesAndGoModules runs the stage-2 readers through the engine: pins.yaml gives the Go version and
// the tool a bound dpkg -i installs, a settings file copied once dates a FROM <stage> chain, and a go.mod's module
// is dated from the metadata.
func TestContainerfilesAndGoModules(t *testing.T) {
	root := t.TempDir()
	tool := func(name, version string) string {
		return "  " + name + ":\n    image: go\n    version: " + version + "\n    released: 2026-10-01\n    source: https://example.com/" + name + "\n" +
			"    amd64:\n      url: https://example.com/" + version + "/amd64\n      sha256: " + hexA + "\n      checksum_source: https://example.com/sums\n" +
			"    arm64:\n      url: https://example.com/" + version + "/arm64\n      sha256: " + hexA + "\n      checksum_source: https://example.com/sums\n"
	}
	write(t, root, "containers/pins.yaml", "tools:\n"+tool("go", "1.27.4")+tool("az", "2.94.0"))
	write(t, root, "containers/apt/s", "APT::Snapshot \"20261001T000000Z\";\n")
	img := "docker.io/library/debian@sha256:" + hexA
	stage := "# docker.io/library/debian:trixie released 2026-10-01\nFROM " + img + " AS dl\n" +
		"COPY apt/s /etc/apt/apt.conf.d/80s\nRUN apt-get update && apt-get install -y aa=1 bb=2\n"
	write(t, root, "containers/go/Containerfile", stage+
		"FROM dl\nRUN apt-get install -y aa=1 && rm -f /etc/apt/apt.conf.d/80s\n"+
		"RUN --mount=type=bind,from=dl,source=/out/az,target=/tmp/az.deb dpkg -i /tmp/az.deb\n")
	h := func(c string) string { return "h1:" + strings.Repeat(c, 43) + "=" }
	write(t, root, "tools/x/go.mod", "module example.com/x\n\ngo 1.27\n\nrequire example.com/dep v1.0.0\n")
	write(t, root, "tools/x/go.sum", "example.com/dep v1.0.0 "+h("a")+"\nexample.com/dep v1.0.0/go.mod "+h("b")+"\n")
	write(t, root, "tools/y/go.mod", "module example.com/y\n\ngo 1.27\n")
	md := `{"images": {"` + img + `": {"platforms": ["linux/amd64", "linux/arm64"]}},
		"go": {"example.com/dep@v1.0.0": {"released": "2026-12-04", "gosum": ["example.com/dep v1.0.0 ` + h("a") + `", "example.com/dep v1.0.0/go.mod ` + h("b") + `"]}}}`
	got, c := run(t, root, md, "2026-12-10")
	want := []string{"tools/x/go.mod:5: age: example.com/dep@v1.0.0: dated 2026-12-04, 6 days old, under 7"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines = %q", got)
	}
	if got, c = run(t, root, md, "2026-12-11"); got != nil {
		t.Errorf("a day later: %q", got)
	}
	if c.Images != 1 || c.OSPackages != 2 || c.AptSnapshots != 1 || c.Tools != 2 || c.GoModFiles != 2 || c.GoModules != 1 {
		t.Errorf("counts %+v", c)
	}
}

// TestTerraform runs the Terraform reader through the engine: pins.yaml gives the Terraform version, the module's
// required_version is dated from HashiCorp's record and its lock block from the registry, and one exception for
// terraform@<version> covers both the pins.yaml tool and every required_version.
func TestTerraform(t *testing.T) {
	root := t.TempDir()
	write(t, root, "containers/go/Containerfile", "FROM scratch\n")
	write(t, root, "containers/pins.yaml", "tools:\n  terraform:\n    image: go\n    version: 1.17.3\n    released: 2026-12-08\n"+
		"    source: https://releases.hashicorp.com/terraform/1.17.3/\n"+
		"    amd64:\n      url: https://example.com/1.17.3/amd64\n      sha256: "+hexA+"\n      checksum_source: https://example.com/sums\n"+
		"    arm64:\n      url: https://example.com/1.17.3/arm64\n      sha256: "+hexA+"\n      checksum_source: https://example.com/sums\n")
	write(t, root, "infra/x/versions.tf", "terraform {\n  required_version = \"1.17.3\"\n  required_providers {\n"+
		"    aws = { source = \"hashicorp/aws\", version = \"6.74.0\" }\n  }\n}\n")
	h := func(c string) string { return "\"h1:" + strings.Repeat(c, 43) + "=\", " }
	write(t, root, "infra/x/.terraform.lock.hcl", "provider \"registry.terraform.io/hashicorp/aws\" {\n  version = \"6.74.0\"\n"+
		"  hashes  = ["+h("a")+h("b")+h("c")+"\"zh:"+hexA+"\"]\n}\n")
	adv := "https://github.com/advisories/GHSA-2345-6789-cfgh"
	write(t, root, "contracts/pin-exceptions.yaml", "exceptions:\n  - pin: terraform@1.17.3\n    advisory: "+adv+"\n")
	md := `{"terraform": {"terraform@1.17.3": {"released": "2026-12-09"}},
		"providers": {"registry.terraform.io/hashicorp/aws@6.74.0": {"released": "2026-12-05"}},
		"advisories": {"GHSA-2345-6789-cfgh": {"severity": "critical", "withdrawn": false}}}`
	got, c := run(t, root, md, "2026-12-10")
	want := []string{
		"pin-check: age exception: terraform@1.17.3 " + adv,
		"infra/x/.terraform.lock.hcl:2: age: registry.terraform.io/hashicorp/aws@6.74.0: dated 2026-12-05, 5 days old, under 7",
		"pin-check: age exception: terraform@1.17.3 " + adv,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("lines =\n%q\nwant\n%q", got, want)
	}
	if c.Tools != 1 || c.TerraformModules != 1 || c.Providers != 1 || c.Exceptions != 1 {
		t.Errorf("counts %+v", c)
	}
}

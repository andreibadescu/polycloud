package fakenet

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The World's pins and their facts.
const (
	ActionSHA  = "3d3c42e5aac5ba805825da76410c181273ba90b1"
	ActionTag  = "v7.0.1"
	Advisory   = "GHSA-2345-6789-cfgh"
	GoModule   = "example.com/dep"
	GoVersion  = "v1.0.0"
	GoRecord   = 2000
	TFVersion  = "1.17.3"
	AWSVersion = "6.74.0"
)

// World is a repository with one pin of every kind, each looked up live, and the fake internet that answers for
// all of them: an action, a Docker Hub and a GHCR image (through both Docker Hub CDNs and GHCR's), a GitHub-release
// tool, a Go module first seen after the boundary with a critical advisory excepting it, Terraform and a provider.
// A live run on it at 2026-12-10 prints one exception line and passes.
type World struct {
	*Net
	Root       string
	Hub, GHCR  *Registry
	HubPin     string
	GHCRPin    string
	GoSumLines []string
}

// NewWorld writes the repository and serves its facts.
func NewWorld(t testing.TB) *World {
	t.Helper()
	n := New(t)
	w := &World{Net: n, Root: t.TempDir()}
	w.Hub = n.NewRegistry("registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com", "production.cloudfront.docker.com")
	w.Hub.Remaining = "90;w=3600"
	w.GHCR = n.NewRegistry("ghcr.io", "ghcr.io", "pkg-containers.githubusercontent.com")
	w.HubPin = "docker.io/library/debian@" + w.Hub.Image("2026-10-30T10:00:00Z", "2026-10-31T23:59:59Z")
	w.GHCRPin = "ghcr.io/example/tool@" + w.GHCR.Image("1970-01-01T00:00:00Z", "2026-10-01T00:00:00Z")
	w.GoSumLines = []string{
		GoModule + " " + GoVersion + " h1:SSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSSS=",
		GoModule + " " + GoVersion + "/go.mod h1:TTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTT=",
	}

	gh := "application/x-git-upload-pack-advertisement"
	n.Route("github.com", "/actions/checkout.git/info/refs", 200, gh, RefAdvertisement(map[string]string{ActionTag: ActionSHA, "v7.0.0": strings.Repeat("b", 40)}))
	n.JSON("api.github.com", "/repos/actions/checkout/releases/tags/"+ActionTag, `{"tag_name": "v7.0.1", "published_at": "2026-07-20T10:00:00Z"}`)
	n.JSON("api.github.com", "/repos/actions/checkout/git/commits/"+ActionSHA, `{"sha": "`+ActionSHA+`", "committer": {"date": "2026-07-19T09:00:00Z"}}`)
	n.JSON("api.github.com", "/repos/hashicorp/terraform/releases/tags/v"+TFVersion, `{"tag_name": "v1.17.3", "published_at": "2026-10-02T08:00:00Z"}`)
	n.JSON("api.github.com", "/advisories/"+Advisory, `{"ghsa_id": "`+Advisory+`", "severity": "critical", "withdrawn_at": null,
		"vulnerabilities": [{"package": {"ecosystem": "go", "name": "`+GoModule+`"}}]}`)
	n.JSON("api.releases.hashicorp.com", "/v1/releases/terraform/"+TFVersion, `{"version": "1.17.3", "timestamp_created": "2026-10-02T07:00:00Z"}`)
	n.JSON("registry.terraform.io", "/v1/providers/hashicorp/aws/"+AWSVersion, `{"version": "6.74.0", "published_at": "2026-10-01T12:00:00Z"}`)

	// Go: ten index entries since 2026-12-04 with records 1000 to 1009, so the boundary is 1004; the module's
	// record is 2000, first seen after T, though its .info time is old.
	var index []string
	for i := 0; i < 10; i++ {
		m := fmt.Sprintf("example.com/s%d", i)
		index = append(index, fmt.Sprintf(`{"Path":%q,"Version":"v1.0.0","Timestamp":"2026-12-04T0%d:00:00Z"}`, m, i))
		n.Route("sum.golang.org", "/lookup/"+m+"@v1.0.0", 200, "text/plain", []byte(fmt.Sprintf("%d\n%s v1.0.0 h1:%s=\n%s v1.0.0/go.mod h1:%s=\n\ngo.sum database tree\n", 1000+i, m, strings.Repeat("A", 43), m, strings.Repeat("B", 43))))
	}
	n.Route("index.golang.org", "/index", 200, "application/json", []byte(strings.Join(index, "\n")+"\n"))
	n.Route("sum.golang.org", "/lookup/"+GoModule+"@"+GoVersion, 200, "text/plain", []byte(fmt.Sprintf("%d\n%s\n%s\n\ngo.sum database tree\n", GoRecord, w.GoSumLines[0], w.GoSumLines[1])))
	n.JSON("proxy.golang.org", "/"+GoModule+"/@v/"+GoVersion+".info", `{"Version": "v1.0.0", "Time": "2026-10-01T00:00:00Z"}`)

	files := map[string]string{
		".github/workflows/ci.yml": "name: ci\n\non:\n  push:\n\njobs:\n  build:\n    runs-on: ubuntu-24.04\n    steps:\n" +
			"      - uses: actions/checkout@" + ActionSHA + "  # " + ActionTag + "\n",
		"Makefile": "# docker.io/library/debian:trixie-slim released 2026-11-01\nDEBIAN_IMAGE := " + w.HubPin + "\n" +
			"# ghcr.io/example/tool:v1.0.0 released 2026-11-01\nTOOL_IMAGE := " + w.GHCRPin + "\n",
		"containers/pins.yaml": pinsYAML,
		"containers/go/.keep":  "",
		"tools/sample/go.mod":  "module example.com/sample\n\ngo 1.27\n\nrequire " + GoModule + " " + GoVersion + "\n",
		"tools/sample/go.sum":  w.GoSumLines[0] + "\n" + w.GoSumLines[1] + "\n",
		"infra/sample/versions.tf": "terraform {\n  required_version = \"" + TFVersion + "\"\n\n  required_providers {\n    aws = {\n" +
			"      source  = \"hashicorp/aws\"\n      version = \"" + AWSVersion + "\"\n    }\n  }\n}\n",
		"infra/sample/.terraform.lock.hcl": "provider \"registry.terraform.io/hashicorp/aws\" {\n  version     = \"" + AWSVersion + "\"\n" +
			"  constraints = \"" + AWSVersion + "\"\n  hashes = [\n    \"h1:" + strings.Repeat("A", 43) + "=\",\n    \"h1:" + strings.Repeat("B", 43) + "=\",\n" +
			"    \"h1:" + strings.Repeat("C", 43) + "=\",\n    \"zh:" + strings.Repeat("0", 64) + "\",\n  ]\n}\n",
		"contracts/pin-exceptions.yaml": "exceptions:\n  - pin: " + GoModule + "@" + GoVersion + "\n    advisory: https://github.com/advisories/" + Advisory + "\n",
	}
	for name, content := range files {
		w.Write(t, name, content)
	}
	return w
}

// Write writes a file of the repository.
func (w *World) Write(t testing.TB, name, content string) {
	t.Helper()
	p := filepath.Join(w.Root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const pinsYAML = `tools:
  terraform:
    image: go
    version: 1.17.3
    released: 2026-10-02
    source: https://github.com/hashicorp/terraform/releases/tag/v1.17.3
    amd64:
      url: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_linux_amd64.zip
      sha256: 3333333333333333333333333333333333333333333333333333333333333333
      checksum_source: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_SHA256SUMS
    arm64:
      url: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_linux_arm64.zip
      sha256: 4444444444444444444444444444444444444444444444444444444444444444
      checksum_source: https://releases.hashicorp.com/terraform/1.17.3/terraform_1.17.3_SHA256SUMS
  go:
    image: go
    version: 1.27.4
    released: 2026-10-03
    source: https://go.dev/doc/devel/release
    amd64:
      url: https://go.dev/dl/go1.27.4.linux-amd64.tar.gz
      sha256: 9999999999999999999999999999999999999999999999999999999999999999
      checksum_source: https://go.dev/dl/?mode=json&include=all
    arm64:
      url: https://go.dev/dl/go1.27.4.linux-arm64.tar.gz
      sha256: eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee
      checksum_source: https://go.dev/dl/?mode=json&include=all
`

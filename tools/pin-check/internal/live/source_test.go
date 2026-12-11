package live

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/fakenet"
)

const gh = "application/x-git-upload-pack-advertisement"

// TestSourceAction: the tag must peel to the pinned commit in the action's own repository, the date is the later
// of the release and the commit, and a missing release fails.
func TestSourceAction(t *testing.T) {
	n := fakenet.New(t)
	sha, tagObj, other := strings.Repeat("1", 40), strings.Repeat("2", 40), strings.Repeat("3", 40)
	n.Route("github.com", "/o/r.git/info/refs", 200, gh, fakenet.RefAdvertisement(map[string]string{
		"v1": sha, "v2": tagObj + " " + sha, "v3": other, "v4": sha}))
	n.JSON("api.github.com", "/repos/o/r/releases/tags/v1", `{"tag_name": "v1", "published_at": "2026-11-01T23:30:00-02:00"}`)
	n.JSON("api.github.com", "/repos/o/r/releases/tags/v2", `{"tag_name": "v2", "published_at": "2026-10-01T00:00:00Z"}`)
	n.JSON("api.github.com", "/repos/o/r/git/commits/"+sha, `{"sha": "`+sha+`", "committer": {"date": "2026-10-15T00:00:00Z"}}`)
	s := fakeSource(n, "")

	if a, err := s.Action("o", "r", sha, "v1"); err != nil || a.Tag != "v1" || a.Released != "2026-11-02" {
		t.Errorf("v1: %+v %v", a, err)
	}
	if a, err := s.Action("o", "r", sha, "v2"); err != nil || a.Tag != "v2" || a.Released != "2026-10-15" {
		t.Errorf("annotated v2: %+v %v", a, err)
	}
	for _, tag := range []string{"v3", "v9"} {
		if a, err := s.Action("o", "r", sha, tag); err != nil || a.Tag != "" {
			t.Errorf("%s: %+v %v", tag, a, err)
		}
	}
	if _, err := s.Action("o", "r", sha, "v4"); err == nil || err.Error() != "no GitHub release for tag v4 in o/r" {
		t.Errorf("no release: %v", err)
	}
	if _, err := s.Action("o", "missing", sha, "v1"); err == nil || !strings.Contains(err.Error(), "HTTP 404") {
		t.Errorf("missing repository: %v", err)
	}
	if n.Count("github.com") != 2 {
		t.Errorf("%d ref advertisements read, not 2: lookups aren't deduplicated", n.Count("github.com"))
	}
	for _, r := range n.Requests() {
		if r.Host == "api.github.com" && (r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("X-Github-Api-Version") != "2026-03-10") {
			t.Errorf("GitHub API headers %v", r.Header)
		}
		if r.Header.Get("User-Agent") != "polycloud-pin-check" {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
	}

	n.Route("github.com", "/o/bad.git/info/refs", 200, gh, []byte("zzzz"))
	if _, err := s.Action("o", "bad", sha, "v1"); err == nil || !strings.Contains(err.Error(), "malformed ref advertisement") {
		t.Errorf("malformed: %v", err)
	}
	n.Route("github.com", "/o/html.git/info/refs", 200, "text/html", []byte("<html>"))
	if _, err := s.Action("o", "html", sha, "v1"); err == nil || !strings.Contains(err.Error(), "not a ref advertisement") {
		t.Errorf("html: %v", err)
	}
	n.Handle("github.com", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://github.com/o/renamed.git/info/refs?service=git-upload-pack", http.StatusMovedPermanently)
	})
	if _, err := s.Action("o", "moved", sha, "v1"); err == nil || !strings.Contains(err.Error(), "refused: a redirect") {
		t.Errorf("renamed repository: %v", err)
	}
}

// TestSourceReleases: tools, Terraform, providers and advisories from their release records.
func TestSourceReleases(t *testing.T) {
	n := fakenet.New(t)
	n.JSON("api.github.com", "/repos/cli/cli/releases/tags/v2.83.1", `{"tag_name": "v2.83.1", "published_at": "2026-11-20T00:00:00Z"}`)
	n.JSON("api.github.com", "/repos/cli/cli/releases/tags/v0", `{"tag_name": "v0", "published_at": null}`)
	n.JSON("api.releases.hashicorp.com", "/v1/releases/terraform/1.17.3", `{"version": "1.17.3", "timestamp_created": "2026-12-02T18:00:00Z"}`)
	n.JSON("registry.terraform.io", "/v1/providers/hashicorp/aws/6.74.0", `{"version": "6.74.0", "published_at": "2026-11-23T00:00:00Z"}`)
	n.JSON("registry.terraform.io", "/v1/providers/hashicorp/aws/6.75.0", `{"version": "6.75.0", "published_at": "soon"}`)
	n.JSON("api.github.com", "/advisories/GHSA-2345-6789-cfgh", `{"ghsa_id": "GHSA-2345-6789-cfgh", "severity": "critical", "withdrawn_at": "2026-12-01T00:00:00Z",
		"vulnerabilities": [{"package": {"ecosystem": "actions", "name": "o/r"}}, {"package": null}]}`)
	n.JSON("api.github.com", "/advisories/GHSA-2345-6789-cfgx", `{"ghsa_id": "GHSA-2345-6789-cfgx", "severity": "bad"}`)
	n.Route("api.releases.hashicorp.com", "/v1/releases/terraform/9.9.9", 200, "application/json", []byte(`{"version":`))
	s := fakeSource(n, "")

	if tl, err := s.Tool("gh@2.83.1", "cli", "cli", "v2.83.1"); err != nil || tl.Published != "2026-11-20" {
		t.Errorf("tool: %+v %v", tl, err)
	}
	if _, err := s.Tool("gh@0", "cli", "cli", "v0"); err == nil || !strings.Contains(err.Error(), "not a published release") {
		t.Errorf("draft: %v", err)
	}
	if _, err := s.Tool("x@1", "a b", "c", "v1"); err == nil {
		t.Error("a malformed repository name was asked for")
	}
	if r, err := s.Terraform("1.17.3"); err != nil || r.Released != "2026-12-02" {
		t.Errorf("terraform: %+v %v", r, err)
	}
	if _, err := s.Terraform("1.0.0"); err == nil || err.Error() != "no HashiCorp release of terraform 1.0.0" {
		t.Errorf("missing terraform: %v", err)
	}
	if _, err := s.Terraform("9.9.9"); err == nil || !strings.Contains(err.Error(), "malformed JSON") {
		t.Errorf("malformed: %v", err)
	}
	if r, err := s.Provider("registry.terraform.io/hashicorp/aws@6.74.0"); err != nil || r.Released != "2026-11-23" {
		t.Errorf("provider: %+v %v", r, err)
	}
	if _, err := s.Provider("registry.terraform.io/hashicorp/aws@6.75.0"); err == nil || !strings.Contains(err.Error(), "isn't a timestamp") {
		t.Errorf("bad date: %v", err)
	}
	if _, err := s.Provider("registry.opentofu.org/hashicorp/aws@6.74.0"); err == nil || !strings.Contains(err.Error(), "provider registry not supported") {
		t.Errorf("other registry: %v", err)
	}
	a, err := s.Advisory("GHSA-2345-6789-cfgh")
	if err != nil || a.Severity != "critical" || !a.Withdrawn || len(a.Packages) != 1 || a.Packages[0].Name != "o/r" {
		t.Errorf("advisory: %+v %v", a, err)
	}
	if _, err := s.Advisory("GHSA-2345-6789-cfgx"); err == nil {
		t.Error("an unknown severity passed")
	}
	if _, err := s.Advisory("GHSA-2345-6789-cfgq"); err == nil || err.Error() != "not in GitHub's global advisory database" {
		t.Errorf("missing advisory: %v", err)
	}
	if n.Count("evil.example") != 0 || n.Count("registry.opentofu.org") != 0 {
		t.Error("asked a host off the list")
	}
}

// goNet serves an index page of entries since 2026-12-04 with records base, base+1, ...
func goNet(t *testing.T, entries int, base int, failing map[int]bool) *fakenet.Net {
	n := fakenet.New(t)
	var lines []string
	for i := 0; i < entries; i++ {
		m := fmt.Sprintf("example.com/S%d", i)
		lines = append(lines, fmt.Sprintf(`{"Path":%q,"Version":"v1.0.0","Timestamp":"2026-12-04T00:00:%02dZ"}`, m, i))
		if !failing[i] {
			n.Route("sum.golang.org", "/lookup/example.com/!s"+fmt.Sprint(i)+"@v1.0.0", 200, "text/plain",
				[]byte(fmt.Sprintf("%d\n%s v1.0.0/go.mod h1:%s=\n\ntree\n", base+i, m, strings.Repeat("B", 43))))
		}
	}
	n.Route("index.golang.org", "/index", 200, "application/json", []byte(strings.Join(lines, "\n")+"\n"))
	return n
}

func goModule(n *fakenet.Net, path, escaped string, record int, infoTime string) {
	n.Route("sum.golang.org", "/lookup/"+escaped+"@v1.2.0", 200, "text/plain", []byte(fmt.Sprintf(
		"%d\n%s v1.2.0 h1:%s=\n%s v1.2.0/go.mod h1:%s=\n\ngo.sum database tree\n", record, path, strings.Repeat("S", 43), path, strings.Repeat("T", 43))))
	n.JSON("proxy.golang.org", "/"+escaped+"/@v/v1.2.0.info", `{"Version": "v1.2.0", "Time": "`+infoTime+`"}`)
}

// TestSourceGo: the first-seen boundary from 9 index samples, the lower median, young by record or by .info, the
// go.sum lines, case encoding, and the failures.
func TestSourceGo(t *testing.T) {
	// 17 entries: samples at 0, 2, 4, ..., 16, records 1000 to 1016; two fail, so 7 remain and the lower median is
	// the fourth of 1000, 1004, 1006, 1008, 1010, 1012, 1016: 1008.
	n := goNet(t, 17, 1000, map[int]bool{2: true, 14: true})
	goModule(n, "example.com/Old", "example.com/!old", 1007, "2026-10-01T00:00:00Z")
	goModule(n, "example.com/new", "example.com/new", 1008, "2026-10-01T00:00:00Z")
	goModule(n, "example.com/dated", "example.com/dated", 5, "2026-12-05T00:00:00Z")
	s := fakeSource(n, "")

	g, err := s.Go("example.com/Old", "v1.2.0")
	if err != nil || g.Released != "2026-10-01" || len(g.GoSum) != 2 || g.GoSum[1] != "example.com/Old v1.2.0/go.mod h1:"+strings.Repeat("T", 43)+"=" {
		t.Errorf("old: %+v %v", g, err)
	}
	if g, err := s.Go("example.com/new", "v1.2.0"); err != nil || g.Released != "2026-12-04" {
		t.Errorf("first seen at the boundary: %+v %v", g, err)
	}
	if g, err := s.Go("example.com/dated", "v1.2.0"); err != nil || g.Released != "2026-12-05" {
		t.Errorf("young by .info: %+v %v", g, err)
	}
	if _, err := s.Go("example.com/private", "v1.2.0"); err == nil || err.Error() != "example.com/private@v1.2.0 isn't in Go's checksum database: not public" {
		t.Errorf("private: %v", err)
	}
	if n.Count("index.golang.org") != 1 {
		t.Errorf("%d index pages read, not 1", n.Count("index.golang.org"))
	}
	for _, r := range n.Requests() {
		if r.Host == "index.golang.org" && r.Query != "since=2026-12-04T00%3A00%3A00Z&limit=2000" {
			t.Errorf("index query %q", r.Query)
		}
	}

	n = goNet(t, 8, 1000, nil)
	goModule(n, "example.com/x", "example.com/x", 1, "2026-10-01T00:00:00Z")
	if _, err := fakeSource(n, "").Go("example.com/x", "v1.2.0"); err == nil || !strings.Contains(err.Error(), "Go's first-seen boundary: the index gave 8 entries") {
		t.Errorf("short index: %v", err)
	}
	n = goNet(t, 9, 1000, map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true})
	goModule(n, "example.com/x", "example.com/x", 1, "2026-10-01T00:00:00Z")
	if _, err := fakeSource(n, "").Go("example.com/x", "v1.2.0"); err == nil || !strings.Contains(err.Error(), "4 of 9 sample lookups succeeded") {
		t.Errorf("too few samples: %v", err)
	}

	n = fakenet.New(t)
	n.Route("sum.golang.org", "/lookup/example.com/gone@v1.2.0", 410, "", nil)
	n.Route("sum.golang.org", "/lookup/example.com/bad@v1.2.0", 200, "", []byte("12\nexample.com/other v1.2.0 h1:x=\n"))
	s = fakeSource(n, "")
	if _, err := s.Go("example.com/gone", "v1.2.0"); err == nil || !strings.Contains(err.Error(), "not public") {
		t.Errorf("410: %v", err)
	}
	if _, err := s.Go("example.com/bad", "v1.2.0"); err == nil || !strings.Contains(err.Error(), "malformed lookup") {
		t.Errorf("malformed lookup: %v", err)
	}
}

func TestEscapePath(t *testing.T) {
	if got := escapePath("github.com/Azure/azure-sdk-for-go@v1.0.0-RC1"); got != "github.com/!azure/azure-sdk-for-go@v1.0.0-!r!c1" {
		t.Errorf("escape: %s", got)
	}
}

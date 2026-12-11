package meta

import (
	"errors"
	"strings"
	"testing"
)

const sample = `{"actions": {"actions/checkout@1111111111111111111111111111111111111111": {"tag": "v7.0.1", "released": "2026-07-20"}},
 "images": {"docker.io/library/debian@sha256:1111111111111111111111111111111111111111111111111111111111111111": {"platforms": ["linux/amd64", "linux/arm64"], "created": "2026-11-23"}},
 "tools": {"terraform@1.17.3": {"published": "2026-12-02"}},
 "go": {"example.com/young@v1.2.0": {"released": "2099-01-01", "gosum": ["example.com/young v1.2.0/go.mod h1:x"]}},
 "terraform": {"terraform@1.17.3": {"released": "2026-12-02"}},
 "providers": {"registry.terraform.io/hashicorp/aws@6.74.0": {"released": "2026-11-23"}},
 "advisories": {"GHSA-2345-6789-cfgh": {"severity": "critical", "withdrawn": false, "packages": [{"ecosystem": "go", "name": "example.com/young"}]}}}`

func TestParseRecorded(t *testing.T) {
	r, err := ParseRecorded([]byte(sample))
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.Action("actions", "checkout", "1111111111111111111111111111111111111111", "v7.0.1")
	if err != nil || a.Tag != "v7.0.1" || a.Released != "2026-07-20" {
		t.Errorf("action: %+v %v", a, err)
	}
	a, _ = r.Action("actions", "checkout", "1111111111111111111111111111111111111111", "v7.0.0")
	if a.Tag != "" {
		t.Errorf("another tag resolved: %+v", a)
	}
	if _, err := r.Action("actions", "cache", "1111111111111111111111111111111111111111", "v1"); !errors.Is(err, ErrNotRecorded) {
		t.Errorf("missing action: %v", err)
	}
	i, err := r.Image("docker.io/library/debian@sha256:1111111111111111111111111111111111111111111111111111111111111111")
	if err != nil || !i.Index || len(i.Platforms) != 2 || i.Created != "2026-11-23" {
		t.Errorf("image: %+v %v", i, err)
	}
	if g, err := r.Go("example.com/young", "v1.2.0"); err != nil || g.Released != "2099-01-01" || len(g.GoSum) != 1 {
		t.Errorf("go: %+v %v", g, err)
	}
	if v, err := r.Terraform("1.17.3"); err != nil || v.Released != "2026-12-02" {
		t.Errorf("terraform: %+v %v", v, err)
	}
	if p, err := r.Provider("registry.terraform.io/hashicorp/aws@6.74.0"); err != nil || p.Released != "2026-11-23" {
		t.Errorf("provider: %+v %v", p, err)
	}
	if ad, err := r.Advisory("GHSA-2345-6789-cfgh"); err != nil || ad.Severity != "critical" || ad.Packages[0].Name != "example.com/young" {
		t.Errorf("advisory: %+v %v", ad, err)
	}
}

func TestParseRecordedStrict(t *testing.T) {
	bad := []string{
		`{"unknown": {}}`,
		`{"actions": {"a/b@1": {"tag": "v1", "released": "2026-07-20", "extra": 1}}}`,
		`{"actions": {"a/b@1": {"tag": "v1", "released": "20 July"}}}`,
		`{"actions": {"a/b@1": {"released": "2026-07-20"}}}`,
		`{"images": {"x": {"platforms": ["linux/arm64/v8"]}}}`,
		`{"advisories": {"GHSA-2345-6789-cfgh": {"severity": "severe"}}}`,
		`{} {}`,
		`[`,
	}
	for _, b := range bad {
		if _, err := ParseRecorded([]byte(b)); err == nil {
			t.Errorf("accepted %s", b)
		}
	}
	if _, err := ParseRecorded([]byte(strings.TrimSpace(" {} "))); err != nil {
		t.Errorf("empty object: %v", err)
	}
}

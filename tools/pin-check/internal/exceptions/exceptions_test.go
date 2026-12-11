package exceptions

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/pin-check/internal/meta"
	"github.com/andreibadescu/polycloud/tools/pin-check/internal/scan"
)

var img = "docker.io/library/debian@sha256:" + strings.Repeat("a", 64)

func read(data string) ([]Entry, []string) {
	entries, finds := Read(scan.File{Rel: "contracts/pin-exceptions.yaml", Data: data})
	var got []string
	for _, f := range finds {
		got = append(got, f.String())
	}
	return entries, got
}

func TestReadLayout(t *testing.T) {
	const p = "contracts/pin-exceptions.yaml:"
	cases := []struct {
		data    string
		entries int
		finds   []string
	}{
		{"exceptions: []\n", 0, nil},
		{"exceptions:\n", 0, nil},
		{"exceptions:\n  - pin: " + img + "\n    advisory: https://github.com/advisories/GHSA-2345-6789-cfgh\n", 1, nil},
		{"", 0, []string{p + "1: exceptions: -: an empty exceptions file"}},
		{"exceptions: []\n  - pin: x\n", 0, []string{p + "2: exceptions: -: a line after exceptions: []"}},
		{"exception:\n", 0, []string{p + "1: exceptions: -: the file must start with exceptions: or be exceptions: []"}},
		{"exceptions:\n  - pin: " + img + "\n", 0, []string{p + "2: exceptions: " + img + ": no advisory line after the pin"}},
		{"exceptions:\n  - pin: a@1\n  - pin: b@1\n    advisory: https://x\n", 0, []string{p + "2: exceptions: a@1: no advisory line after the pin"}},
		{"exceptions:\n  # a comment\n", 0, []string{p + `2: exceptions: -: not the exceptions layout: entries of "  - pin: <token>" and "    advisory: https://<url>"`}},
		{"exceptions:\n  - pin: \"a@1\"\n    advisory: https://x\n", 0, []string{p + `2: exceptions: -: not the exceptions layout: entries of "  - pin: <token>" and "    advisory: https://<url>"`, p + `3: exceptions: -: not the exceptions layout: entries of "  - pin: <token>" and "    advisory: https://<url>"`}},
		{"exceptions:\n  - pin: a@1\n    advisory: http://x\n", 0, []string{p + "2: exceptions: a@1: no advisory line after the pin", p + `3: exceptions: -: not the exceptions layout: entries of "  - pin: <token>" and "    advisory: https://<url>"`}},
	}
	for _, c := range cases {
		entries, got := read(c.data)
		if len(entries) != c.entries || !reflect.DeepEqual(got, c.finds) {
			t.Errorf("%q: %d entries, findings %q, want %d, %q", c.data, len(entries), got, c.entries, c.finds)
		}
	}
}

func TestKnownForm(t *testing.T) {
	good := []string{
		img, "terraform@1.17.3", "apt-snapshot@20261123T000000Z", "actions/checkout@" + strings.Repeat("1", 40),
		"golang.org/x/text@v0.3.0", "example.com/young@v1.2.0-0.20261204002210-a27ce874fc27",
		"github.com/x/y@v2.0.0+incompatible", "registry.terraform.io/hashicorp/aws@6.74.0",
	}
	for _, g := range good {
		if !KnownForm(g) {
			t.Errorf("KnownForm(%q) = false", g)
		}
	}
	bad := []string{"example.com/thing", "docker.io/alpine@sha256:" + strings.Repeat("a", 64), "actions/checkout@v7.0.1",
		"Terraform@1", "golang.org/x@v1", "x"}
	for _, b := range bad {
		if KnownForm(b) {
			t.Errorf("KnownForm(%q) = true", b)
		}
	}
}

type source struct{ *meta.Recorded }

func TestCheck(t *testing.T) {
	rec, err := meta.ParseRecorded([]byte(`{"advisories": {
		"GHSA-2345-6789-cfgh": {"severity": "critical", "withdrawn": false, "packages": [{"ecosystem": "actions", "name": "Actions/Checkout"}]},
		"GHSA-jmpq-rvwx-2345": {"severity": "critical", "withdrawn": false, "packages": [{"ecosystem": "go", "name": "example.com/other"}]},
		"GHSA-6789-cfgh-jmpq": {"severity": "unknown", "withdrawn": false}}}`))
	if err != nil {
		t.Fatal(err)
	}
	action := "actions/checkout@" + strings.Repeat("1", 40)
	mod := "example.com/young@v1.2.0"
	adv := func(id string) string { return "https://github.com/advisories/" + id }
	entries := []Entry{
		{Pin: action, Advisory: adv("GHSA-2345-6789-cfgh"), Line: 2},
		{Pin: mod, Advisory: adv("GHSA-jmpq-rvwx-2345"), Line: 4},
		{Pin: img, Advisory: adv("GHSA-6789-cfgh-jmpq"), Line: 6},
		{Pin: "terraform@1.17.3", Advisory: adv("GHSA-cfgh-jmpq-rvwx"), Line: 8},
		{Pin: "terraform@1.17.3", Advisory: adv("GHSA-2345-6789-cfgh"), Line: 10},
		{Pin: "golang.org/x/text@v0.3.0", Advisory: adv("GHSA-2345-6789-cfgh"), Line: 12},
	}
	pins := map[string]*PinState{
		action:                     {Needed: true, Packages: []meta.Package{{Ecosystem: "actions", Name: "actions/checkout"}}},
		mod:                        {Needed: true, Packages: []meta.Package{{Ecosystem: "go", Name: "example.com/young"}}},
		img:                        {Needed: true},
		"terraform@1.17.3":         {Needed: true},
		"golang.org/x/text@v0.3.0": {Needed: false},
	}
	valid, finds := Check("e.yaml", entries, pins, source{rec})
	var got []string
	for _, f := range finds {
		got = append(got, f.String())
	}
	want := []string{
		"e.yaml:4: exceptions: " + mod + ": advisory GHSA-jmpq-rvwx-2345 doesn't name go example.com/young",
		"e.yaml:6: exceptions: " + img + ": advisory GHSA-6789-cfgh-jmpq is unknown, not critical",
		"e.yaml:8: metadata: terraform@1.17.3: advisory GHSA-cfgh-jmpq-rvwx: not in the recorded metadata",
		"e.yaml:10: exceptions: terraform@1.17.3: the pin is listed twice",
		"e.yaml:12: exceptions: golang.org/x/text@v0.3.0: no longer needed: every occurrence of the pin is at least 7 days old",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("findings =\n%q\nwant\n%q", got, want)
	}
	if !reflect.DeepEqual(valid, map[string]string{action: adv("GHSA-2345-6789-cfgh")}) {
		t.Errorf("valid = %v", valid)
	}
}

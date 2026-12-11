package plancheck

import (
	"strings"
	"testing"
)

func TestModuleAddress(t *testing.T) {
	for in, want := range map[string]string{
		"":                           "",
		"module.a":                   "module.a",
		"module.a[0].module.b":       "module.a.module.b",
		`module.a["x.y"]`:            "module.a",
		`module.a["q\"]"]`:           "module.a",
		`module.a["b\\"].module.c-d`: "module.a.module.c-d",
		"module._x[12]":              "module._x",
	} {
		if got, ok := moduleAddress(in); !ok || got != want {
			t.Errorf("moduleAddress(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"module.zzcanaryzz[", "module.", "module", "mod.a", "module.a.", "module.a..module.b", "module.1a",
		"module.a[x]", "module.a[]", `module.a["x"`, `module.a["x\n"]`, `module.a["x"]x`, "module.a[0]module.b",
		"aws_s3_bucket.x", "module.a.aws_s3_bucket.x", ".module.a", "module.a b",
	} {
		if got, ok := moduleAddress(in); ok {
			t.Errorf("moduleAddress(%q) = %q, want a refusal", in, got)
		}
	}
}

func TestUnknown(t *testing.T) {
	for _, c := range []struct {
		json        string
		unknown, ok bool
	}{
		{`true`, true, true},
		{`false`, false, true},
		{`{}`, false, true},
		{`{"a": false, "b": {"c": []}}`, false, true},
		{`{"a": {"b": [false, true]}}`, true, true},
		{`[{"x": true}]`, true, true},
		{`"true"`, false, false},
		{`{"a": 1}`, false, false},
		{`null`, false, false},
	} {
		unknown, ok := containsTrue(decodeAny(t, []byte(c.json)))
		if unknown != c.unknown || ok != c.ok {
			t.Errorf("containsTrue(%s) = %v, %v; want %v, %v", c.json, unknown, ok, c.unknown, c.ok)
		}
	}

	ch := &Change{
		Index: 4,
		After: decodeAny(t, []byte(`{"a": "x", "n": null, "m": {"k": "v"}, "s": 1}`)).(map[string]any),
		AfterUnknown: decodeAny(t, []byte(
			`{"m": {"k": true}, "u": true, "e": {}, "w": "true"}`)).(map[string]any),
	}
	for name, want := range map[string]attrState{
		"a": attrKnown, "n": attrNull, "m": attrUnknown, "u": attrUnknown, "e": attrNull, "z": attrAbsent,
		"s": attrKnown,
	} {
		if st, _, err := ch.attr(name); err != nil || st != want {
			t.Errorf("attr(%q) = %v, %v; want %v", name, st, err, want)
		}
	}
	if _, _, err := ch.attr("w"); err == nil ||
		err.Error() != "plan: resource_changes[4].change.after_unknown.w: unexpected type" {
		t.Errorf("attr of a string in after_unknown: %v", err)
	}
	if _, _, err := ch.attrString("s"); err == nil ||
		err.Error() != "plan: resource_changes[4].change.after.s: unexpected type" {
		t.Errorf("attrString of a number: %v", err)
	}
	if st, v, err := ch.attrString("a"); err != nil || st != attrKnown || v != "x" {
		t.Errorf("attrString(a) = %v, %q, %v", st, v, err)
	}
}

// planWith returns a minimal plan JSON whose resource_changes are changes and whose root module holds resources.
func planWith(changes, resources, extra string) string {
	return `{"format_version": "1.2", "configuration": {"root_module": {"resources": [` + resources + `]}}, ` +
		`"resource_changes": [` + changes + `]` + extra + `}`
}

func TestActions(t *testing.T) {
	cases := map[string]struct{ ok, checked bool }{
		`["no-op"]`: {true, true}, `["create"]`: {true, true}, `["update"]`: {true, true},
		`["delete", "create"]`: {true, true}, `["create", "delete"]`: {true, true},
		`["create", "forget"]`: {true, true}, `["forget", "create"]`: {true, true},
		`["read"]`: {true, false}, `["delete"]`: {true, false}, `["forget"]`: {true, false},
		`[]`: {false, false}, `["create", "update"]`: {false, false}, `["delete", "delete"]`: {false, false},
		`["teleport"]`: {false, false}, `["create", "create"]`: {false, false}, `["Open"]`: {false, false},
	}
	for actions, want := range cases {
		doc := planWith(`{"address": "aws_vpc.a", "mode": "managed", "type": "aws_vpc", "name": "a", `+
			`"provider_name": "p", "change": {"actions": `+actions+`, "after": {}}}`,
			`{"address": "aws_vpc.a", "mode": "managed", "type": "aws_vpc", "name": "a"}`, "")
		p, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/aws/network")
		if err != nil {
			t.Errorf("%s: %v", actions, err)
			continue
		}
		if ch := p.Changes[0]; ch.ActionOK != want.ok || ch.Checked != want.checked {
			t.Errorf("%s: action list known %v, checked %v; want %v, %v", actions, ch.ActionOK, ch.Checked,
				want.ok, want.checked)
		}
	}
	// A data source's read is never checked, and a delete reads no planned value.
	doc := planWith(`{"address": "data.aws_vpc.a", "mode": "data", "type": "aws_vpc", "name": "a", `+
		`"provider_name": "p", "change": {"actions": ["read"]}}, {"address": "aws_vpc.b", "mode": "managed", `+
		`"type": "aws_vpc", "name": "b", "provider_name": "p", "change": {"actions": ["delete"], "after": null}}`, "", "")
	p, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/aws/network")
	if err != nil || p.checkedCount() != 0 {
		t.Errorf("a read and a delete: %v, %d checked", err, p.checkedCount())
	}
}

func TestConfigurationWalk(t *testing.T) {
	doc := `{"format_version": "1.2", "configuration": {"root_module": {"resources": [
	  {"address": "aws_vpc.a", "mode": "managed", "type": "aws_vpc", "name": "a"}],
	  "module_calls": {"net": {"source": "../../modules/net", "module": {
	    "resources": [{"address": "aws_subnet.s", "mode": "managed", "type": "aws_subnet", "name": "s"}],
	    "module_calls": {"inner": {"source": "./inner", "module": {
	      "resources": [{"address": "data.aws_ami.x", "mode": "data", "type": "aws_ami", "name": "x"}]}},
	      "far": {"source": "../../../tools/x", "module": {}}}}},
	  "remote": {"source": "terraform-aws-modules/vpc/aws", "module": {
	    "module_calls": {"sub": {"source": "./modules/sub", "module": {}}}}}}}},
	  "resource_changes": [{"address": "module.net[0].aws_subnet.s", "module_address": "module.net[0]",
	    "mode": "managed", "type": "aws_subnet", "name": "s", "provider_name": "p",
	    "change": {"actions": ["create"], "after": {}}}]}`
	p, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/aws/network")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range p.Modules {
		got = append(got, m.Path+"="+m.Dir+map[bool]string{true: " ok", false: " refused"}[m.SourceOK])
	}
	want := "=infra/aws/network ok, module.net=infra/modules/net ok, module.net.module.far=tools/x refused, " +
		"module.net.module.inner=infra/modules/net/inner ok, module.remote= refused, module.remote.module.sub= refused"
	if strings.Join(got, ", ") != want {
		t.Errorf("modules %q,\nwant %q", strings.Join(got, ", "), want)
	}
	var addresses []string
	for _, r := range p.Resources {
		addresses = append(addresses, r.Address)
	}
	want = "aws_vpc.a, module.net.aws_subnet.s, module.net.module.inner.data.aws_ami.x"
	if got := strings.Join(addresses, ", "); got != want {
		t.Errorf("absolute addresses %q", got)
	}
	if ch := p.Changes[0]; ch.Config == nil || ch.Config.Address != "module.net.aws_subnet.s" {
		t.Errorf("the change found %+v", ch.Config)
	}

	// A change in a module call that the configuration doesn't hold has no configuration resource.
	doc = planWith(`{"address": "module.other.aws_vpc.a", "module_address": "module.other", "mode": "managed", `+
		`"type": "aws_vpc", "name": "a", "provider_name": "p", "change": {"actions": ["create"], "after": {}}}`,
		`{"address": "aws_vpc.a", "mode": "managed", "type": "aws_vpc", "name": "a"}`, "")
	if _, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/aws/network"); err == nil ||
		err.Error() != "plan: resource_changes[0]: has no configuration resource" {
		t.Errorf("a change in another module: %v", err)
	}

	// A module call's name is a Terraform identifier, and modules nest at most 32 levels.
	doc = `{"format_version": "1.2", "configuration": {"root_module": {"module_calls": {"a b": {"source": "./x"}}}}}`
	if _, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/aws/network"); err == nil ||
		err.Error() != "plan: configuration.root_module.module_calls: not a module address" {
		t.Errorf("a module call name with a space: %v", err)
	}
	nest := func(levels int) string {
		s := `{}`
		for i := 0; i < levels; i++ {
			s = `{"module_calls": {"m": {"source": "./m", "module": ` + s + `}}}`
		}
		return `{"format_version": "1.2", "configuration": {"root_module": ` + s + `}}`
	}
	if _, err := parsePlan(decodeAny(t, []byte(nest(32))).(map[string]any), "infra/aws/network"); err != nil {
		t.Errorf("32 levels: %v", err)
	}
	if _, err := parsePlan(decodeAny(t, []byte(nest(33))).(map[string]any), "infra/aws/network"); err == nil ||
		!strings.HasSuffix(err.Error(), ": modules nested deeper than 32") {
		t.Errorf("33 levels: %v", err)
	}
}

func TestPriorStateProjects(t *testing.T) {
	doc := planWith("", "", `, "prior_state": {"values": {"root_module": {
	  "resources": [
	    {"mode": "data", "type": "google_project", "values":
	      {"project_id": "pc-gcp0-lab-k3x9", "billing_account": "012345-567890-ABCDEF"}},
	    {"mode": "data", "type": "google_compute_network", "values": {"project": "x"}},
	    {"mode": "managed", "type": "google_project", "values": {"project_id": "pc-gcp0-persist-k3x9"}}],
	  "child_modules": [{"resources": [], "child_modules": [{"resources": [
	    {"mode": "data", "type": "google_project", "values":
	      {"project_id": "pc-gcp0-other-k3x9", "billing_account": null}}]}]}]}}}`)
	p, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/gcp/network")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, dp := range p.DataProjects {
		billing := "<nil>"
		if dp.BillingAccount != nil {
			billing = *dp.BillingAccount
		}
		got = append(got, *dp.ProjectID+"="+billing)
	}
	if strings.Join(got, ", ") != "pc-gcp0-lab-k3x9=012345-567890-ABCDEF, pc-gcp0-other-k3x9=<nil>" {
		t.Errorf("data projects %q", got)
	}

	// Values of other data sources and of managed resources aren't read, so their types don't matter.
	doc = planWith("", "", `, "prior_state": {"values": {"root_module": {"resources": [
	  {"mode": "data", "type": "google_compute_network", "values": "x"},
	  {"mode": "managed", "type": "google_project", "values": 1}]}}}`)
	if _, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/gcp/network"); err != nil {
		t.Errorf("other resources' values: %v", err)
	}
	doc = planWith("", "", `, "prior_state": {"values": {"root_module": {"child_modules": [{"resources": [
	  {"mode": "data", "type": "google_project", "values": {"billing_account": 7}}]}]}}}`)
	if _, err := parsePlan(decodeAny(t, []byte(doc)).(map[string]any), "infra/gcp/network"); err == nil ||
		err.Error() != "plan: prior_state.values.root_module.child_modules[0].resources[0].values.billing_account: "+
			"unexpected type" {
		t.Errorf("a billing account that isn't a string: %v", err)
	}
}

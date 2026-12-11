package plancheck

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// readRepo returns a file of the real repository.
func readRepo(t *testing.T, rel string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// parseDoc parses a document that must be in the subset.
func parseDoc(t *testing.T, doc string) *Node {
	t.Helper()
	root, err := parseYAML([]byte(doc))
	if err != nil {
		t.Fatalf("parseYAML: %v", err)
	}
	return root
}

// realContracts reads the real sites, tenants, cost policy and rules.
func realContracts(t *testing.T) *contracts {
	t.Helper()
	c, err := loadContracts(repoRoot)
	if err != nil {
		t.Fatalf("loadContracts: %v", err)
	}
	return c
}

// replaceOnce replaces old, which must occur, by new in s.
func replaceOnce(t *testing.T, s, old, new string) string {
	t.Helper()
	if !strings.Contains(s, old) {
		t.Fatalf("%q not found", old)
	}
	return strings.Replace(s, old, new, 1)
}

func TestRulesReal(t *testing.T) {
	r := realContracts(t).rules
	if len(r.Types) != 21 || len(r.TypeNames) != 21 || r.TypeNames[0] != "generic" {
		t.Errorf("%d types (%d names, first %q), want 21 with generic first", len(r.Types), len(r.TypeNames),
			r.TypeNames[0])
	}
	if len(r.Patterns) != 9 {
		t.Errorf("%d patterns, want 9", len(r.Patterns))
	}
	if !r.Patterns["token"].MatchString("aws-network") || r.Patterns["token"].MatchString("aws--network") {
		t.Error("patterns.token doesn't match as naming-tags 3.7 says")
	}
	if got := strings.Join(r.TagKeys, ","); got != "project,session,site,tenant,package,stack,expires" {
		t.Errorf("tag_keys %q", got)
	}
	if r.Limits != (Limits{TagValue: 63, Stack: 24, LabTags: 10}) {
		t.Errorf("limits %+v", r.Limits)
	}
	if r.Defaults.Form != "hyphen" || r.Defaults.Min != 1 || r.Defaults.Max != 32 {
		t.Errorf("defaults %+v", r.Defaults)
	}
	if s3 := r.Types["aws_s3_bucket"]; s3.Form != "s3-account-regional" || s3.Min != 3 || s3.Max != 63 || !s3.Global {
		t.Errorf("aws_s3_bucket %+v", s3)
	}
	if p := r.Types["google_project"]; strings.Join(p.Forbidden, ",") != "google,ssl,null,undefined" {
		t.Errorf("google_project forbidden %q", p.Forbidden)
	}
	if aks := r.Types["azurerm_kubernetes_cluster"]; aks.NodeResourceGroupMax != 80 {
		t.Errorf("azurerm_kubernetes_cluster node_resource_group_max %d, want 80", aks.NodeResourceGroupMax)
	}
	if !r.extraKeyAllowed("Name", "aws_vpc") || r.extraKeyAllowed("Name", "google_project") ||
		!r.extraKeyAllowed("scope", "google_project") || r.extraKeyAllowed("scope", "google_storage_bucket") ||
		r.extraKeyAllowed("owner", "aws_vpc") {
		t.Error("extra_keys don't apply as their values say")
	}
	if len(r.Scopes) != 2 || len(r.Components) != 62 {
		t.Errorf("%d scopes and %d components, want 2 and 62", len(r.Scopes), len(r.Components))
	}
}

func TestRulesRefused(t *testing.T) {
	real := readRepo(t, pathRules)
	cases := []struct{ name, doc, want string }{
		{"an unknown top-level key", real + "owners: x\n",
			"the top level holds an unknown key at line " + lineCount(real, 1)},
		{"an unknown type field", replaceOnce(t, real, "  aws_lb:\n    form: hyphen\n",
			"  aws_lb:\n    form: hyphen\n    style: x\n"),
			"types holds an unknown key at line " + lineOf(t, real, "  aws_lb:\n", 2)},
		{"an unknown form", replaceOnce(t, real, "  aws_lb:\n    form: hyphen\n", "  aws_lb:\n    form: dotted\n"),
			"types holds a missing or unknown form at line " + lineOf(t, real, "  aws_lb:\n", 1)},
		{"a missing form", replaceOnce(t, real, "  aws_lb:\n    form: hyphen\n", "  aws_lb:\n"),
			"types holds a missing or unknown form at line " + lineOf(t, real, "  aws_lb:\n", 0)},
		{"a missing pattern", replaceOnce(t, real, "  token: \"^[a-z][a-z0-9]*(-[a-z0-9]+)*$\"\n", ""),
			"patterns.token is missing or not a string"},
		{"an unanchored pattern", replaceOnce(t, real, "  token: \"^[a-z][a-z0-9]*(-[a-z0-9]+)*$\"\n",
			"  token: \"[a-z][a-z0-9]*(-[a-z0-9]+)*\"\n"),
			"patterns.token is not anchored with ^ and $"},
		{"a pattern that doesn't compile", replaceOnce(t, real, "  suffix: \"^[0-9a-z]{4}$\"\n",
			"  suffix: \"^[0-9a-z{4}$\"\n"),
			"patterns.suffix does not compile"},
		{"an unknown pattern", replaceOnce(t, real, "patterns:\n", "patterns:\n  other: \"^x$\"\n"),
			"patterns holds an unknown key at line 4"},
		{"six tag keys", replaceOnce(t, real, "  - expires\n", ""),
			"tag_keys is missing or not a list of seven strings"},
		{"an unknown limit", replaceOnce(t, real, "  lab_tags: 10\n", "  lab_tags: 10\n  names: 3\n"),
			"limits holds an unknown key at line " + lineOf(t, real, "  lab_tags: 10\n", 1)},
		{"a zero limit", replaceOnce(t, real, "  stack: 24\n", "  stack: 0\n"),
			"limits.stack is missing or not a positive integer"},
		{"an extra key of another provider", replaceOnce(t, real, "  Name: aws\n", "  Name: azure\n"),
			"extra_keys holds a value that is neither a provider code nor a type at line " +
				lineOf(t, real, "  Name: aws\n", 0)},
		{"a string max", replaceOnce(t, real, "defaults:\n  form: hyphen\n  max: 32\n",
			"defaults:\n  form: hyphen\n  max: \"32\"\n"),
			"defaults holds a missing or non-integer max at line " + lineOf(t, real, "defaults:\n", 2)},
		{"a global that isn't a boolean", replaceOnce(t, real, "    global: true\n", "    global: \"true\"\n"),
			"types holds a non-boolean global at line " + lineOf(t, real, "    global: true\n", 0)},
		{"a type that isn't a mapping", replaceOnce(t, real, "  generic:\n    form: hyphen\n    max: 32\n",
			"  generic: hyphen\n"),
			"types holds an entry that is not a mapping at line " + lineOf(t, real, "  generic:\n", 0)},
		{"a top level that isn't a mapping", "- x\n", "the top level is not a mapping"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := parseRules(pathRules, parseDoc(t, c.doc))
			if want := pathRules + ": " + c.want; err == nil || err.Error() != want {
				t.Errorf("got %v, want %s", err, want)
			}
		})
	}
}

// lineCount is the line of a key appended to s plus extra-1.
func lineCount(s string, extra int) string {
	return strconv.Itoa(strings.Count(s, "\n") + extra)
}

// lineOf is the line of the first occurrence of text in s, plus offset, as a string.
func lineOf(t *testing.T, s, text string, offset int) string {
	t.Helper()
	i := strings.Index(s, text)
	if i < 0 {
		t.Fatalf("%q not found", text)
	}
	return strconv.Itoa(strings.Count(s[:i], "\n") + 1 + offset)
}

func TestContractsReal(t *testing.T) {
	c := realContracts(t)
	if len(c.sites.Codes) != 24 {
		t.Errorf("%d sites, want 24", len(c.sites.Codes))
	}
	if s := c.sites.ByCode["aws2"]; s.Provider != "aws" || s.Region != "us-east-2" || len(s.Zones) != 3 {
		t.Errorf("aws2 %+v", s)
	}
	if s := c.sites.ByCode["gcp0"]; s.Provider != "gcp" || s.Region != "" || len(s.Zones) != 0 {
		t.Errorf("gcp0 %+v, want gcp with no region or zones", s)
	}
	regions, zones := c.sites.placements("gcp")
	if got := strings.Join(regions, ","); got != "us-central1,us-east4" {
		t.Errorf("Google Cloud regions %q", got)
	}
	if got := strings.Join(zones, ","); got != "us-central1-a,us-central1-b,us-central1-c,us-east4-a,us-east4-b,us-east4-c" {
		t.Errorf("Google Cloud zones %q", got)
	}
	if got := strings.Join(c.tenants.Codes, ","); got != "platform,shop,stream,social,bank" {
		t.Errorf("tenants %q", got)
	}
	if *c.policy != (CostPolicy{MarginHours: 3, CapHours: 12}) {
		t.Errorf("cost policy %+v, want margin 3 and cap 12", *c.policy)
	}
}

func TestContractsRefused(t *testing.T) {
	policy := readRepo(t, pathCostPolicy)
	sites := readRepo(t, pathSites)
	cases := []struct {
		name, file, want string
		parse            func(string, *Node) error
		doc              string
	}{
		{"a cap below the margin", pathCostPolicy, "session.expiry_cap_hours is less than session.expiry_margin_hours",
			func(f string, n *Node) error { _, err := parseCostPolicy(f, n); return err },
			replaceOnce(t, policy, "expiry_cap_hours: 12", "expiry_cap_hours: 2")},
		{"no margin", pathCostPolicy, "session.expiry_margin_hours is missing or not a positive integer",
			func(f string, n *Node) error { _, err := parseCostPolicy(f, n); return err },
			replaceOnce(t, policy, "  expiry_margin_hours: 3\n", "")},
		{"a site without a provider", pathSites,
			"sites holds an entry without a provider at line " + lineOf(t, sites, "  gh0:\n", 0),
			func(f string, n *Node) error { _, err := parseSites(f, n); return err },
			replaceOnce(t, sites, "  gh0:\n    provider: gh\n", "  gh0:\n")},
		{"a zone that isn't a string", pathSites,
			"sites holds zones that are not a mapping of strings at line " + lineOf(t, sites, "    zones:\n", 0),
			func(f string, n *Node) error { _, err := parseSites(f, n); return err },
			replaceOnce(t, sites, "      z1: \"1\"\n", "      z1: 1\n")},
		{"no tenants", pathTenants, "tenants is missing or not a mapping",
			func(f string, n *Node) error { _, err := parseTenants(f, n); return err },
			"version: 1\nshared: platform\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.parse(c.file, parseDoc(t, c.doc))
			if want := c.file + ": " + c.want; err == nil || err.Error() != want {
				t.Errorf("got %v, want %s", err, want)
			}
		})
	}
}

func TestRunExamples(t *testing.T) {
	str := func(p *string) string {
		if p == nil {
			return "<nil>"
		}
		return *p
	}
	cases := []struct {
		file, instance string
		want           string // kind id started planned expires listed class package
	}{
		{"session.yaml", "aws1-network", "session s-20261215-01 2026-12-15T18:00:00Z 2026-12-15T23:00:00Z " +
			"2026-12-16T02:00:00Z true session aws-network"},
		{"session.yaml", "aws2-network", "session s-20261215-01 2026-12-15T18:00:00Z 2026-12-15T23:00:00Z " +
			"2026-12-16T02:00:00Z false <nil> <nil>"},
		{"create.yaml", "aws0-account", "create r-20261212-01 2026-12-12T09:00:00Z <nil> <nil> true baseline " +
			"aws-account"},
		{"destroy.yaml", "aws0-account", "destroy r-20261220-01 2026-12-20T08:00:00Z <nil> <nil> false <nil> <nil>"},
		{"close.yaml", "aws1-network", "close r-20261216-01 2026-12-16T10:00:00Z <nil> <nil> false <nil> <nil>"},
	}
	for _, c := range cases {
		path := filepath.Join(repoRoot, "contracts/examples/runs", c.file)
		r, err := loadRunRecord(path, c.instance)
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
			continue
		}
		got := strings.Join([]string{r.Kind, str(r.ID), str(r.StartedAt), str(r.PlannedEnd), str(r.ExpiresAt),
			map[bool]string{true: "true", false: "false"}[r.Listed], str(r.Class), str(r.Package)}, " ")
		if got != c.want {
			t.Errorf("%s for %s: got %q, want %q", c.file, c.instance, got, c.want)
		}
	}

	refused := []struct{ name, doc, want string }{
		{"no kind", "version: 1\nid: r-20261212-01\n", "kind is missing or not a run kind"},
		{"another kind", "kind: apply\n", "kind is missing or not a run kind"},
		{"a kind that isn't a string", "kind: 1\n", "kind is missing or not a run kind"},
		{"instances not a mapping", "kind: create\ninstances: x\n", "instances is not a mapping"},
		{"the instance not a mapping", "kind: create\ninstances:\n  aws0-account: x\n",
			"instances.aws0-account is not a mapping"},
		{"a top level that isn't a mapping", "- kind\n", "the top level is not a mapping"},
	}
	for _, c := range refused {
		_, err := parseRunRecord("run.yaml", parseDoc(t, c.doc), "aws0-account")
		if want := "run.yaml: " + c.want; err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", c.name, err, want)
		}
	}
	// Another instance's entry isn't read.
	if _, err := parseRunRecord("run.yaml", parseDoc(t, "kind: create\ninstances:\n  other: x\n"),
		"aws0-account"); err != nil {
		t.Errorf("another instance's entry: %v", err)
	}
}

func TestAccountsExamples(t *testing.T) {
	cases := []struct{ file, provider, values, unfilled string }{
		{"aws.yaml", "aws", "", "account_id"},
		{"aws-filled.yaml", "aws", "account_id=123456789012", ""},
		{"azure.yaml", "azure", "", "tenant_id,subscription_id"},
		{"azure-filled.yaml", "azure",
			"subscription_id=22222222-2222-2222-2222-222222222222,tenant_id=11111111-1111-1111-1111-111111111111", ""},
		{"gcp.yaml", "gcp", "", "billing_account_id"},
		{"gcp-filled.yaml", "gcp", "billing_account_id=012345-567890-ABCDEF", ""},
	}
	for _, c := range cases {
		rel := "contracts/examples/accounts/" + c.file
		a, err := parseAccounts(rel, c.provider, parseDoc(t, readRepo(t, rel)))
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
			continue
		}
		var values []string
		for _, f := range []string{"account_id", "subscription_id", "tenant_id", "billing_account_id"} {
			if v, ok := a.Values[f]; ok {
				values = append(values, f+"="+v)
			}
		}
		if got := strings.Join(values, ","); got != c.values || strings.Join(a.Unfilled, ",") != c.unfilled ||
			a.FileMissing {
			t.Errorf("%s: values %q unfilled %q missing %v; want %q and %q", c.file, got, a.Unfilled, a.FileMissing,
				c.values, c.unfilled)
		}
	}

	// Malformed values are not filled in either: an unquoted number, upper-case GUID digits, a short ID.
	for doc, provider := range map[string]string{
		"account_id: 123456789012\n": "aws",
		"tenant_id: \"AAAAAAAA-1111-1111-1111-111111111111\"\n" +
			"subscription_id: \"22222222-2222-2222-2222-222222222222\"\n": "azure",
		"billing_account_id: \"012345-567890\"\n": "gcp",
	} {
		a, err := parseAccounts("a.yaml", provider, parseDoc(t, doc))
		if err != nil {
			t.Errorf("%s: %v", provider, err)
		} else if len(a.Unfilled) != 1 {
			t.Errorf("%s: unfilled %q, want one field not filled in", provider, a.Unfilled)
		}
	}

	// No contracts/accounts/ yet in this repository copy: every field is not filled in, which isn't an input error.
	a, err := loadAccounts(t.TempDir(), "azure")
	if err != nil || !a.FileMissing || strings.Join(a.Unfilled, ",") != "tenant_id,subscription_id" {
		t.Errorf("a missing file: %v, %+v; want both fields not filled in", err, a)
	}
}

func TestStackExamples(t *testing.T) {
	rules := realContracts(t).rules
	cases := []struct{ file, want string }{
		{"aws-network.yaml", "session aws aws-network aws1,aws2"},
		{"aws0-account.yaml", "baseline aws aws-account aws0"},
		{"gcp0-account.yaml", "baseline gcp gcp-account gcp0"},
	}
	for _, c := range cases {
		rel := "contracts/examples/stacks/" + c.file
		s, err := parseStack(rel, parseDoc(t, readRepo(t, rel)), rules)
		if err != nil {
			t.Errorf("%s: %v", c.file, err)
			continue
		}
		if got := strings.Join([]string{s.Class, s.Provider, s.Package, strings.Join(s.Sites, ",")}, " "); got != c.want {
			t.Errorf("%s: got %q, want %q", c.file, got, c.want)
		}
	}
	base := readRepo(t, "contracts/examples/stacks/aws-network.yaml")
	refused := []struct{ name, doc, want string }{
		{"another class", replaceOnce(t, base, "class: session", "class: temporary"),
			"class is missing or not a stack class"},
		{"a package that isn't a token", replaceOnce(t, base, "package: aws-network", "package: aws_network"),
			"package is missing or not a token"},
		{"sites that aren't a list", replaceOnce(t, base, "sites:\n  - aws1\n  - aws2\n", "sites: aws1\n"),
			"sites is missing or not a list of strings"},
	}
	for _, c := range refused {
		_, err := parseStack("infra/aws/network/stack.yaml", parseDoc(t, c.doc), rules)
		if want := "infra/aws/network/stack.yaml: " + c.want; err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", c.name, err, want)
		}
	}
}

func TestTagExamplesRead(t *testing.T) {
	real := readRepo(t, pathTagExamples)
	ex, err := parseTagExamples(pathTagExamples, parseDoc(t, real))
	if err != nil {
		t.Fatalf("parseTagExamples: %v", err)
	}
	if ex.Tags[0][0] != (tagExample{"project", "polycloud"}) || len(ex.Metadata[0][0]) != 11 ||
		ex.Metadata[0][0]["updatedBy"] != nil || *ex.FallbackNames[0][0].Site != "az0" ||
		ex.FallbackNames[1][0].Site != nil {
		t.Errorf("unexpected entries: %+v", ex)
	}
	refused := []struct{ name, doc, want string }{
		{"version 2", replaceOnce(t, real, "version: 1", "version: 2"), "version is missing or not 1"},
		{"an unknown field", replaceOnce(t, real, "    - key: project\n      value: polycloud\n",
			"    - key: project\n      value: polycloud\n      note: x\n"),
			"tags.valid[0] holds an unknown key at line " + lineOf(t, real, "    - key: project\n", 2)},
		{"a value that isn't a string", replaceOnce(t, real, "      value: polycloud\n", "      value: 1\n"),
			"tags.valid[0].value is missing or not a string"},
		{"a valid fallback name without its stack", replaceOnce(t, real,
			"      site: az0\n      stack: account\n", "      site: az0\n"),
			"fallback_names.valid[0].stack is missing or not a string"},
		{"no invalid list", replaceOnce(t, real, "  invalid:\n    - type: azurerm_consumption_budget_subscription\n"+
			"      name: pc-az0-account\n      why: no qualifier\n    - type: azurerm_consumption_budget_subscription\n"+
			"      name: az0-account-gross\n      why: no pc- prefix\n", ""),
			"fallback_names.invalid is missing or not a list"},
	}
	for _, c := range refused {
		_, err := parseTagExamples(pathTagExamples, parseDoc(t, c.doc))
		if want := pathTagExamples + ": " + c.want; err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %s", c.name, err, want)
		}
	}
}

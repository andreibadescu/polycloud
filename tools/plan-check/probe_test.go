package plancheck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realProbes are the probes on the real contracts.
func realProbes(t *testing.T) *probes {
	t.Helper()
	return realContracts(t).probes()
}

// withType is p with type t's rule replaced.
func withType(p *probes, t string, rule TypeRule) *probes {
	rules := *p.rules
	rules.Types = map[string]TypeRule{}
	for k, v := range p.rules.Types {
		rules.Types[k] = v
	}
	rules.Types[t] = rule
	return &probes{&rules, p.sites, p.tenants}
}

func TestTagExamples(t *testing.T) {
	ex, err := loadTagExamples(repoRoot)
	if err != nil {
		t.Fatalf("loadTagExamples: %v", err)
	}
	counts, disagree := realProbes(t).examples(ex)
	for _, d := range disagree {
		t.Errorf("%s disagrees", d)
	}
	if want := [5][2]int{{26, 24}, {12, 20}, {3, 8}, {1, 3}, {3, 2}}; counts != want {
		t.Errorf("counts %v, want %v", counts, want)
	}
}

func TestExamplesRun(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-repo", repoRoot, "-examples"}, &stdout, &stderr)
	want := "plan-check: contracts/tag-examples.yaml: ok, tags 26 valid and 24 invalid, names 12 valid and 20 invalid, " +
		"descriptions 3 valid and 8 invalid, metadata 1 valid and 3 invalid, fallback_names 3 valid and 2 invalid\n"
	if code != 0 || stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout.String(), stderr.String(), want)
	}

	// An entry that disagrees is reported by its section, list and index only, never its value.
	repo := copyRepo(t, map[string]func(string) string{
		pathTagExamples: func(s string) string {
			s = replaceOnce(t, s, "      value: s-20261231-99\n", "      value: s-20261231-zzcanaryzz\n")
			return replaceOnce(t, s, "      name: pc-aws1--vpc\n", "      name: pc-aws1-vpc\n")
		},
	})
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"-repo", repo, "-examples"}, &stdout, &stderr)
	want = "plan-check: contracts/tag-examples.yaml: tags valid entry 3 disagrees\n" +
		"plan-check: contracts/tag-examples.yaml: names invalid entry 0 disagrees\n" +
		"plan-check: contracts/tag-examples.yaml: failed, findings: 2\n"
	if code != 1 || stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q; want 1 and %q", code, stdout.String(), stderr.String(), want)
	}
}

// copyRepo builds a repository in a temporary directory from the real contracts and rules.yaml, each passed
// through its edit when there is one. A nil edit leaves the file out.
func copyRepo(t *testing.T, edits map[string]func(string) string) string {
	t.Helper()
	dir := t.TempDir()
	for _, rel := range []string{pathSites, pathTenants, pathCostPolicy, pathTagExamples, pathRules} {
		data := readRepo(t, rel)
		if edit, ok := edits[rel]; ok {
			if edit == nil {
				continue
			}
			data = edit(data)
		}
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTagValueProbe(t *testing.T) {
	p := realProbes(t)
	package63 := strings.Repeat("abcdefghij-", 5) + "abcdefgh"
	name64 := "pc-aws1-" + strings.Repeat("a", 56)
	cases := []struct {
		key, value string
		want       bool
	}{
		{"project", "polycloud", true},
		{"project", "lab", false},
		{"project", "Polycloud", false},
		{"session", "persistent", true},
		{"session", "s-20261215-01", true},
		{"session", "s-20240229-01", true},
		{"session", "s-20260230-01", false},
		{"session", "s-20250229-01", false},
		{"session", "s-20261215-00", false},
		{"session", "r-20261215-01", false},
		{"site", "aws1", true},
		{"site", "gh0", true},
		{"site", "aws9", false},
		{"tenant", "bank", true},
		{"tenant", "retail", false},
		{"package", package63, true},
		{"package", package63 + "i", false},
		{"package", "aws_account", false},
		{"stack", "aws1-network", true},
		{"stack", "k8s-pc-aws1-eks", true},
		{"stack", "network", false},
		{"stack", "k8s", false},
		{"stack", "aws9-network", false},
		{"stack", "aws1--network", false},
		{"expires", "idle", true},
		{"expires", "utc-20261215-2300", true},
		{"expires", "utc-20260230-2300", false},
		{"expires", "utc-20261215-2400", false},
		{"expires", "never", false},
		{"scope", "persist", true},
		{"scope", "lab", true},
		{"scope", "session", false},
		{"Name", "pc-aws1-vpc", true},
		{"Name", "pc-aws0-owner", true},
		{"Name", name64, true},
		{"Name", name64 + "a", false},
		{"Name", "pc-gcp1-vpc", false},
		{"Name", "pc-aws9-vpc", false},
		{"Name", "pc-aws1--vpc", false},
		{"Name", "pc-aws1", false},
		{"name", "pc-aws1-vpc", false},
		{"cost-center", "x", false},
		{"owner", "polycloud", false},
	}
	for _, c := range cases {
		if got := p.tagValue(c.key, c.value); got != c.want {
			t.Errorf("tag %s %q: got %v, want %v", c.key, c.value, got, c.want)
		}
	}
}

func TestNameProbe(t *testing.T) {
	p := realProbes(t)
	short := withType(p, "aws_lb", TypeRule{Form: "hyphen", Min: 12, Max: 32})
	acct := "-123456789012-us-east-1-an"
	type nameCase struct {
		name    string
		p       *probes
		typ, n  string
		account string
		check   nameCheck
		site    string
	}
	cases := []nameCase{
		{"generic", p, "generic", "pc-aws1-vpc", "", namePass, "aws1"},
		{"generic on gh0", p, "generic", "pc-gh0-repo", "", namePass, "gh0"},
		{"a type without a rule", p, "github_repository", "pc-gh0-repo", "", nameNoRule, ""},
		{"defaults", p, "aws_vpc", "pc-aws1-vpc", "", namePass, "aws1"},
		{"1 uppercase", p, "generic", "PC-aws1-vpc", "", nameForm, ""},
		{"1 two hyphens", p, "generic", "pc-aws1--vpc", "", nameForm, ""},
		{"1 alnum with hyphens", p, "azurerm_storage_account", "pc-az1-exports-k3x9", "", nameForm, ""},
		{"1 node pool starting with a digit", p, "azurerm_kubernetes_cluster_node_pool", "01system", "", nameForm, ""},
		{"2 no pc-", p, "generic", "aws1-vpc", "", namePrefix, ""},
		{"2 unknown site", p, "generic", "pc-aws9-vpc", "", namePrefix, ""},
		{"2 nothing after the site", p, "generic", "pc-aws1", "", namePrefix, ""},
		{"2 alnum unknown site", p, "azurerm_storage_account", "pcxyz1abc", "", namePrefix, ""},
		{"3 not an AWS site", p, "aws_lb", "pc-gcp1-ingress", "", nameProvider, "gcp1"},
		{"3 defaults, not an Azure site", p, "azurerm_virtual_network", "pc-aws1-vnet", "", nameProvider, "aws1"},
		{"3 alnum, not an Azure site", p, "azurerm_storage_account", "pcaws1exports", "", nameProvider, "aws1"},
		{"3 before 4", p, "aws_lb", "pc-gcp1-" + strings.Repeat("a", 30), "", nameProvider, "gcp1"},
		{"4 longer than max", p, "aws_lb", "pc-aws1-stream-controlplane-abcde", "", nameLong, "aws1"},
		{"4 before 6", p, "google_project", "pc-gcp0-google-" + strings.Repeat("a", 20), "", nameLong, "gcp0"},
		{"5 shorter than min", short, "aws_lb", "pc-aws1-abc", "", nameShort, "aws1"},
		{"5 at min", short, "aws_lb", "pc-aws1-abcd", "", namePass, "aws1"},
		{"6 ssl", p, "google_project", "pc-gcp0-persist-ssl-k3x9", "", nameForbidden, "gcp0"},
		{"6 google", p, "google_storage_bucket", "pc-gcp1-google-k3x9", "", nameForbidden, "gcp1"},
		{"6 null", p, "google_project", "pc-gcp0-lab-null", "", nameForbidden, "gcp0"},
		{"7 s3 without the ending", p, "aws_s3_bucket", "pc-aws1-logs-k3x9", "", nameS3, "aws1"},
		{"7 s3 another site's region", p, "aws_s3_bucket", "pc-aws2-logs-k3x9" + acct, "", nameS3, "aws2"},
		{"7 s3 a site without a region", p, "aws_s3_bucket", "pc-aws3-logs-k3x9" + acct, "", nameS3, "aws3"},
		{"7 s3 eleven digits", p, "aws_s3_bucket", "pc-aws1-logs-k3x9-12345678901-us-east-1-an", "", nameS3, "aws1"},
		{"7 s3 the pinned account", p, "aws_s3_bucket", "pc-aws1-logs-k3x9" + acct, "123456789012", namePass, "aws1"},
		{"7 s3 another account", p, "aws_s3_bucket", "pc-aws1-logs-k3x9" + acct, "210987654321", nameS3, "aws1"},
		{"7 fallback without a purpose", p, "azurerm_consumption_budget_subscription", "pc-az0-account", "",
			nameFallback, "az0"},
		{"7 fallback with an index", p, "google_billing_budget", "pc-gcp0-account-01", "", nameFallback, "gcp0"},
		{"7 fallback purpose of 11", p, "google_billing_budget", "pc-gcp0-account-abcdefghijk", "", nameFallback,
			"gcp0"},
		{"7 fallback purpose of 10", p, "google_billing_budget", "pc-gcp0-account-abcdefghij", "", namePass, "gcp0"},
		{"7 fallback stack of 25", p, "google_billing_budget", "pc-gcp0-" + strings.Repeat("s", 25) + "-net", "",
			nameFallback, "gcp0"},
		{"7 fallback stack of 24", p, "google_billing_budget", "pc-gcp0-" + strings.Repeat("s", 24) + "-net", "",
			namePass, "gcp0"},
		{"7 fallback stack starting with a digit", p, "google_billing_budget", "pc-gcp0-1x-net", "", nameFallback,
			"gcp0"},
	}
	// Every form at its limits.
	limits := []struct {
		typ    string
		build  func(n int) string
		max    int
		failAt nameCheck
	}{
		{"aws_lb", func(n int) string { return "pc-aws1-" + strings.Repeat("a", n-8) }, 32, nameLong},
		{"azurerm_storage_account", func(n int) string { return "pcaz1" + strings.Repeat("a", n-5) }, 24, nameLong},
		{"azurerm_resource_group", func(n int) string { return "pc-az0-" + strings.Repeat("a", n-7) }, 90, nameLong},
		{"azurerm_kubernetes_cluster_node_pool", func(n int) string { return strings.Repeat("a", n) }, 12, nameLong},
		{"aws_s3_bucket", func(n int) string { return "pc-aws1-" + strings.Repeat("a", n-8-len(acct)) + acct }, 63,
			nameLong},
		{"azurerm_subscription_cost_management_export", func(n int) string {
			return "pc-az0-" + strings.Repeat("s", n-7-6) + "-focus"
		}, 64, nameLong},
	}
	for _, l := range limits {
		atMax := namePass
		if l.typ == "azurerm_subscription_cost_management_export" {
			// A fallback name's real limit is its stack's, limits.stack: at 64 characters the stack is longer.
			atMax = nameFallback
		}
		cases = append(cases,
			nameCase{l.typ + " at max", p, l.typ, l.build(l.max), "", atMax, ""},
			nameCase{l.typ + " over max", p, l.typ, l.build(l.max + 1), "", l.failAt, ""})
	}
	for _, c := range cases {
		got := c.p.name(c.typ, c.n, c.account)
		if got.Check != c.check || c.site != "" && got.Site != c.site {
			t.Errorf("%s: %s %q: check %d site %q, want %d %q", c.name, c.typ, c.n, got.Check, got.Site, c.check,
				c.site)
		}
	}
}

func TestFallbackDecode(t *testing.T) {
	p := realProbes(t)
	str := func(s string) *string { return &s }
	cases := []struct {
		typ, name, site, stack string
	}{
		{"azurerm_consumption_budget_subscription", "pc-az0-account-gross", "az0", "account"},
		{"azurerm_subscription_cost_management_export", "pc-az0-account-focus", "az0", "account"},
		{"google_billing_budget", "pc-gcp0-account-net", "gcp0", "account"},
		{"google_billing_budget", "pc-gcp1-k8s-pc-gcp1-gke-net", "gcp1", "k8s-pc-gcp1-gke"},
	}
	for _, c := range cases {
		res := p.name(c.typ, c.name, "")
		if res.Check != namePass || res.Site != c.site || res.Stack != c.stack {
			t.Errorf("%s: %+v, want site %s stack %s", c.name, res, c.site, c.stack)
		}
		if !p.fallbackName(c.typ, c.name, str(c.site), str(c.stack)) || !p.fallbackName(c.typ, c.name, nil, nil) {
			t.Errorf("%s: the fallback probe refuses it", c.name)
		}
		if p.fallbackName(c.typ, c.name, str("az1"), str(c.stack)) ||
			p.fallbackName(c.typ, c.name, str(c.site), str("other")) {
			t.Errorf("%s: the fallback probe accepts another site or stack", c.name)
		}
	}
	if p.fallbackName("aws_lb", "pc-aws1-account-gross", nil, nil) {
		t.Error("the fallback probe accepts a type of another form")
	}
}

func TestDescriptionAndMetadataProbes(t *testing.T) {
	p := realProbes(t)
	persistent := "polycloud: project=polycloud session=persistent site=gcp0 tenant=platform package=gcp-identity " +
		"stack=gcp0-bootstrap expires=idle"
	descriptions := []struct {
		value string
		want  bool
	}{
		{persistent, true},
		{strings.Replace(persistent, "stack=gcp0-bootstrap", "stack=k8s-pc-gcp0-gke", 1), true},
		{strings.Replace(persistent, "stack=gcp0-bootstrap", "stack=gcp1-bootstrap", 1), false},
		{strings.Replace(persistent, "session=persistent", "session=s-20261215-01", 1), false},
		{strings.Replace(persistent, "expires=idle", "expires=utc-20261216-0200", 1), false},
		{strings.Replace(strings.Replace(persistent, "expires=idle", "expires=utc-20261216-0200", 1),
			"session=persistent", "session=s-20261215-01", 1), true},
		{strings.Replace(persistent, "site=gcp0", "site=gcp9", 1), false},
		{strings.Replace(persistent, "project=polycloud", "project=other", 1), false},
		{persistent + " ", false},
		{strings.Replace(persistent, "polycloud: ", "polycloud.", 1), false},
		{"", false},
	}
	for _, d := range descriptions {
		if got := p.description(d.value); got != d.want {
			t.Errorf("description %q: got %v, want %v", d.value, got, d.want)
		}
	}
	if pairs, ok := p.decodeDescription(persistent); !ok || len(pairs) != 7 || pairs["package"] != "gcp-identity" {
		t.Errorf("decodeDescription: %v %v", pairs, ok)
	}

	base := func() map[string]any {
		return map[string]any{"project": "polycloud", "session": "persistent", "site": "az0", "tenant": "platform",
			"package": "azure-account", "stack": "az0-account", "expires": "idle", "createdBy": "x", "updatedOn": nil}
	}
	if !p.metadata(base()) {
		t.Error("metadata: the valid object is refused")
	}
	for name, edit := range map[string]func(map[string]any){
		"stack missing":         func(m map[string]any) { delete(m, "stack") },
		"stack null":            func(m map[string]any) { m["stack"] = nil },
		"site not a string":     func(m map[string]any) { m["site"] = int64(1) },
		"expires not idle":      func(m map[string]any) { m["expires"] = "utc-20261216-0200" },
		"tenant not a tenant":   func(m map[string]any) { m["tenant"] = "retail" },
		"stack of another site": func(m map[string]any) { m["stack"] = "az1-account" },
	} {
		m := base()
		edit(m)
		if p.metadata(m) {
			t.Errorf("metadata, %s: accepted", name)
		}
	}
}

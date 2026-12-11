package contracts

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/yamlsubset"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := reporoot.FromWorkingDirectory()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// The test's own setup files, small and valid, so every case's values and line numbers belong to the test and not
// to other packages' committed contracts. Only TestCommittedSetup reads those.
var (
	testPolicy = lines(
		"# Test cost policy.", // line 1
		"version: 1",          // line 2
		"idle:",
		"  period_days: 7",
		"  warning_hours: 24",
		"cleanup:",
		"  grace_period_hours: 3",
	)
	testRules = lines(
		"# Test naming rules.",
		"patterns:",
		`  tag_value: "^[a-z]([-a-z0-9]*[a-z0-9])?$"`,
		`  session_id: "^s-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$"`,
		`  expires: "^utc-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-([01][0-9]|2[0-3])[0-5][0-9]$"`,
		`  token: "^[a-z][a-z0-9]*(-[a-z0-9]+)*$"`,
		`  qualifier: "^(z[1-3]|0[1-9]|[1-9][0-9]|[a-z][a-z0-9]{0,9})$"`,
		`  index: "^(0[1-9]|[1-9][0-9])$"`,
		"tag_keys:",
		"  - project",
		"  - session",
		"  - site",
		"  - tenant",
		"  - package",
		"  - stack",
		"  - expires",
		`description_prefix: "polycloud: "`,
		"limits:",
		"  tag_value: 63",
	)
	testSites = lines(
		"# Test sites.", // line 1
		"version: 1",
		"sites:",
		"  aws0:",
		"    provider: aws",
		"    slot: 0",
		"  aws1:", // line 7
		"    provider: aws",
		"    slot: 1",
		"  gcp0:",
		"    provider: gcp",
		"    slot: 0",
	)
	testTenants = lines(
		"# Test tenants.",
		"version: 1",
		"shared: platform",
		"tenants:",
		"  platform: Shared platform services",
		"  shop: The shop",
	)
)

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

// newRoot writes the test's own setup files into a temporary --root, with this package's two committed schemas.
func newRoot(t *testing.T) string {
	t.Helper()
	repo, root := repoRoot(t), t.TempDir()
	write(t, root, CostPolicyPath, testPolicy)
	write(t, root, RulesPath, testRules)
	write(t, root, SitesPath, testSites)
	write(t, root, TenantsPath, testTenants)
	for _, rel := range []string{CleanupSchemaPath, RecordSchemaPath} {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		write(t, root, rel, string(data))
	}
	return root
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func replace(t *testing.T, root, rel, old, new string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s doesn't hold %q", rel, old)
	}
	write(t, root, rel, strings.Replace(string(data), old, new, 1))
}

// TestCommittedSetup loads the committed files run's setup reads, from the repository root, exactly as run does
// (docs/plans/cleanup-core.md 3.6). On a broken file it fails with the line run would print.
func TestCommittedSetup(t *testing.T) {
	s, err := LoadSetup(repoRoot(t))
	if err != nil {
		t.Fatalf("cleanup: %v", err)
	}
	if s.Policy.IdlePeriodDays < 1 || s.Marking == nil || s.CleanupSchema == nil || s.RecordSchema == nil {
		t.Errorf("incomplete setup: %+v", s)
	}
	if len(s.Sites) == 0 || len(s.Tenants) == 0 {
		t.Errorf("no sites or tenants: %+v", s)
	}
}

func TestSetupValues(t *testing.T) {
	root := newRoot(t)
	replace(t, root, CostPolicyPath, "period_days: 7", "period_days: 5")
	replace(t, root, CostPolicyPath, "warning_hours: 24", "warning_hours: 119")
	replace(t, root, CostPolicyPath, "grace_period_hours: 3", "grace_period_hours: 0")
	s, err := LoadSetup(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Policy{IdlePeriodDays: 5, IdleWarningHours: 119, GracePeriodHours: 0}); s.Policy != want {
		t.Errorf("policy %+v, want %+v", s.Policy, want)
	}
	wantSites := map[string]Site{"aws0": {"aws", 0}, "aws1": {"aws", 1}, "gcp0": {"gcp", 0}}
	if !reflect.DeepEqual(s.Sites, wantSites) {
		t.Errorf("sites %+v, want %+v", s.Sites, wantSites)
	}
	if !reflect.DeepEqual(s.Tenants, []string{"platform", "shop"}) {
		t.Errorf("tenants %v", s.Tenants)
	}
	if _, ok := s.Marking.Check(markingInput("az0")); ok {
		t.Error("the marking check accepted a site the test's sites.yaml doesn't hold")
	}
	if _, ok := s.Marking.Check(markingInput("aws1")); !ok {
		t.Error("the marking check refused a valid set on the test's sites and tenants")
	}
}

// TestSetupErrors breaks one of the test's setup files per case and expects run's exact setup error, which holds no
// text from the file.
func TestSetupErrors(t *testing.T) {
	cases := []struct {
		name  string
		brk   func(t *testing.T, root string)
		want  string
		taint string // a string the case puts into the file, which the error must not hold
	}{
		{"cost_policy_missing", func(t *testing.T, root string) { os.Remove(filepath.Join(root, CostPolicyPath)) },
			"contracts/cost-policy.yaml: cannot read", ""},
		{"cost_policy_tab", func(t *testing.T, root string) { replace(t, root, CostPolicyPath, "version: 1", "version:\t1") },
			"contracts/cost-policy.yaml: line 2, column 9: tab", ""},
		{"cost_policy_outside_subset", func(t *testing.T, root string) {
			replace(t, root, CostPolicyPath, "version: 1", "version: [secretvalue]")
		}, "contracts/cost-policy.yaml: line 2, column 10: not a scalar", "secretvalue"},
		{"period_zero", func(t *testing.T, root string) { replace(t, root, CostPolicyPath, "period_days: 7", "period_days: 0") },
			"contracts/cost-policy.yaml: idle.period_days is not an integer of at least 1", ""},
		{"period_missing", func(t *testing.T, root string) { replace(t, root, CostPolicyPath, "  period_days: 7\n", "") },
			"contracts/cost-policy.yaml: idle.period_days is not an integer of at least 1", ""},
		{"warning_whole_period", func(t *testing.T, root string) {
			replace(t, root, CostPolicyPath, "warning_hours: 24", "warning_hours: 168")
		}, "contracts/cost-policy.yaml: idle.warning_hours is not an integer from 0 to less than the idle period in hours", ""},
		{"grace_string", func(t *testing.T, root string) {
			replace(t, root, CostPolicyPath, "grace_period_hours: 3", "grace_period_hours: \"secretvalue\"")
		}, "contracts/cost-policy.yaml: cleanup.grace_period_hours is not an integer of at least 0", "secretvalue"},
		{"rules_missing", func(t *testing.T, root string) { os.Remove(filepath.Join(root, RulesPath)) },
			"infra/modules/naming/rules.yaml: cannot read", ""},
		{"pattern_not_compiling", func(t *testing.T, root string) {
			replace(t, root, RulesPath, `token: "^[a-z][a-z0-9]*(-[a-z0-9]+)*$"`, `token: "^(secretvalue$"`)
		}, "infra/modules/naming/rules.yaml: patterns.token is missing or does not compile", "secretvalue"},
		{"pattern_missing", func(t *testing.T, root string) {
			replace(t, root, RulesPath, "  index: \"^(0[1-9]|[1-9][0-9])$\"\n", "")
		}, "infra/modules/naming/rules.yaml: patterns.index is missing or does not compile", ""},
		{"tag_keys_reordered", func(t *testing.T, root string) {
			replace(t, root, RulesPath, "  - session\n  - site\n", "  - site\n  - session\n")
		}, "infra/modules/naming/rules.yaml: tag_keys is not project, session, site, tenant, package, stack, expires, in that order", ""},
		{"description_prefix_missing", func(t *testing.T, root string) {
			replace(t, root, RulesPath, "description_prefix: \"polycloud: \"\n", "")
		}, "infra/modules/naming/rules.yaml: description_prefix is missing or empty", ""},
		{"tag_value_limit_zero", func(t *testing.T, root string) {
			replace(t, root, RulesPath, "  tag_value: 63", "  tag_value: 0")
		}, "infra/modules/naming/rules.yaml: limits.tag_value is not an integer of at least 1", ""},
		{"site_without_slot", func(t *testing.T, root string) {
			replace(t, root, SitesPath, "  aws1:\n    provider: aws\n    slot: 1\n", "  aws1:\n    provider: aws\n")
		}, "contracts/sites.yaml: line 7: a site without a string provider and an integer slot", ""},
		{"sites_missing", func(t *testing.T, root string) { write(t, root, SitesPath, "version: 1\n") },
			"contracts/sites.yaml: sites is missing or empty", ""},
		{"tenants_empty", func(t *testing.T, root string) {
			write(t, root, TenantsPath, "version: 1\nshared: platform\n")
		}, "contracts/tenants.yaml: tenants is missing or empty", ""},
		{"schema_not_json", func(t *testing.T, root string) { write(t, root, CleanupSchemaPath, "{secretvalue") },
			"contracts/cleanup.schema.json: not JSON", "secretvalue"},
		{"schema_outside_profile", func(t *testing.T, root string) {
			replace(t, root, RecordSchemaPath, "{", `{"examples": [],`)
		}, "contracts/inventory-record.schema.json: schema (root) examples", ""},
		{"schema_too_large", func(t *testing.T, root string) {
			write(t, root, RecordSchemaPath, `{"title": "`+strings.Repeat("x", maxJSON)+`"}`)
		}, "contracts/inventory-record.schema.json: file over 1 MiB", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := newRoot(t)
			if _, err := LoadSetup(root); err != nil {
				t.Fatalf("the test's own setup files gave %v", err)
			}
			c.brk(t, root)
			_, err := LoadSetup(root)
			var e *Error
			if !errors.As(err, &e) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if err.Error() != c.want {
				t.Errorf("got %q, want %q", err.Error(), c.want)
			}
			if c.taint != "" && strings.Contains(err.Error(), c.taint) {
				t.Errorf("the error holds file content: %q", err.Error())
			}
		})
	}
}

// TestCleanupSemantic loads each semantic fixture as contracts/cleanup-aws.yaml and expects its exact error
// (docs/plans/cleanup-core.md 3.5), and covers the problems a file alone can't show.
func TestCleanupSemantic(t *testing.T) {
	repo := repoRoot(t)
	dir := filepath.Join(repo, "tools/cleanup/core/testdata/invalid/cleanup-semantic")
	want := map[string]string{
		"provider-not-aws":          "provider is not aws",
		"duplicate-exclusion-id":    "exclusion default-vpc: duplicate id",
		"pattern-not-anchored":      "exclusion aws-managed-policies: pattern not anchored",
		"pattern-does-not-compile":  "exclusion default-event-bus: pattern does not compile",
		"attribute-without-matcher": "exclusion default-vpc: attribute without equals, pattern or equals_account",
		"more-than-one-matcher":     "exclusion default-vpc: more than one of equals, pattern and equals_account",
		"matcher-without-attribute": "exclusion service-linked-roles: equals, pattern or equals_account without attribute",
		"equals-account-missing":    "exclusion service-linked-roles: account_id is missing or empty in contracts/accounts/aws.yaml",
		"duplicate-refusal-type":    "refusal athena:workgroup: duplicate type",
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Errorf("%d fixtures, want %d", len(entries), len(want))
	}
	root := newRoot(t)
	s, err := LoadSetup(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := strings.TrimSuffix(e.Name(), ".yaml")
		t.Run(name, func(t *testing.T) {
			w, ok := want[name]
			if !ok {
				t.Fatalf("%s has no expected error", e.Name())
			}
			data, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, "contracts/cleanup-aws.yaml", string(data))
			if errs := s.CleanupSchema.Validate(mustYAML(t, data)); len(errs) > 0 {
				t.Fatalf("the fixture isn't schema-valid: %q", errs)
			}
			c, problems := s.LoadCleanup("aws")
			if c != nil || !reflect.DeepEqual(problems, []string{"contract cleanup-aws.yaml: " + w}) {
				t.Errorf("got %q, want %q", problems, "contract cleanup-aws.yaml: "+w)
			}
		})
	}

	t.Run("backslash", func(t *testing.T) {
		// The YAML subset refuses every backslash, so only a decoded value can carry one.
		doc := map[string]any{"version": int64(1), "provider": "aws", "exclusions": []any{
			map[string]any{"id": "x", "kind": "provider-owned", "type": "iam:role", "id_pattern": `^a\.b$`},
		}}
		if _, problems := s.semantic("aws", doc); !reflect.DeepEqual(problems, []string{"exclusion x: pattern holds a backslash"}) {
			t.Errorf("got %q", problems)
		}
	})
	t.Run("equals_account_empty", func(t *testing.T) {
		data, _ := os.ReadFile(filepath.Join(dir, "equals-account-missing.yaml"))
		write(t, root, "contracts/cleanup-aws.yaml", string(data))
		write(t, root, "contracts/accounts/aws.yaml", "version: 1\nprovider: aws\naccount_id: \"\"\n")
		_, problems := s.LoadCleanup("aws")
		if !reflect.DeepEqual(problems, []string{"contract cleanup-aws.yaml: " + want["equals-account-missing"]}) {
			t.Errorf("got %q", problems)
		}
	})
	t.Run("equals_account_filled", func(t *testing.T) {
		data, _ := os.ReadFile(filepath.Join(dir, "equals-account-missing.yaml"))
		write(t, root, "contracts/cleanup-aws.yaml", string(data))
		write(t, root, "contracts/accounts/aws.yaml", "version: 1\nprovider: aws\naccount_id: \"123456789012\"\n")
		c, problems := s.LoadCleanup("aws")
		if len(problems) > 0 {
			t.Fatalf("got %q", problems)
		}
		x := c.Exclusions[1]
		if x.ID != "service-linked-roles" || x.Attribute != "path" || x.EqualsAccount != "account_id" || x.Account != "123456789012" {
			t.Errorf("got %+v", x)
		}
	})
	os.Remove(filepath.Join(root, "contracts/accounts/aws.yaml"))

	t.Run("several_problems", func(t *testing.T) {
		write(t, root, "contracts/cleanup-aws.yaml", strings.Join([]string{
			"version: 1", "provider: aws", "exclusions:",
			"  - id: a", "    kind: provider-owned", "    type: \"iam:role\"", "    id_pattern: \"ab\"", "    name_pattern: \"b(\"",
			"  - id: a", "    kind: provider-owned", "    type: \"iam:role\"", "    attribute: path",
			"refusals:", "  - type: \"x:y\"", "    codes:", "      - \"A\"", "  - type: \"x:y\"", "    codes:", "      - \"B\"", "",
		}, "\n"))
		_, problems := s.LoadCleanup("aws")
		p := "contract cleanup-aws.yaml: "
		want := []string{
			p + "exclusion a: pattern not anchored", p + "exclusion a: pattern does not compile",
			p + "exclusion a: duplicate id", p + "exclusion a: attribute without equals, pattern or equals_account",
			p + "refusal x:y: duplicate type",
		}
		if !reflect.DeepEqual(problems, want) {
			t.Errorf("got %q\nwant %q", problems, want)
		}
	})
}

// TestCleanupLoad covers the example, the switch, and the problems before the semantic checks.
func TestCleanupLoad(t *testing.T) {
	repo, root := repoRoot(t), newRoot(t)
	example, err := os.ReadFile(filepath.Join(repo, "contracts/examples/cleanup/aws.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := LoadSetup(root)
	if err != nil {
		t.Fatal(err)
	}
	p := "contract cleanup-aws.yaml: "

	if _, problems := s.LoadCleanup("aws"); !reflect.DeepEqual(problems, []string{p + "cannot read"}) {
		t.Errorf("a missing contract gave %q", problems)
	}
	write(t, root, "contracts/cleanup-aws.yaml", string(example))
	c, problems := s.LoadCleanup("aws")
	if len(problems) > 0 {
		t.Fatalf("the example gave %q", problems)
	}
	if c.Provider != "aws" || c.DeleteEnabled || len(c.BillableTypes) != 5 || !c.BillableTypes["ec2:natgateway"] {
		t.Errorf("got %+v", c)
	}
	if len(c.Exclusions) != 4 || c.Exclusions[0].Equals[0] != "true" || c.Exclusions[2].IDPattern == nil ||
		!c.Exclusions[2].IDPattern.MatchString("arn:aws:iam::aws:policy/ReadOnlyAccess") {
		t.Errorf("exclusions %+v", c.Exclusions)
	}
	if !reflect.DeepEqual(c.Refusals, map[string]map[string]bool{"athena:workgroup": {"InvalidRequestException": true}}) {
		t.Errorf("refusals %v", c.Refusals)
	}

	for text, on := range map[string]bool{"delete_enabled: true": true, "delete_enabled: false": false, "": false} {
		write(t, root, "contracts/cleanup-aws.yaml", strings.Replace(string(example), "delete_enabled: false", text, 1))
		if c, problems := s.LoadCleanup("aws"); len(problems) > 0 || c.DeleteEnabled != on {
			t.Errorf("%q: switch %v, problems %q", text, c != nil && c.DeleteEnabled, problems)
		}
	}

	write(t, root, "contracts/cleanup-aws.yaml", strings.Replace(string(example), "version: 1", "version: \"secretvalue\"", 1))
	if _, problems := s.LoadCleanup("aws"); !reflect.DeepEqual(problems, []string{p + "/version type"}) {
		t.Errorf("a schema-invalid contract gave %q", problems)
	}
	write(t, root, "contracts/cleanup-aws.yaml", "version: 1\nprovider: secret value: x\n")
	if _, problems := s.LoadCleanup("aws"); !reflect.DeepEqual(problems, []string{p + "line 2, column 11: not a scalar"}) {
		t.Errorf("a contract outside the subset gave %q", problems)
	}
	if _, problems := s.LoadCleanup("../aws"); !reflect.DeepEqual(problems, []string{"contract of a malformed cloud code"}) {
		t.Errorf("a malformed cloud code gave %q", problems)
	}
}

func mustYAML(t *testing.T, data []byte) any {
	t.Helper()
	n, err := yamlsubset.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return n.Value()
}

// markingInput is a valid session marking at site, on the test's tenants.
func markingInput(site string) marking.Input {
	return marking.Input{Source: "tags", Pairs: map[string]string{
		"project": "polycloud", "session": "s-20261215-01", "site": site, "tenant": "shop",
		"package": "aws-network", "stack": site + "-network", "expires": "utc-20261216-0200",
	}}
}

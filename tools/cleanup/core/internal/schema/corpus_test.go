package schema

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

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

func readFile(t *testing.T, root, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func loadSchema(t *testing.T, root, rel string) *Schema {
	t.Helper()
	v, err := DecodeJSON(readFile(t, root, rel))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	s := New(v)
	if errs := s.ProfileErrors(); len(errs) > 0 {
		t.Fatalf("%s is outside the profile: %q", rel, errs)
	}
	if v.(map[string]any)["$schema"] != Draft {
		t.Fatalf("%s doesn't declare %s", rel, Draft)
	}
	return s
}

func loadYAML(t *testing.T, root, rel string) any {
	t.Helper()
	n, err := yamlsubset.Parse(readFile(t, root, rel))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return n.Value()
}

func loadJSON(t *testing.T, root, rel string) any {
	t.Helper()
	v, err := DecodeJSON(readFile(t, root, rel))
	if err != nil {
		t.Fatalf("%s: %v", rel, err)
	}
	return v
}

// list returns the files of dir, relative to root, with the extension ext.
func list(t *testing.T, root, dir, ext string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ext) {
			out = append(out, dir+"/"+e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// checkFixtures checks every file of dir against s, each with exactly its errors from want, and that want names
// every file there.
func checkFixtures(t *testing.T, root string, s *Schema, dir, ext string, load func(*testing.T, string, string) any, want map[string][]string) {
	t.Helper()
	files := list(t, root, dir, ext)
	if len(files) != len(want) {
		t.Errorf("%s holds %d fixtures, want %d", dir, len(files), len(want))
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ext)
		w, ok := want[name]
		if !ok {
			t.Errorf("%s has no expected errors", f)
			continue
		}
		t.Run(name, func(t *testing.T) {
			expect(t, s.Validate(load(t, root, f)), w...)
		})
	}
}

// TestNamingCorpus runs naming-tags' own corpus (docs/plans/naming-tags.md 3.6): the three schemas, every example
// with no errors, and every invalid fixture with exactly its errors from that plan's table.
func TestNamingCorpus(t *testing.T) {
	root := repoRoot(t)
	schemas := map[string]*Schema{
		"runs":     loadSchema(t, root, "contracts/run.schema.json"),
		"accounts": loadSchema(t, root, "contracts/accounts.schema.json"),
		"stacks":   loadSchema(t, root, "contracts/stack.schema.json"),
	}
	counts := map[string]int{"runs": 4, "accounts": 6, "stacks": 3}
	for kind, s := range schemas {
		examples := list(t, root, "contracts/examples/"+kind, ".yaml")
		if len(examples) != counts[kind] {
			t.Errorf("contracts/examples/%s holds %d examples, want %d", kind, len(examples), counts[kind])
		}
		for _, f := range examples {
			t.Run(f, func(t *testing.T) {
				expect(t, s.Validate(loadYAML(t, root, f)))
			})
		}
	}
	fixtures := map[string]map[string][]string{
		"runs": {
			"close-without-closes":           {"(root) required closes"},
			"session-without-expiry":         {"(root) required expires_at"},
			"create-with-planned-end":        {"(root) not planned_end"},
			"session-with-run-id":            {"/id pattern"},
			"bad-timestamp":                  {"/started_at pattern"},
			"unknown-key":                    {"/owner additionalProperties"},
			"bad-class":                      {"/instances/aws1-network/class const", "/instances/aws1-network/class enum"},
			"destroy-with-instances":         {"(root) not instances"},
			"string-version":                 {"/version type"},
			"session-with-baseline-instance": {"/instances/aws1-network/class const"},
			"create-with-session-instance":   {"/instances/aws0-account/class enum"},
			"unknown-check-status":           {"/checks/export-check enum"},
		},
		"accounts": {
			"azure-without-owner":        {"(root) required owner_object_id"},
			"azure-without-tenant":       {"(root) required tenant_id"},
			"azure-without-subscription": {"(root) required subscription_id"},
			"aws-unquoted-id":            {"/account_id type"},
			"aws-with-tenant":            {"(root) not tenant_id"},
			"gcp-bad-billing":            {"/billing_account_id pattern"},
			"unknown-provider":           {"/provider enum"},
		},
		"stacks": {
			"step-without-check":      {"/no_api_steps/0 required args", "/no_api_steps/0 required cli"},
			"adopt-bad-variable":      {"/adopt_lookups/0/variable pattern"},
			"wrong-sign-in":           {"/sign_in const"},
			"baseline-on-region-site": {"/sites/0 pattern"},
			"bad-cli":                 {"/no_api_steps/0/cli enum"},
			"bad-position":            {"/no_api_steps/0/position enum"},
			"unknown-key":             {"/region additionalProperties"},
			"session-with-root":       {"/sign_in const"},
			"baseline-with-root":      {"/sign_in const"},
			"gcp-session-as-owner":    {"/sign_in const"},
			"cli-not-of-provider":     {"/no_api_steps/0/cli enum"},
			"unknown-placeholder":     {"/no_api_steps/0/args/1 pattern"},
			"macbook-with-lookup":     {"(root) not adopt_lookups"},
		},
	}
	total := 0
	for kind, want := range fixtures {
		total += len(want)
		t.Run(kind, func(t *testing.T) {
			checkFixtures(t, root, schemas[kind], "infra/modules/naming/testdata/invalid/"+kind, ".yaml", loadYAML, want)
		})
	}
	if total != 32 {
		t.Errorf("%d fixtures listed, want 32", total)
	}
}

// TestCleanupExamples checks contracts/cleanup.schema.json against the profile and its example, which lists refusal
// error codes per type (D5).
func TestCleanupExamples(t *testing.T) {
	root := repoRoot(t)
	s := loadSchema(t, root, "contracts/cleanup.schema.json")
	examples := list(t, root, "contracts/examples/cleanup", ".yaml")
	if len(examples) != 1 {
		t.Errorf("contracts/examples/cleanup holds %d examples, want 1", len(examples))
	}
	for _, f := range examples {
		doc := loadYAML(t, root, f)
		expect(t, s.Validate(doc))
		if refusals, _ := doc.(map[string]any)["refusals"].([]any); len(refusals) == 0 {
			t.Errorf("%s lists no refusal", f)
		}
	}
}

// TestCleanupInvalid checks each invalid cleanup contract with exactly its errors (docs/plans/cleanup-core.md 3.5),
// a refusal without its type among them (D5).
func TestCleanupInvalid(t *testing.T) {
	root := repoRoot(t)
	s := loadSchema(t, root, "contracts/cleanup.schema.json")
	checkFixtures(t, root, s, "tools/cleanup/core/testdata/invalid/cleanup", ".yaml", loadYAML, map[string][]string{
		"refusal-without-type":  {"/refusals/0 required type"},
		"refusal-without-codes": {"/refusals/0 required codes"},
		"string-switch":         {"/delete_enabled type"},
		"unknown-key":           {"/region additionalProperties"},
		"bad-billable-type":     {"/billable_types/0 pattern"},
		"bad-kind":              {"/exclusions/0/kind enum"},
		"bad-code":              {"/refusals/0/codes/0 pattern"},
	})
}

// TestRecordExamples checks contracts/inventory-record.schema.json against the profile and one valid message of
// each kind (docs/plans/cleanup-core.md 3.4).
func TestRecordExamples(t *testing.T) {
	root := repoRoot(t)
	s := loadSchema(t, root, "contracts/inventory-record.schema.json")
	files := list(t, root, "contracts/examples/cleanup/records", ".json")
	kinds := map[string]bool{}
	for _, f := range files {
		data := readFile(t, root, f)
		if n := strings.Count(string(data), "\n"); n != 1 || !strings.HasSuffix(string(data), "\n") {
			t.Errorf("%s is not one JSON Lines message", f)
		}
		doc := loadJSON(t, root, f)
		kind, _ := doc.(map[string]any)["kind"].(string)
		if filepath.Base(f) != kind+".json" {
			t.Errorf("%s holds a %q message", f, kind)
		}
		kinds[kind] = true
		t.Run(filepath.Base(f), func(t *testing.T) {
			expect(t, s.Validate(doc))
		})
	}
	for _, k := range []string{"record", "end", "delete", "result", "step"} {
		if !kinds[k] {
			t.Errorf("no example of kind %s", k)
		}
	}
}

// TestRecordInvalid checks each invalid message with exactly its errors (docs/plans/cleanup-core.md 3.4).
func TestRecordInvalid(t *testing.T) {
	root := repoRoot(t)
	s := loadSchema(t, root, "contracts/inventory-record.schema.json")
	checkFixtures(t, root, s, "tools/cleanup/core/testdata/invalid/records", ".json", loadJSON, map[string][]string{
		"record-without-step":       {"(root) required step"},
		"end-with-id":               {"(root) not id"},
		"result-error-without-code": {"(root) required code"},
		"result-deleted-with-code":  {"(root) not code"},
		"step-outcome-deleted":      {"/outcome enum"},
		"bad-type":                  {"/type pattern"},
		"tags-without-pairs":        {"/marking required pairs"},
	})
}

// TestRecordRules covers the message rules the fixtures don't: each marking source, maps' key patterns, and the
// conditionals of every kind.
func TestRecordRules(t *testing.T) {
	root := repoRoot(t)
	s := loadSchema(t, root, "contracts/inventory-record.schema.json")
	rec := func(extra string) string {
		return `{"version": 1, "kind": "record", "id": "x", "type": "fake:vm", "region": "global", "scope": "persistent", "name": "n", "step": 2` + extra + `}`
	}
	cases := []struct {
		name, doc string
		want      []string
	}{
		{"description", rec(`, "marking": {"source": "description", "text": "polycloud: x"}`), nil},
		{"description_with_pairs", rec(`, "marking": {"source": "description", "text": "t", "pairs": {}}`), []string{"/marking not pairs"}},
		{"metadata", rec(`, "marking": {"source": "metadata", "pairs": {"project": "polycloud"}}`), nil},
		{"metadata_with_text", rec(`, "marking": {"source": "metadata", "pairs": {}, "text": "t"}`), []string{"/marking not text"}},
		{"name", rec(`, "marking": {"source": "name"}`), nil},
		{"none_with_pairs_and_text", rec(`, "marking": {"source": "none", "pairs": {}, "text": "t"}`), []string{"/marking not pairs", "/marking not text"}},
		{"bad_pair_key", rec(`, "marking": {"source": "tags", "pairs": {"Name": "x"}}`), []string{"/marking/pairs/Name propertyNames"}},
		{"pair_not_string", rec(`, "marking": {"source": "tags", "pairs": {"a": 1}}`), []string{"/marking/pairs/a type"}},
		{"attributes", rec(`, "marking": {"source": "none"}, "attributes": {"is_default": "true", "Path": "x"}`), []string{"/attributes/Path propertyNames"}},
		{"record_with_count", rec(`, "marking": {"source": "none"}, "count": 1`), []string{"(root) not count"}},
		{"step_out_of_range", `{"version": 1, "kind": "delete", "id": "x", "type": "fake:vm", "region": "global", "step": 8}`, []string{"/step maximum"}},
		{"delete_with_marking", `{"version": 1, "kind": "delete", "id": "x", "type": "fake:vm", "region": "global", "step": 1, "marking": {"source": "none"}}`, []string{"(root) not marking"}},
		{"result_ok", `{"version": 1, "kind": "result", "id": "x", "outcome": "ok"}`, []string{"/outcome enum"}},
		{"result_error", `{"version": 1, "kind": "result", "id": "x", "outcome": "error", "code": "AccessDenied"}`, nil},
		{"step_error_without_code", `{"version": 1, "kind": "step", "name": "remove-role", "outcome": "error"}`, []string{"(root) required code"}},
		{"step_ok_with_code", `{"version": 1, "kind": "step", "name": "remove-role", "outcome": "ok", "code": "X"}`, []string{"(root) not code"}},
		{"step_bad_name", `{"version": 1, "kind": "step", "name": "Remove Role", "outcome": "ok"}`, []string{"/name pattern"}},
		{"end_negative", `{"version": 1, "kind": "end", "count": -1}`, []string{"/count minimum"}},
		{"unknown_kind", `{"version": 1, "kind": "other"}`, []string{"/kind enum"}},
		{"version_2", `{"version": 2, "kind": "end", "count": 0}`, []string{"/version const"}},
		{"bad_created_at", rec(`, "marking": {"source": "none"}, "created_at": "2026-12-15 18:05:00"`), []string{"/created_at pattern"}},
		{"bad_region", `{"version": 1, "kind": "delete", "id": "x", "type": "fake:vm", "region": "US-EAST-1", "step": 1}`, []string{"/region pattern"}},
		{"empty_id", `{"version": 1, "kind": "result", "id": "", "outcome": "absent"}`, []string{"/id minLength"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expect(t, s.Validate(mustJSON(t, c.doc)), c.want...)
		})
	}
}

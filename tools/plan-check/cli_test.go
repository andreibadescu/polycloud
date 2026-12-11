package plancheck

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// canary is put in the offending content of every input error; no message may repeat it (3.10, 3.13).
const canary = "zzcanaryzz"

// The closed error grammar of 3.10, written here as the test's own regular expressions, so a message that prints a
// value in place of a fixed phrase fails.
var (
	grammarYAMLKinds = []string{
		"invalid UTF-8", "byte-order mark", "tab", "carriage return", "NUL", "control character", "trailing space",
		"odd indent", "unexpected indent", "child under a scalar", "mapping and sequence entries in one block",
		"empty value", "empty document", "duplicate key", "invalid key", "reserved word as a key",
		"no space after a colon", "document marker", "directive", "flow collection", "anchor", "alias", "tag",
		"block scalar", "single quote", "merge key", "plain scalar starts with an indicator",
		"plain scalar holds a colon and a space", "plain scalar ends with a colon", "backslash",
		"unterminated quoted scalar", "text after a quoted scalar", "ambiguous plain scalar; quote it",
		"integer out of range", "sequence in a sequence", "nested deeper than 16 levels",
	}
	grammarContractReasons = []string{
		`is not a mapping`,
		`is missing or not a mapping`,
		`is missing or not a string`,
		`is missing or not a list`,
		`is missing or not a list of strings`,
		`is missing or not a list of seven strings`,
		`is missing or not a positive integer`,
		`is missing or not 1`,
		`is missing or not a run kind`,
		`is missing or not a stack class`,
		`is missing or not a token`,
		`is not anchored with \^ and \$`,
		`does not compile`,
		`is less than session\.expiry_margin_hours`,
		`holds an unknown key at line [0-9]+`,
		`holds an entry that is not a mapping at line [0-9]+`,
		`holds a value that is neither a provider code nor a type at line [0-9]+`,
		`holds a missing or unknown form at line [0-9]+`,
		`holds a missing or non-integer max at line [0-9]+`,
		`holds a non-integer min at line [0-9]+`,
		`holds a non-boolean global at line [0-9]+`,
		`holds a forbidden that is not a list of strings at line [0-9]+`,
		`holds a non-integer node_resource_group_max at line [0-9]+`,
		`holds an entry without a provider at line [0-9]+`,
		`holds a region that is not a string at line [0-9]+`,
		`holds zones that are not a mapping of strings at line [0-9]+`,
		`holds a type without a name attribute in plan-check's registry`,
	}
	grammarUsage = "usage: plan-check -repo <dir> -examples | plan-check -repo <dir> -preinit | " +
		"plan-check -repo <dir> -stack <provider>/<stack> -site <site> -run <run.yaml> <plan.json>"
)

// errorGrammar is the one line an exit-2 error may print, for files at the fixed paths of 3.3, under infra/, or at
// the command-line paths given.
func errorGrammar(paths ...string) *regexp.Regexp {
	files := []string{
		`contracts/(sites|tenants|cost-policy|tag-examples)\.yaml`, `contracts/accounts/(aws|azure|gcp)\.yaml`,
		`infra(/[A-Za-z0-9._-]+)*`,
	}
	for _, p := range paths {
		files = append(files, regexp.QuoteMeta(p))
	}
	file := `(` + strings.Join(files, "|") + `)`
	kinds := make([]string, len(grammarYAMLKinds))
	for i, k := range grammarYAMLKinds {
		kinds[i] = regexp.QuoteMeta(k)
	}
	keyPath := `(the top level|[A-Za-z][A-Za-z0-9_-]*(\[[0-9]+\])?(\.[A-Za-z0-9][A-Za-z0-9_-]*(\[[0-9]+\])?)*)`
	fieldPath := `[A-Za-z_][A-Za-z0-9_]*(\[[0-9]+\])*(\.[A-Za-z_][A-Za-z0-9_]*(\[[0-9]+\])*)*`
	forms := []string{
		`plan-check: ` + file + `: (cannot be read|is not a regular file|is larger than [0-9]+ bytes|` +
			`not valid JSON at byte [0-9]+|holds data after the JSON value|is not a JSON object)`,
		`plan-check: ` + file + `: line [0-9]+, column [0-9]+: (` + strings.Join(kinds, "|") + `)`,
		`plan-check: ` + file + `: line [0-9]+: not in the lock file form`,
		`plan-check: ` + file + `: ` + keyPath + ` (` + strings.Join(grammarContractReasons, "|") + `)`,
		`plan-check: plan: ` + fieldPath + `: (unexpected type|is missing|unsupported version|not a module address|` +
			`has no configuration resource|modules nested deeper than 32)`,
		`plan-check: infra: a path holds a character outside A-Z, a-z, 0-9, '\.', '_' and '-'`,
		`plan-check: internal error`,
		regexp.QuoteMeta(grammarUsage),
	}
	return regexp.MustCompile(`^(` + strings.Join(forms, "|") + `)\n$`)
}

// expectInputError runs plan-check and checks the exit-2 contract: nothing on stdout, exactly one line on stderr in
// the grammar, without the canary, and equal to want. paths are the command-line paths the grammar allows.
func expectInputError(t *testing.T, args []string, want string, paths ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	if code != 2 || stdout.Len() != 0 {
		t.Errorf("exit %d, stdout %q; want 2 and nothing", code, stdout.String())
	}
	got := stderr.String()
	if !errorGrammar(paths...).MatchString(got) {
		t.Errorf("stderr %q is not one line of the error grammar", got)
	}
	if strings.Contains(got, canary) {
		t.Errorf("stderr %q holds the canary", got)
	}
	if got != want+"\n" {
		t.Errorf("stderr %q, want %q", got, want+"\n")
	}
}

func TestUsageErrors(t *testing.T) {
	notADir := repoRoot + "/" + pathSites
	cases := []struct {
		name string
		args []string
	}{
		{"no flags", nil},
		{"an unknown flag", []string{"-repo", repoRoot, "-" + canary}},
		{"no -repo", []string{"-examples"}},
		{"-repo not a directory", []string{"-repo", notADir, "-examples"}},
		{"-repo missing", []string{"-repo", repoRoot + "/" + canary, "-examples"}},
		{"-examples with an argument", []string{"-repo", repoRoot, "-examples", canary}},
		{"-examples with -stack", []string{"-repo", repoRoot, "-examples", "-stack", "aws/network"}},
		{"-examples with -run", []string{"-repo", repoRoot, "-examples", "-run", canary + ".yaml"}},
		{"check mode without -run", []string{"-repo", repoRoot, "-stack", "aws/network", "-site", "aws1",
			canary + ".json"}},
		{"check mode without a plan", []string{"-repo", repoRoot, "-stack", "aws/network", "-site", "aws1", "-run",
			canary + ".yaml"}},
		{"check mode with two plans", []string{"-repo", repoRoot, "-stack", "aws/network", "-site", "aws1", "-run",
			"r.yaml", "a.json", "b.json"}},
		{"-stack aws/../x", []string{"-repo", repoRoot, "-stack", "aws/../x", "-site", "aws1", "-run", "r.yaml",
			"p.json"}},
		{"-stack of another provider", []string{"-repo", repoRoot, "-stack", "oci/network", "-site", "aws1", "-run",
			"r.yaml", "p.json"}},
		{"-stack 25 characters long", []string{"-repo", repoRoot, "-stack", "aws/abcdefghijklmnopqrstuvwxy", "-site",
			"aws1", "-run", "r.yaml", "p.json"}},
		{"an unknown -site", []string{"-repo", repoRoot, "-stack", "aws/network", "-site", canary, "-run", "r.yaml",
			"p.json"}},
		{"-preinit with -run", []string{"-repo", repoRoot, "-preinit", "-run", canary + ".yaml"}},
		{"-preinit with -examples", []string{"-repo", repoRoot, "-preinit", "-examples"}},
		{"-preinit with -stack", []string{"-repo", repoRoot, "-preinit", "-stack", "aws/network"}},
		{"-preinit with an argument", []string{"-repo", repoRoot, "-preinit", canary}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expectInputError(t, c.args, grammarUsage) })
	}
}

// TestCommandLineArguments checks -stack's length limit and -site's membership, which a stage-1 command line can't
// show apart from the other usage errors.
func TestCommandLineArguments(t *testing.T) {
	c := realContracts(t)
	for stack, want := range map[string]bool{
		"aws/abcdefghijklmnopqrstuvwx":  true,
		"aws/abcdefghijklmnopqrstuvwxy": false,
		"github/repository":             true,
	} {
		if got := stackArg.MatchString(stack) && c.stackArgOK(stack); got != want {
			t.Errorf("-stack %s: got %v, want %v", stack, got, want)
		}
	}
	for _, stack := range []string{"aws/../x", "aws/x/y", "aws/", "aws/Network", "aws/a--b", "azure-x/y", "aws/a-"} {
		if stackArg.MatchString(stack) {
			t.Errorf("-stack %s matches", stack)
		}
	}
	for site, want := range map[string]bool{"aws1": true, "gh0": true, "aws9": false, "": false} {
		if got := c.siteArgOK(site); got != want {
			t.Errorf("-site %q: got %v, want %v", site, got, want)
		}
	}
}

func TestInputErrors(t *testing.T) {
	sitesSize := int64(len(readRepo(t, pathSites)))
	cases := []struct {
		name  string
		edits map[string]func(string) string
		limit int64 // maxYAMLBytes for the case, when not 0
		want  string
	}{
		{"a missing file", map[string]func(string) string{pathSites: nil},
			0, "plan-check: contracts/sites.yaml: cannot be read"},
		{"a file over the limit", map[string]func(string) string{
			pathSites: func(s string) string { return s + "# " + canary + "\n" },
		}, sitesSize, "plan-check: contracts/sites.yaml: is larger than " + strconv.FormatInt(sitesSize, 10) + " bytes"},
		{"cost-policy.yaml with expiry_cap_hours: " + canary, map[string]func(string) string{
			pathCostPolicy: func(s string) string {
				return replaceOnce(t, s, "expiry_cap_hours: 12", "expiry_cap_hours: "+canary)
			},
		}, 0, "plan-check: contracts/cost-policy.yaml: session.expiry_cap_hours is missing or not a positive integer"},
		{"rules.yaml with an unknown top-level key", map[string]func(string) string{
			pathRules: func(s string) string { return s + canary + ": x\n" },
		}, 0, "plan-check: infra/modules/naming/rules.yaml: the top level holds an unknown key at line " +
			lineCount(readRepo(t, pathRules), 1)},
		{"tag-examples.yaml with an unknown section", map[string]func(string) string{
			pathTagExamples: func(s string) string { return s + canary + ":\n  valid:\n    - key: x\n" },
		}, 0, "plan-check: contracts/tag-examples.yaml: the top level holds an unknown key at line " +
			lineCount(readRepo(t, pathTagExamples), 1)},
		{"tenants.yaml with a flow collection", map[string]func(string) string{
			pathTenants: func(s string) string {
				return replaceOnce(t, s, "shared: platform", "shared: ["+canary+"]")
			},
		}, 0, "plan-check: contracts/tenants.yaml: line 4, column 9: flow collection"},
		{"tag-examples.yaml with a value that isn't a string", map[string]func(string) string{
			pathTagExamples: func(s string) string {
				return replaceOnce(t, s, "      value: polycloud\n", "      value:\n        "+canary+": x\n")
			},
		}, 0, "plan-check: contracts/tag-examples.yaml: tags.valid[0].value is missing or not a string"},
		{"rules.yaml with an unknown type field", map[string]func(string) string{
			pathRules: func(s string) string {
				return replaceOnce(t, s, "  aws_lb:\n    form: hyphen\n",
					"  aws_lb:\n    form: hyphen\n    "+canary+": x\n")
			},
		}, 0, "plan-check: infra/modules/naming/rules.yaml: types holds an unknown key at line " +
			lineOf(t, readRepo(t, pathRules), "  aws_lb:\n", 2)},
		{"sites.yaml with an ambiguous scalar", map[string]func(string) string{
			pathSites: func(s string) string {
				return replaceOnce(t, s, "region: eastus2", "region: 2026-12-15"+canary)
			},
		}, 0, "plan-check: contracts/sites.yaml: line " + lineOf(t, readRepo(t, pathSites), "    region: eastus2", 0) +
			", column 13: ambiguous plain scalar; quote it"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := copyRepo(t, c.edits)
			if c.limit != 0 {
				saved := maxYAMLBytes
				maxYAMLBytes = c.limit
				t.Cleanup(func() { maxYAMLBytes = saved })
			}
			expectInputError(t, []string{"-repo", repo, "-examples"}, c.want)
		})
	}
}

func TestInternalError(t *testing.T) {
	// A panic prints only the fixed line: Run recovers whatever the panic holds.
	var stderr bytes.Buffer
	code := Run([]string{"-repo", repoRoot, "-examples"}, panicWriter{}, &stderr)
	if code != 2 || stderr.String() != "plan-check: internal error\n" ||
		!errorGrammar().MatchString(stderr.String()) {
		t.Errorf("exit %d, stderr %q; want 2 and the internal error line", code, stderr.String())
	}
}

// panicWriter panics with the canary on every write.
type panicWriter struct{}

func (panicWriter) Write([]byte) (int, error) { panic(canary) }

// writeFile writes content at the repository path rel under repo.
func writeFile(t *testing.T, repo, rel, content string) {
	t.Helper()
	path := filepath.Join(repo, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestCheckInputErrors are check mode's input errors (3.13, stages 2 and 3): each puts the canary in the offending
// content.
func TestCheckInputErrors(t *testing.T) {
	createRun := readRepo(t, "tools/plan-check/testdata/runs/create.yaml")
	stackFile := readRepo(t, "tools/plan-check/testdata/repo/infra/aws/bootstrap/stack.yaml")
	cases := []struct {
		name  string
		plan  testCase // the plan's base and changes, with base aws-bootstrap when empty
		raw   string   // the whole plan file, when not ""
		run   string   // the whole run record, when not ""
		files map[string]string
		limit int64 // maxPlanBytes, when not 0
		want  string
	}{
		{name: "a plan that isn't JSON", raw: `{"zzcanaryzz`, want: "<plan>: not valid JSON at byte 12"},
		{name: "data after the JSON value", raw: `{} zzcanaryzz`, want: "<plan>: holds data after the JSON value"},
		{name: "a plan that isn't an object", raw: `["zzcanaryzz"]`, want: "<plan>: is not a JSON object"},
		{name: "a plan over the limit", raw: `{"format_version": "zzcanaryzz"}`, limit: 10,
			want: "<plan>: is larger than 10 bytes"},
		{name: "format_version " + canary, plan: testCase{Set: []pointerSet{
			{"/format_version", []byte(`"zzcanaryzz"`)}}},
			want: "plan-check: plan: format_version: unsupported version"},
		{name: "resource_changes a string", plan: testCase{Set: []pointerSet{
			{"/resource_changes", []byte(`"zzcanaryzz"`)}}},
			want: "plan-check: plan: resource_changes: unexpected type"},
		{name: "a module_address cut short", plan: testCase{Set: []pointerSet{
			{"/resource_changes/0/module_address", []byte(`"module.zzcanaryzz["`)}}},
			want: "plan-check: plan: resource_changes[0].module_address: not a module address"},
		{name: "a checked change with no configuration resource", plan: testCase{Set: []pointerSet{
			{"/resource_changes/1/address", []byte(`"aws_iam_role.zzcanaryzz"`)},
			{"/resource_changes/1/name", []byte(`"zzcanaryzz"`)}}},
			want: "plan-check: plan: resource_changes[1]: has no configuration resource"},
		{name: "a provider expression that isn't an object", plan: testCase{Set: []pointerSet{
			{"/configuration/provider_config/aws/expressions/allowed_account_ids", []byte(`["zzcanaryzz"]`)}}},
			want: "plan-check: plan: configuration.provider_config.expressions.allowed_account_ids: unexpected type"},
		{name: "a google_project data source whose values is a string", plan: testCase{Base: "gcp-network",
			Set: []pointerSet{{"/prior_state/values/root_module/resources/0/values", []byte(`"zzcanaryzz"`)}}},
			want: "plan-check: plan: prior_state.values.root_module.resources[0].values: unexpected type"},
		{name: "a change's after.tags the string " + canary, plan: testCase{Base: "azure-account",
			Set: []pointerSet{{"/resource_changes/1/change/after/tags", []byte(`"zzcanaryzz"`)}}},
			want: "plan-check: plan: resource_changes[1].change.after.tags: unexpected type"},
		{name: "a run record with a backslash in a quoted scalar",
			run:  strings.Replace(createRun, "kind: create\n", "kind: \"zzcanaryzz\\x\"\n", 1),
			want: "<run>: line 4, column 18: backslash"},
		{name: "a run record whose kind isn't a run kind",
			run:  strings.Replace(createRun, "kind: create\n", "kind: zzcanaryzz\n", 1),
			want: "<run>: kind is missing or not a run kind"},
		{name: "a run record whose instances is a string",
			run:  "version: 1\nid: r-20261212-01\nkind: create\nstarted_at: \"2026-12-12T09:00:00Z\"\ninstances: zzcanaryzz\n",
			want: "<run>: instances is not a mapping"},
		{name: "a stack.yaml whose class isn't a stack class",
			files: map[string]string{"infra/aws/bootstrap/stack.yaml": strings.Replace(stackFile, "class: bootstrap",
				"class: zzcanaryzz", 1)},
			want: "plan-check: infra/aws/bootstrap/stack.yaml: class is missing or not a stack class"},
		{name: "an accounts file outside the YAML subset",
			files: map[string]string{"contracts/accounts/aws.yaml": "version: 1\nprovider: aws\naccount_id: [zzcanaryzz]\n"},
			want:  "plan-check: contracts/accounts/aws.yaml: line 3, column 13: flow collection"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := testRepo(t, nil)
			for rel, content := range c.files {
				writeFile(t, repo, rel, content)
			}
			if c.plan.Base == "" {
				c.plan.Base = "aws-bootstrap"
			}
			stack, site, run, _ := caseArgs(t, c.plan)
			plan := casePlan(t, c.plan)
			if c.raw != "" {
				plan = writeTemp(t, "plan.json", []byte(c.raw))
			}
			if c.run != "" {
				run = writeTemp(t, "run.yaml", []byte(c.run))
			}
			if c.limit != 0 {
				saved := maxPlanBytes
				maxPlanBytes = c.limit
				t.Cleanup(func() { maxPlanBytes = saved })
			}
			want := strings.NewReplacer("<plan>", "plan-check: "+plan, "<run>", "plan-check: "+run).Replace(c.want)
			expectInputError(t, []string{"-repo", repo, "-stack", stack, "-site", site, "-run", run, plan}, want,
				plan, run)
		})
	}
}

// TestPreinitInputErrors are the pre-init check's input errors (3.13, stage 5): each puts the canary in the offending
// content or name.
func TestPreinitInputErrors(t *testing.T) {
	config := mainAWS
	cases := []struct {
		name  string
		files map[string]string
		limit int64 // maxSourceBytes, when not 0
		want  string
	}{
		{name: "a lock file with a line " + canary,
			files: map[string]string{preinitLock: lockAWS + canary + "\n"},
			want:  "plan-check: " + preinitLock + ": line " + lineCount(lockAWS, 1) + ": not in the lock file form"},
		{name: "a directory under infra/ named zz canaryzz",
			files: map[string]string{"infra/zz canaryzz/main.tf": config},
			want:  "plan-check: infra: a path holds a character outside A-Z, a-z, 0-9, '.', '_' and '-'"},
		{name: "a .tf.json holding {\"" + canary + " cut short",
			files: map[string]string{preinitStack + "/main.tf.json": `{"zzcanaryzz`},
			want:  "plan-check: " + preinitStack + "/main.tf.json: not valid JSON at byte 12"},
		{name: "a configuration file over the limit",
			files: map[string]string{preinitMain: config + "# " + canary + "\n"},
			limit: int64(len(config)),
			want:  "plan-check: " + preinitMain + ": is larger than " + strconv.Itoa(len(config)) + " bytes"},
		{name: "a repository without infra/", files: nil, want: "plan-check: infra: cannot be read"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := t.TempDir()
			for rel, content := range c.files {
				writeFile(t, repo, rel, content)
			}
			if c.limit != 0 {
				saved := maxSourceBytes
				maxSourceBytes = c.limit
				t.Cleanup(func() { maxSourceBytes = saved })
			}
			expectInputError(t, []string{"-repo", repo, "-preinit"}, c.want)
		})
	}
}

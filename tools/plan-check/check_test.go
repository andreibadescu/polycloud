package plancheck

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// base is a compliant plan of 3.11, testdata/plans/<name>.json, with its stack, site, run record and the number of
// changes its success line counts.
type base struct {
	stack, site, run string
	changes          int
}

var bases = map[string]base{
	"aws-bootstrap":     {"aws/bootstrap", "aws0", "create.yaml", 5},
	"aws-account":       {"aws/account", "aws0", "create.yaml", 4},
	"aws-network":       {"aws/network", "aws1", "session.yaml", 3},
	"azure-account":     {"azure/account", "az0", "create.yaml", 7},
	"gcp-bootstrap":     {"gcp/bootstrap", "gcp0", "create.yaml", 5},
	"gcp-network":       {"gcp/network", "gcp0", "session.yaml", 4},
	"github-repository": {"github/repository", "gh0", "create.yaml", 2},
}

// testCase is a file of testdata/cases (3.12).
type testCase struct {
	Base    string            `json:"base"`
	Run     string            `json:"run"`
	Stack   string            `json:"stack"`
	Site    string            `json:"site"`
	Files   map[string]string `json:"files"`
	Set     []pointerSet      `json:"set"`
	Delete  []string          `json:"delete"`
	Exit    int               `json:"exit"`
	Want    []string          `json:"want"`
	Secrets []string          `json:"secrets"`
}

type pointerSet struct {
	Path  string          `json:"path"`
	Value json.RawMessage `json:"value"`
}

// testRepo builds a repository in a temporary directory: the real contracts and rules.yaml, the tree under
// testdata/repo, then files, each mapping a repository path to a testdata file copied over it (3.11).
func testRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := copyRepo(t, nil)
	err := filepath.WalkDir("testdata/repo", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel("testdata/repo", path)
		if err != nil {
			return err
		}
		return copyFile(path, filepath.Join(dir, rel))
	})
	if err != nil {
		t.Fatal(err)
	}
	for rel, src := range files {
		from, to := filepath.Join("testdata", filepath.FromSlash(src)), filepath.Join(dir, filepath.FromSlash(rel))
		if err := copyFile(from, to); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func copyFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o644)
}

// writeTemp writes data to a new file in a temporary directory and returns its path.
func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// decodeAny decodes JSON as plan-check does, numbers kept as json.Number.
func decodeAny(t *testing.T, data []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// pointerTokens splits an RFC 6901 JSON Pointer.
func pointerTokens(p string) ([]string, error) {
	if !strings.HasPrefix(p, "/") {
		return nil, errors.New("a pointer starts with /")
	}
	tokens := strings.Split(p[1:], "/")
	for i, tok := range tokens {
		tokens[i] = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
	}
	return tokens, nil
}

// setAt creates or replaces the value at tokens; a final "-" appends to an array. Every parent must exist.
func setAt(node any, tokens []string, v any) (any, error) {
	if len(tokens) == 0 {
		return v, nil
	}
	switch n := node.(type) {
	case map[string]any:
		child, ok := n[tokens[0]]
		if !ok && len(tokens) > 1 {
			return nil, errors.New("no member " + tokens[0])
		}
		nv, err := setAt(child, tokens[1:], v)
		n[tokens[0]] = nv
		return n, err
	case []any:
		if tokens[0] == "-" && len(tokens) == 1 {
			return append(n, v), nil
		}
		i, err := strconv.Atoi(tokens[0])
		if err != nil || i < 0 || i >= len(n) {
			return nil, errors.New("no item " + tokens[0])
		}
		nv, err := setAt(n[i], tokens[1:], v)
		n[i] = nv
		return n, err
	}
	return nil, errors.New("not a container at " + tokens[0])
}

// deleteAt removes the value at tokens, which must exist.
func deleteAt(node any, tokens []string) (any, error) {
	switch n := node.(type) {
	case map[string]any:
		child, ok := n[tokens[0]]
		if !ok {
			return nil, errors.New("no member " + tokens[0])
		}
		if len(tokens) == 1 {
			delete(n, tokens[0])
			return n, nil
		}
		nv, err := deleteAt(child, tokens[1:])
		n[tokens[0]] = nv
		return n, err
	case []any:
		i, err := strconv.Atoi(tokens[0])
		if err != nil || i < 0 || i >= len(n) {
			return nil, errors.New("no item " + tokens[0])
		}
		if len(tokens) == 1 {
			return append(n[:i:i], n[i+1:]...), nil
		}
		nv, err := deleteAt(n[i], tokens[1:])
		n[i] = nv
		return n, err
	}
	return nil, errors.New("not a container at " + tokens[0])
}

// casePlan writes the case's base plan, its set and then its delete applied in order, to a temporary file.
func casePlan(t *testing.T, c testCase) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata/plans", c.Base+".json"))
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAny(t, data)
	for _, s := range c.Set {
		tokens, err := pointerTokens(s.Path)
		if err == nil {
			doc, err = setAt(doc, tokens, decodeAny(t, s.Value))
		}
		if err != nil {
			t.Fatalf("set %s: %v", s.Path, err)
		}
	}
	for _, p := range c.Delete {
		tokens, err := pointerTokens(p)
		if err == nil {
			doc, err = deleteAt(doc, tokens)
		}
		if err != nil {
			t.Fatalf("delete %s: %v", p, err)
		}
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return writeTemp(t, "plan.json", out)
}

// caseArgs are the stack, site, run record and instance of a case: its base's unless it overrides them.
func caseArgs(t *testing.T, c testCase) (stack, site, run, instance string) {
	t.Helper()
	b, ok := bases[c.Base]
	if !ok {
		t.Fatalf("unknown base %q", c.Base)
	}
	stack, site, run = b.stack, b.site, b.run
	if c.Stack != "" {
		stack = c.Stack
	}
	if c.Site != "" {
		site = c.Site
	}
	if c.Run != "" {
		run = c.Run
	}
	_, name, _ := strings.Cut(stack, "/")
	return stack, site, filepath.Join("testdata/runs", run), site + "-" + name
}

// runCase runs check mode on a case and returns its instance, exit code, stdout and stderr.
func runCase(t *testing.T, c testCase) (string, int, string, string) {
	t.Helper()
	stack, site, run, instance := caseArgs(t, c)
	repo := testRepo(t, c.Files)
	var stdout, stderr bytes.Buffer
	code := Run([]string{"-repo", repo, "-stack", stack, "-site", site, "-run", run, casePlan(t, c)}, &stdout, &stderr)
	return instance, code, stdout.String(), stderr.String()
}

// loadCases reads every file of testdata/cases, each of which must be a .json case.
func loadCases(t *testing.T) map[string]testCase {
	t.Helper()
	entries, err := os.ReadDir("testdata/cases")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]testCase{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok || !e.Type().IsRegular() {
			t.Errorf("testdata/cases/%s is not a .json case file", e.Name())
			continue
		}
		data, err := os.ReadFile(filepath.Join("testdata/cases", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		var c testCase
		if err := dec.Decode(&c); err != nil {
			t.Fatalf("testdata/cases/%s: %v", e.Name(), err)
		}
		cases[name] = c
	}
	return cases
}

func sortedNames[V any](m map[string]V) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func TestCompliant(t *testing.T) {
	for _, name := range sortedNames(bases) {
		t.Run(name, func(t *testing.T) {
			instance, code, stdout, stderr := runCase(t, testCase{Base: name})
			want := "plan-check: " + instance + ": ok, " + strconv.Itoa(bases[name].changes) +
				" resource changes and 1 provider configurations checked\n"
			if code != 0 || stdout != want || stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, stdout, stderr, want)
			}
			t.Log(strings.TrimSuffix(stdout, "\n"))
		})
	}
}

func TestCases(t *testing.T) {
	cases := loadCases(t)
	for _, name := range sortedNames(cases) {
		c := cases[name]
		t.Run(name, func(t *testing.T) {
			instance, code, stdout, stderr := runCase(t, c)
			for _, line := range strings.Split(strings.TrimSuffix(stdout+stderr, "\n"), "\n") {
				t.Log(line)
			}
			if code != c.Exit || stderr != "" {
				t.Fatalf("exit %d, stderr %q; want %d and nothing", code, stderr, c.Exit)
			}
			prefix := "plan-check: " + instance + ": "
			var want string
			switch c.Exit {
			case 0:
				if len(c.Want) != 0 {
					t.Fatal("a case with exit 0 wants no findings")
				}
				re := regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) +
					`ok, [0-9]+ resource changes and [0-9]+ provider configurations checked\n$`)
				if !re.MatchString(stdout) {
					t.Errorf("stdout %q is not the success line", stdout)
				}
			case 1:
				if len(c.Want) == 0 {
					t.Fatal("a case with exit 1 wants findings")
				}
				for _, w := range c.Want {
					want += prefix + w + "\n"
				}
				want += prefix + "failed, findings: " + strconv.Itoa(len(c.Want)) + "\n"
				if stdout != want {
					t.Errorf("stdout\n%s\nwant\n%s", stdout, want)
				}
			default:
				t.Fatalf("a case exits 0 or 1, not %d", c.Exit)
			}
			for _, s := range c.Secrets {
				if strings.Contains(stdout+stderr, s) {
					t.Errorf("the output holds the secret %q", s)
				}
			}
		})
	}
}

// The reason table of 3.10, written here as the test's own regular expressions. Placeholders take only the closed
// lists below and the case's own instance, site and provider, so a value printed in place of a key fails. <attr> is
// the registry's attributes of 3.9, plus resource_group_name, which name-unknown can name for the AKS node resource
// group check of 3.8.6 (owner decision 5).
const (
	gAttr = `((tags|tags_all) Name|tags|tags_all|labels|resource_labels|terraform_labels|effective_labels|` +
		`description|metadata|billing_account|billing_account_id|project|repository|name|region|zone|location|` +
		`bucket|project_id|account_id|role_id|dataset_id|display_name|resource_group_name)`
	gKey  = `(project|session|site|tenant|package|stack|expires|Name|scope)`
	gKeys = gKey + `(, ` + gKey + `)*`
	gArg  = `(allowed_account_ids|insecure|tenant_id|subscription_id|auxiliary_tenant_ids|metadata_host|environment|` +
		`oidc_request_url|msi_endpoint|add_terraform_attribution_label|universe_domain|owner|organization|base_url|` +
		`cache_path)`
	gField   = `(id|started_at|planned_end|expires_at|account_id|tenant_id|subscription_id|billing_account_id)`
	gType    = `[a-z][a-z0-9]*(_[a-z0-9]+)+`
	gForm    = `(hyphen|alnum|resource-group|node-pool|fallback|s3-account-regional)`
	gN       = `[0-9]+`
	gKind    = `(session|create|destroy|close)`
	gClass   = `(bootstrap|baseline|session)`
	gID      = `s-[0-9]{8}-[0-9]{2}`
	gPackage = `[a-z][a-z0-9]*(-[a-z0-9]+)*`
	gFamily  = `(aws|azure|gcp)`
	gKeyAddr = `(\[[0-9]+\]|\["([^"\\]|\\.)*"\])?`
	gSubject = `(plan|run record|stack\.yaml|contracts/accounts/` + gFamily + `\.yaml|provider_config [A-Za-z0-9_.:-]+|` +
		`(module\.[A-Za-z_][A-Za-z0-9_-]*` + gKeyAddr + `\.)*((data|action)\.)?[a-z][a-z0-9_]*\.[A-Za-z_][A-Za-z0-9_-]*` +
		gKeyAddr + `|module\.[A-Za-z_][A-Za-z0-9_-]*(\.module\.[A-Za-z_][A-Za-z0-9_-]*)*)`
)

// grammar is every line check mode may print for an instance, site and -stack provider.
func grammar(instance, site, provider string) *regexp.Regexp {
	i, s, p := regexp.QuoteMeta(instance), regexp.QuoteMeta(site), regexp.QuoteMeta(provider)
	reasons := map[string][]string{
		"plan-errored":      {`the plan reports an error`},
		"plan-incomplete":   {`the plan is incomplete or defers changes`},
		"action":            {`unknown planned action`},
		"action-invocation": {`the plan invokes an action`},
		"provisioner":       {`has a (local-exec|remote-exec|file) provisioner`, `has a provisioner of another type`},
		"external-data":     {`the external data source runs a local program`},
		"remote-state":      {`terraform_remote_state reads another instance's state`},
		"module-source":     {`the module source is not a local path under infra/`},
		"instance": {`a ` + gKind + ` run can't apply a ` + gClass + ` stack`, i + ` is missing from its instances`,
			`class is not the run record's`, `package is not the run record's`, `provider is not ` + p,
			`sites don't include ` + s, gField + ` is missing or malformed`},
		"provider-denied": {`uses a provider outside plan-check's list`},
		"provider-family": {`uses a provider outside its type's family`},
		"provider-key":    {`uses a provider configuration missing from provider_config`},
		"provider-pin": {gArg + ` is not set`, gArg + ` is not a literal`,
			gArg + ` is not the value in contracts/accounts/` + gFamily + `\.yaml`, `owner is not the repository's owner`,
			gArg + ` is set`, `a custom endpoint argument is set`, `add_terraform_attribution_label is not the constant false`,
			gField + ` is not filled in`},
		"billing-account": {gAttr + ` is not set`, gAttr + ` is unknown at plan time`,
			gAttr + ` is not the value in contracts/accounts/gcp\.yaml`},
		"gcp-project": {gAttr + ` is unknown at plan time`,
			gAttr + ` is not a project linked to the pinned billing account`},
		"github-repository": {gAttr + ` is not polycloud`, gAttr + ` is unknown at plan time`,
			`is not scoped to a repository by name`},
		"tags-missing": {gAttr + ` lacks ` + gKeys},
		"tags-unknown": {gAttr + ` is unknown at plan time`},
		"tag-key": {gAttr + ` holds a key outside the lab's keys`, gAttr + ` holds Name, allowed on AWS types only`,
			gAttr + ` holds scope, allowed on google_project only`},
		"label-external": {`effective_labels holds a label outside terraform_labels`},
		"tag-value":      {gAttr + ` ` + gKey + ` is not valid`},
		"marking-missing": {gAttr + ` is not set`, gAttr + ` is not the lab's description encoding`,
			`metadata is not a JSON object`},
		"stack-mismatch":       {gAttr + ` stack is not ` + i, gAttr + ` doesn't carry ` + i},
		"site-mismatch":        {gAttr + ` site is not ` + s},
		"package-mismatch":     {gAttr + ` package is not ` + gPackage},
		"session-mismatch":     {gAttr + ` session is not ` + gID, gAttr + ` session is not persistent`},
		"idle-in-session":      {gAttr + ` expires is idle in a session stack`},
		"expiry-in-persistent": {gAttr + ` expires is not idle in a ` + gClass + ` stack`},
		"expiry-record":        {gAttr + ` expires is not the run record's expires_at`},
		"expiry-cap":           {gAttr + ` expires is past the cost policy's cap`},
		"name": {gAttr + ` is not in the ` + gForm + ` form for ` + gType,
			gAttr + ` doesn't start with pc and a site`, gAttr + ` names a site of another provider`,
			gAttr + ` is longer than ` + gN + ` for ` + gType, gAttr + ` is shorter than ` + gN + ` for ` + gType,
			gAttr + ` holds a substring ` + gType + ` forbids`,
			gAttr + ` is not in this account's S3 namespace for its site's region`, gAttr + ` is not pc-` + i,
			`the AKS node resource group is longer than ` + gN},
		"name-unknown":     {gAttr + ` is not set`, gAttr + ` is unknown at plan time`},
		"gcp-network-mode": {`auto_create_subnetworks is not false`},
		"tag-replace":      {`replaced only because of a tag change`},
		"gcp-region":       {gAttr + ` is outside the lab's Google Cloud regions`, gAttr + ` is unknown at plan time`},
	}
	var rules []string
	for _, rule := range sortedNames(reasons) {
		rules = append(rules, regexp.QuoteMeta(rule)+`: (`+strings.Join(reasons[rule], "|")+`)`)
	}
	return regexp.MustCompile(`^plan-check: ` + i + `: (` + gSubject + `: (` + strings.Join(rules, "|") + `)|` +
		`failed, findings: [0-9]+|ok, [0-9]+ resource changes and [0-9]+ provider configurations checked)$`)
}

func TestGrammar(t *testing.T) {
	all := loadCases(t)
	for _, name := range sortedNames(bases) {
		all["compliant "+name] = testCase{Base: name}
	}
	for _, name := range sortedNames(all) {
		c := all[name]
		t.Run(name, func(t *testing.T) {
			stack, site, _, _ := caseArgs(t, c)
			provider, _, _ := strings.Cut(stack, "/")
			instance, _, stdout, stderr := runCase(t, c)
			re := grammar(instance, site, provider)
			for _, line := range strings.Split(strings.TrimSuffix(stdout, "\n"), "\n") {
				if !re.MatchString(line) {
					t.Errorf("%q is not in the reason table", line)
				}
			}
			if stderr != "" {
				t.Errorf("stderr %q", stderr)
			}
		})
	}
}

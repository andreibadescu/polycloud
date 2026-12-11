package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
)

// The command end to end against the fake CLIs, on the fixture session of plan 3.17: a test repository holding
// the real shared contracts and the fixture account contracts, and a copy of the fixture record with its
// aws-tags.json, next to which report writes cost.json and cost.md.

const (
	testdata = "../../testdata/"
	realRepo = "../../../../"
)

func at(s string) time.Time {
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return v.UTC()
}

var baseRun = at("2026-12-17T06:30:00Z")

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// testRepo builds a repository with the real shared contracts and the fixture accounts.
func testRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, f := range []string{"contracts/sites.yaml", "contracts/tenants.yaml", "contracts/cost-policy.yaml", "infra/modules/naming/rules.yaml"} {
		copyFile(t, realRepo+f, filepath.Join(dir, f))
	}
	for _, p := range []string{"aws", "azure", "gcp"} {
		copyFile(t, testdata+"accounts/"+p+".yaml", filepath.Join(dir, "contracts/accounts", p+".yaml"))
	}
	return dir
}

// testRecord copies the fixture record and its aws-tags.json into a directory of their own.
func testRecord(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copyFile(t, testdata+"records/s-20261215-01/run.yaml", filepath.Join(dir, "run.yaml"))
	copyFile(t, testdata+"records/s-20261215-01/aws-tags.json", filepath.Join(dir, "aws-tags.json"))
	return filepath.Join(dir, "run.yaml")
}

// world is one test's fake CLIs, repository, record and clock.
type world struct {
	t      *testing.T
	f      *clitest.Fake
	tmp    string
	repo   string
	record string
	now    time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	tmp := t.TempDir()
	f := clitest.New(t, tmp)
	for _, p := range []string{"aws", "azure", "gcp"} {
		f.Load(testdata + "cli/" + p + ".json")
	}
	return &world{t: t, f: f, tmp: tmp, repo: testRepo(t), record: testRecord(t), now: baseRun}
}

// run runs the command and returns its exit code, stdout and stderr.
func (w *world) run(args ...string) (int, string, string) {
	w.t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut, Deps{Runner: w.f, Now: func() time.Time { return w.now }, TempRoot: w.tmp})
	if entries, _ := os.ReadDir(w.tmp); len(entries) != 0 {
		w.t.Errorf("%d entries left in the temporary root", len(entries))
	}
	return code, out.String(), errOut.String()
}

func (w *world) report(extra ...string) (int, string, string) {
	return w.run(append([]string{"report", "--repo", w.repo, "--record", w.record}, extra...)...)
}

func (w *world) afterEnd(extra ...string) (int, string, string) {
	return w.run(append([]string{"after-end", "--repo", w.repo, "--record", w.record}, extra...)...)
}

func (w *world) output(name string) string {
	w.t.Helper()
	data, err := os.ReadFile(filepath.Join(filepath.Dir(w.record), name))
	if err != nil {
		w.t.Fatal(err)
	}
	return string(data)
}

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(testdata + "golden/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func lines(s ...string) string {
	return strings.Join(s, "\n") + "\n"
}

// The calls variants edit.
var (
	awsData = []string{"aws", "s3api", "get-object", "--bucket", "pc-aws0-fixture-exports", "--key",
		"fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-00001.csv.gz",
		"--expected-bucket-owner", "111122223333", "--region", "us-east-1", clitest.Tmp, "--output", "json", "--no-cli-pager"}
	awsManifest = []string{"aws", "s3api", "get-object", "--bucket", "pc-aws0-fixture-exports", "--key",
		"fixture-prefix/pc-aws0-fixture-focus/metadata/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-Manifest.json",
		"--expected-bucket-owner", "111122223333", "--region", "us-east-1", clitest.Tmp, "--output", "json", "--no-cli-pager"}
	azBlobList = []string{"az", "storage", "blob", "list", "--account-name", "pcaz0fixtureexports", "--container-name",
		"fixture-exports", "--prefix", "fixture-root/", "--auth-mode", "login", "--num-results", "*", "--output", "json",
		"--only-show-errors"}
	bq        = []string{"bq", "--format=json", "--headless", "--quiet", "--project_id=polycloud-persist-fx01"}
	bqQuery   = append(append([]string(nil), bq...), "query", "--use_legacy_sql=false", "--maximum_bytes_billed=1073741824", "--max_rows=100000")
	focusAsOf = append(append([]string(nil), bqQuery...),
		"SELECT FORMAT_TIMESTAMP('%Y-%m-%dT%H:%M:%SZ', MAX(x_ExportTime)) AS as_of FROM `polycloud-persist-fx01.gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us.gcp_billing_export_focus_01A2B3_C4D5E6_F7A8B9`")
)

// focusRows gives the FOCUS row query's call at the given run's time.
func (w *world) focusRows(run string) []string {
	w.t.Helper()
	sql := strings.TrimSuffix(golden(w.t, "gcp-focus-rows.sql"), "\n")
	return append(append([]string(nil), bqQuery...), "--parameter=read_start:STRING:2026-12-15T18:00:00Z",
		"--parameter=read_end:STRING:"+run, sql)
}

// on changes a call's answer.
func (w *world) on(call []string, change func(*clitest.Answer)) {
	w.t.Helper()
	a, ok := w.f.Answer(call[0], call[1:]...)
	if !ok {
		w.t.Fatalf("no answer for %v", call)
	}
	change(&a)
	w.f.On(a, call[0], call[1:]...)
}

// editJSON changes a call's JSON answer.
func (w *world) editJSON(call []string, change func(v any)) {
	w.t.Helper()
	w.on(call, func(a *clitest.Answer) {
		var v any
		if err := json.Unmarshal([]byte(a.Stdout), &v); err != nil {
			w.t.Fatal(err)
		}
		change(v)
		data, err := json.Marshal(v)
		if err != nil {
			w.t.Fatal(err)
		}
		a.Stdout = string(data)
	})
}

// fixture writes a variant fixture and returns its path.
func (w *world) fixture(name, text string) string {
	w.t.Helper()
	p := filepath.Join(w.t.TempDir(), name)
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return p
}

// awsRow adds a row to the AWS data file.
func (w *world) awsRow(row string) {
	w.t.Helper()
	base, err := os.ReadFile(testdata + "aws/focus.csv")
	if err != nil {
		w.t.Fatal(err)
	}
	path := w.fixture("focus.csv", string(base)+row+"\n")
	w.on(awsData, func(a *clitest.Answer) { a.File = path })
}

// azureBlobsFail answers the Azure blob listing with the missing blob data role's error.
func (w *world) azureBlobsFail() {
	w.f.On(clitest.Answer{Exit: 1, Stderr: "ERROR: \nYou do not have the required permissions needed to perform this operation.\n" +
		"Depending on your operation, you may need to be assigned one of the following roles: fixture.owner@example.com\n" +
		"ErrorCode:AuthorizationPermissionMismatch\n"}, azBlobList[0], azBlobList[1:]...)
}

// TestReport: report end to end gives the golden files, from either Google source.
func TestReport(t *testing.T) {
	w := newWorld(t)
	code, out, errOut := w.report()
	want := lines(
		"report: window 2026-12-15T18:00:00Z to 2026-12-15T22:41:07Z, end from ended_at",
		"report aws: data, measured, data as of 2026-12-17T03:00:00Z, source focus-1.2",
		"report azure: data, estimated, data as of 2026-12-17T06:00:00Z, source focus",
		"report gcp: data, estimated, data as of 2026-12-16T21:00:00Z, source focus",
		"report: wrote cost.json and cost.md",
	)
	if code != 0 || out != want || errOut != "" {
		t.Errorf("exit %d\n%s\nwant\n%s\nstderr %s", code, out, want, errOut)
	}
	if got := w.output("cost.json"); got != golden(t, "cost.json") {
		t.Errorf("cost.json differs from the golden file:\n%s", got)
	}
	if got := w.output("cost.md"); got != golden(t, "cost.md") {
		t.Errorf("cost.md differs from the golden file:\n%s", got)
	}

	for _, c := range []struct {
		name, flag, reason string
		edit               func(*world)
	}{
		{"forced", "standard", "forced", nil},
		{"FOCUS missing", "auto", "focus-missing", func(w *world) {
			w.editJSON(append(append([]string(nil), bq...), "ls", "--max_results=1000"), func(v any) {
				l := v.([]any)
				l[1] = l[0]
			})
		}},
	} {
		t.Run("standard source, "+c.name, func(t *testing.T) {
			w := newWorld(t)
			if c.edit != nil {
				c.edit(w)
			}
			code, out, _ := w.report("--gcp-source", c.flag)
			if code != 0 || !strings.Contains(out, "report gcp: data, estimated, data as of 2026-12-16T21:00:00Z, source standard, fallback "+c.reason+"\n") {
				t.Errorf("exit %d\n%s", code, out)
			}
			md := strings.Replace(golden(t, "cost.md"), "## gcp\n\nSource: focus.", "## gcp\n\nSource: standard, fallback reason "+c.reason+".", 1)
			if got := w.output("cost.md"); got != md {
				t.Errorf("cost.md:\n%s", got)
			}
			js := strings.Replace(golden(t, "cost.json"), `"provider": "gcp",
      "status": "data",
      "source": "focus",`, `"provider": "gcp",
      "status": "data",
      "source": "standard",
      "fallback_reason": "`+c.reason+`",`, 1)
			if got := w.output("cost.json"); got != js {
				t.Errorf("cost.json:\n%s", got)
			}
		})
	}
}

// TestReportSharedInputFails: a broken shared contract exits 2 and leaves the earlier report as it was.
func TestReportSharedInputFails(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Dir(w.record)
	if err := os.WriteFile(filepath.Join(dir, "cost.json"), []byte("earlier\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sites := filepath.Join(w.repo, "contracts/sites.yaml")
	data, _ := os.ReadFile(sites)
	if err := os.WriteFile(sites, append(data, []byte("broken: [flow]\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := w.report()
	if code != 2 || out != "" || !strings.HasPrefix(errOut, "report: contracts/sites.yaml line ") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if got := w.output("cost.json"); got != "earlier\n" {
		t.Errorf("cost.json changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "cost.md")); err == nil {
		t.Error("cost.md written")
	}
	if len(w.f.Calls()) != 0 {
		t.Error("a CLI call after a shared input failed")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 3 {
		t.Errorf("%d files in the record's directory, want run.yaml, aws-tags.json and cost.json", len(entries))
	}
}

// TestProviderError: one provider's read fails while the others are read, decided and written.
func TestProviderError(t *testing.T) {
	w := newWorld(t)
	w.azureBlobsFail()
	code, out, errOut := w.report()
	if code != 2 || !strings.Contains(out, "report azure: error, az storage blob list failed, code AuthorizationPermissionMismatch\n") ||
		!strings.Contains(out, "report aws: data, measured") || !strings.Contains(out, "report: wrote cost.json and cost.md, 1 provider error\n") {
		t.Errorf("exit %d\n%s", code, out)
	}
	if errOut != "report azure: az storage blob list failed, code AuthorizationPermissionMismatch\n" {
		t.Errorf("stderr %q", errOut)
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(w.output("cost.json")), &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(golden(t, "cost.json")), &want); err != nil {
		t.Fatal(err)
	}
	want["providers"].([]any)[1] = map[string]any{"provider": "azure", "status": "error"}
	want["totals"] = map[string]any{"omitted": "provider-error"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("cost.json:\n%s", w.output("cost.json"))
	}
	md := w.output("cost.md")
	g := golden(t, "cost.md")
	awsSection := g[strings.Index(g, "## aws"):strings.Index(g, "## azure")]
	gcpSection := g[strings.Index(g, "## gcp"):strings.Index(g, "## All providers")]
	for _, s := range []string{awsSection, gcpSection, "## azure\n\nIts data couldn't be read in this run; the run's output says why.\n\n",
		"## All providers\n\nNo totals: a provider's data couldn't be read in this run.\n"} {
		if !strings.Contains(md, s) {
			t.Errorf("cost.md lacks %q:\n%s", s, md)
		}
	}

	code, out, _ = w.afterEnd()
	wantOut := lines(
		"after-end aws: passed, 0 findings",
		"after-end azure: error, az storage blob list failed, code AuthorizationPermissionMismatch",
		"after-end gcp: pending, 0 findings, data-settling, check again after 24 h",
		"after-end: error, next close after 2026-12-18T06:30:00Z, close by 2026-12-22T22:41:07Z",
	)
	if code != 2 || out != wantOut {
		t.Errorf("after-end exit %d\n%s\nwant\n%s", code, out, wantOut)
	}

	t.Run("with an AWS finding", func(t *testing.T) {
		w := newWorld(t)
		w.azureBlobsFail()
		w.awsRow(`111122223333,2026-12-16T01:00:00.000Z,2026-12-16T02:00:00.000Z,Usage,0.01,USD,,,"{""session"":""s-20261215-01"",""site"":""aws1"",""tenant"":""platform""}"`)
		code, out, _ := w.afterEnd()
		if code != 1 || !strings.HasSuffix(out, "after-end: failed, next close after 2026-12-18T06:30:00Z, close by 2026-12-22T22:41:07Z\n") {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
}

// TestAfterEnd: the after-end check through the command, with each exit code.
func TestAfterEnd(t *testing.T) {
	finding := `111122223333,2026-12-16T01:00:00.000Z,2026-12-16T02:00:00.000Z,Usage,0.01,USD,,,"{""session"":""s-20261215-01"",""site"":""aws1"",""tenant"":""platform""}"`
	cases := []struct {
		name  string
		setup func(*world)
		exit  int
		out   string
	}{
		{"pending", nil, 3, lines(
			"after-end aws: passed, 0 findings",
			"after-end azure: pending, 0 findings, data-settling until 2026-12-20T00:00:00Z",
			"after-end gcp: pending, 0 findings, data-settling, check again after 24 h",
			"after-end: pending, next close after 2026-12-20T00:00:00Z, close by 2026-12-22T22:41:07Z")},
		{"an AWS finding", func(w *world) { w.awsRow(finding) }, 1, lines(
			"after-end aws: failed, 1 finding from 2026-12-16T01:00:00Z, sites aws1",
			"after-end azure: pending, 0 findings, data-settling until 2026-12-20T00:00:00Z",
			"after-end gcp: pending, 0 findings, data-settling, check again after 24 h",
			"after-end: failed, next close after 2026-12-20T00:00:00Z, close by 2026-12-22T22:41:07Z")},
		{"all measured", func(w *world) {
			w.now = at("2026-12-20T02:00:00Z")
			w.editJSON(azBlobList, func(v any) {
				v.([]any)[4].(map[string]any)["properties"].(map[string]any)["lastModified"] = "2026-12-20T01:00:00+00:00"
			})
			w.on(focusAsOf, func(a *clitest.Answer) { a.Stdout = `[{"as_of": "2026-12-17T03:00:00Z"}]` })
			a, _ := w.f.Answer(w.focusRows("2026-12-17T06:30:00Z")[0], w.focusRows("2026-12-17T06:30:00Z")[1:]...)
			c := w.focusRows("2026-12-20T02:00:00Z")
			w.f.On(a, c[0], c[1:]...)
		}, 0, lines(
			"after-end aws: passed, 0 findings",
			"after-end azure: passed, 0 findings",
			"after-end gcp: passed, 0 findings",
			"after-end: passed")},
		{"no ended_at", func(w *world) {
			data, _ := os.ReadFile(w.record)
			text := strings.Replace(string(data), "ended_at: \"2026-12-15T22:41:07Z\"\n", "", 1)
			if err := os.WriteFile(w.record, []byte(text), 0o644); err != nil {
				w.t.Fatal(err)
			}
		}, 3, lines(
			"after-end: no ended_at, end from expires_at 2026-12-16T02:00:00Z",
			"after-end aws: pending, 0 findings, data-settling until 2026-12-17T08:00:00Z",
			"after-end azure: pending, 0 findings, data-settling until 2026-12-21T00:00:00Z",
			"after-end gcp: pending, 0 findings, data-settling until 2026-12-17T08:00:00Z",
			"after-end: pending, next close after 2026-12-21T00:00:00Z, close by 2026-12-22T18:00:00Z")},
		{"no tag record", func(w *world) {
			if err := os.Remove(filepath.Join(filepath.Dir(w.record), "aws-tags.json")); err != nil {
				w.t.Fatal(err)
			}
		}, 3, lines(
			"after-end aws: pending, 0 findings, no-tag-record, check again after 24 h",
			"after-end azure: pending, 0 findings, data-settling until 2026-12-20T00:00:00Z",
			"after-end gcp: pending, 0 findings, data-settling, check again after 24 h",
			"after-end: pending, next close after 2026-12-20T00:00:00Z, close by 2026-12-22T22:41:07Z")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			if c.setup != nil {
				c.setup(w)
			}
			code, out, errOut := w.afterEnd()
			if code != c.exit || out != c.out || errOut != "" {
				t.Errorf("exit %d\n%s\nwant %d\n%s\nstderr %s", code, out, c.exit, c.out, errOut)
			}
		})
	}
}

// TestRecordWithoutClouds: a session at bm or mac sites only reads no provider.
func TestRecordWithoutClouds(t *testing.T) {
	w := newWorld(t)
	data, _ := os.ReadFile(w.record)
	text := strings.Replace(string(data), "clouds:\n  - aws\n  - azure\n  - gcp\n", "", 1)
	if err := os.WriteFile(w.record, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := w.report(); code != 0 || errOut != "" || len(w.f.Calls()) != 0 {
		t.Errorf("report exit %d, %s, %d calls", code, errOut, len(w.f.Calls()))
	}
	if code, out, _ := w.afterEnd(); code != 0 || out != "after-end: passed\n" {
		t.Errorf("after-end exit %d, %q", code, out)
	}
}

func TestActivateTagsCommand(t *testing.T) {
	w := newWorld(t)
	ce := clitest.NewCostExplorer(clitest.Inactive, "2026-11-20T00:00:00Z", "2026-12-17T06:30:00Z")
	ce.Install(w.f)
	code, out, errOut := w.run("activate-tags", "--repo", w.repo, "--record", w.record)
	want := lines("activate-tags aws: passed, 7 active, 0 inactive, 0 missing, 7 activated in this run",
		"activate-tags aws backfill: deferred until 2026-12-19T00:00:00Z, 2 Cost Explorer requests in this run")
	if code != 0 || out != want || errOut != "" {
		t.Errorf("exit %d\n%s\nwant\n%s\n%s", code, out, want, errOut)
	}
	if got, want := w.output("aws-tags.json"), golden(t, "aws-tags/four-active-three-inactive.json"); got != want {
		t.Errorf("aws-tags.json:\n%s", got)
	}
	ce.ResetRequests()
	code, out, _ = w.run("activate-tags", "--repo", w.repo, "--record", w.record)
	if code != 0 || ce.Requests() != 1 || !strings.HasPrefix(out, "activate-tags aws: passed, 7 active, 0 inactive, 0 missing\n") {
		t.Errorf("second run: exit %d, %d requests\n%s", code, ce.Requests(), out)
	}
}

func TestExportCheckCommand(t *testing.T) {
	w := newWorld(t)
	code, out, errOut := w.run("export-check", "--repo", w.repo)
	if code != 0 || out != "export-check gcp: passed, focus and standard have rows\n" || errOut != "" {
		t.Errorf("exit %d, %q, %q", code, out, errOut)
	}
	w.f.On(clitest.Answer{Stdout: "[]\n"}, "gcloud", "config", "get", "auth/impersonate_service_account", "--format=json", "--quiet")
	code, out, errOut = w.run("export-check", "--repo", w.repo)
	wantErr := "gcloud config get auth/impersonate_service_account answer: unset, not the cost-read service account"
	if code != 2 || out != "export-check gcp: error, "+wantErr+"\n" || errOut != "export-check gcp: "+wantErr+"\n" {
		t.Errorf("exit %d, %q, %q", code, out, errOut)
	}
}

func TestUsage(t *testing.T) {
	w := newWorld(t)
	for name, args := range map[string][]string{
		"nothing":                {},
		"an unknown subcommand":  {"close", "--repo", w.repo},
		"an unknown flag":        {"report", "--repo", w.repo, "--record", w.record, "--verbose"},
		"no --repo":              {"report", "--record", w.record},
		"no --record":            {"after-end", "--repo", w.repo},
		"no --record for tags":   {"activate-tags", "--repo", w.repo},
		"a repeated flag":        {"report", "--repo", w.repo, "--repo", w.repo, "--record", w.record},
		"a repeated gcp source":  {"report", "--repo", w.repo, "--record", w.record, "--gcp-source", "auto", "--gcp-source", "focus"},
		"an argument":            {"export-check", "--repo", w.repo, "extra"},
		"a bad gcp source":       {"report", "--repo", w.repo, "--record", w.record, "--gcp-source", "detailed"},
		"a gcp source for tags":  {"activate-tags", "--repo", w.repo, "--record", w.record, "--gcp-source", "auto"},
		"a record for the check": {"export-check", "--repo", w.repo, "--record", w.record},
		"an empty repo":          {"export-check", "--repo", ""},
	} {
		t.Run(name, func(t *testing.T) {
			code, out, errOut := w.run(args...)
			if code != 2 || out != "" || !strings.HasPrefix(errOut, "usage:\n") {
				t.Errorf("exit %d, %q, %q", code, out, errOut)
			}
			if len(w.f.Calls()) != 0 {
				t.Error("a CLI call after a usage error")
			}
		})
	}
}

func denylist(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(golden(t, "../denylist.txt"), "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

// TestPublicStreams: for every subcommand, on its success path and on each error path, stdout, stderr and any
// aws-tags.json written hold no entry of the deny list (plan 3.3, 3.17).
func TestPublicStreams(t *testing.T) {
	aws, azure, gcp := "report after-end activate-tags", "report after-end", "report after-end export-check"
	scenarios := []struct {
		name  string
		fails string // the subcommands that must exit 1 or 2
		setup func(*world, *clitest.CostExplorer)
	}{
		{"success", "", nil},
		{"an AWS identity mismatch", aws, func(w *world, _ *clitest.CostExplorer) {
			w.editJSON([]string{"aws", "sts", "get-caller-identity", "--output", "json", "--no-cli-pager"}, func(v any) {
				m := v.(map[string]any)
				m["Account"], m["UserId"] = "444455556666", "AROAOTHERFIXTURE0ID002:other-fixture-session"
				m["Arn"] = "arn:aws:sts::444455556666:assumed-role/pc-aws0-costread/other-fixture-session"
			})
		}},
		{"an Azure identity mismatch", azure, func(w *world, _ *clitest.CostExplorer) {
			w.editJSON([]string{"az", "account", "show", "--output", "json", "--only-show-errors"}, func(v any) {
				m := v.(map[string]any)
				m["id"], m["tenantId"] = "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d", "5d4c3b2a-1f0e-4d9c-8b7a-6f5e4d3c2b1a"
			})
		}},
		{"a Google identity mismatch", gcp, func(w *world, _ *clitest.CostExplorer) {
			w.f.On(clitest.Answer{Stdout: `"pc-gcp0-costread@fixture-other-proj02.iam.gserviceaccount.com"`},
				"gcloud", "config", "get", "auth/impersonate_service_account", "--format=json", "--quiet")
		}},
		{"a refused AWS configuration", azure, func(w *world, _ *clitest.CostExplorer) {
			w.editJSON([]string{"aws", "bcm-data-exports", "get-export", "--export-arn",
				"arn:aws:bcm-data-exports:us-east-1:111122223333:export/pc-aws0-fixture-focus-0f1x7ure", "--region", "us-east-1",
				"--output", "json", "--no-cli-pager"}, func(v any) {
				v.(map[string]any)["Export"].(map[string]any)["DestinationConfigurations"].(map[string]any)["S3Destination"].(map[string]any)["S3Prefix"] = "fixture-prefix/../pc-aws0-fixture-exports"
			})
		}},
		{"a refused Azure configuration", azure, func(w *world, _ *clitest.CostExplorer) {
			w.editJSON([]string{"az", "rest", "--method", "get", "--url",
				"https://management.azure.com/subscriptions/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0/providers/Microsoft.CostManagement/exports?api-version=2025-03-01",
				"--output", "json", "--only-show-errors"}, func(v any) {
				v.(map[string]any)["value"].([]any)[1].(map[string]any)["properties"].(map[string]any)["deliveryInfo"].(map[string]any)["destination"].(map[string]any)["container"] = "Fixture_Exports_pcaz0fixtureexports"
			})
		}},
		{"a refused Google dataset name", gcp, func(w *world, _ *clitest.CostExplorer) {
			w.editJSON(append(append([]string(nil), bq...), "ls", "--max_results=1000"), func(v any) {
				v.([]any)[0].(map[string]any)["datasetReference"].(map[string]any)["datasetId"] = "polycloud-persist-fx01"
			})
		}},
		{"failed calls whose stderr holds fixture IDs", "report after-end activate-tags export-check", func(w *world, ce *clitest.CostExplorer) {
			w.f.On(clitest.Answer{Exit: 254, Stderr: clitest.CLIError("AccessDenied", "GetObject")}, awsManifest[0], awsManifest[1:]...)
			w.f.On(clitest.Answer{Exit: 1, Stderr: "ERROR: (AuthorizationFailed) The client 'fixture.owner@example.com' with object id " +
				"'6c5b4a39-2817-4f6e-9d8c-7b6a59483726' does not have authorization over /subscriptions/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0\n"},
				"az", "storage", "account", "list", "--output", "json", "--only-show-errors")
			w.f.On(clitest.Answer{Exit: 1, Stderr: "ERROR: (gcloud.projects.list) PERMISSION_DENIED: pc-gcp0-costread@polycloud-persist-fx01.iam.gserviceaccount.com\n"},
				"gcloud", "projects", "list", "--filter=labels.project=polycloud AND labels.scope=persist AND lifecycleState=ACTIVE", "--format=json", "--quiet")
			ce.Fail[clitest.OpStart] = "AccessDenied"
		}},
		{"a failed bq call whose stderr holds fixture IDs", gcp, func(w *world, _ *clitest.CostExplorer) {
			w.set(clitest.Answer{Exit: 1, Stderr: "BigQuery error in ls operation: Not found: Dataset polycloud-persist-fx01:pc_gcp0_billing_fixture\n"},
				append(append([]string(nil), bq...), "ls", "--max_results=1000"))
		}},
		{"one provider's read failing", azure, func(w *world, _ *clitest.CostExplorer) { w.azureBlobsFail() }},
		{"an AWS data file in another bucket", azure, func(w *world, _ *clitest.CostExplorer) {
			path := w.fixture("manifest.json", `{"dataFiles": ["s3://pc-aws1-vm-fixture/fixture-prefix/pc-aws0-fixture-focus/data/BILLING_PERIOD=2026-12/pc-aws0-fixture-focus-00001.csv.gz"]}`)
			w.on(awsManifest, func(a *clitest.Answer) { a.File = path })
		}},
		{"an Azure data blob outside the root", azure, func(w *world, _ *clitest.CostExplorer) {
			m := []string{"az", "storage", "blob", "download", "--account-name", "pcaz0fixtureexports", "--container-name", "fixture-exports",
				"--name", "fixture-root/pc-az0-account-fx01/20261201-20261231/202612170600/0f1x7ure-run-0002/manifest.json",
				"--file", clitest.Tmp, "--auth-mode", "login", "--no-progress", "--output", "none", "--only-show-errors"}
			path := w.fixture("manifest.json", `{"exportConfig": {"exportName": "pc-az0-account-fx01", "type": "FocusCost"},
"runInfo": {"startDate": "2026-12-01T00:00:00"}, "blobs": [{"blobName": "pc-az0-fixture-rg/fixture-root/part_0_0001.csv.gz"}]}`)
			w.on(m, func(a *clitest.Answer) { a.File = path })
		}},
		{"an AWS amount holding an ID", azure, func(w *world, _ *clitest.CostExplorer) {
			w.awsRow(`111122223333,2026-12-15T18:00:00.000Z,2026-12-15T19:00:00.000Z,Usage,USD111122223333,USD,,,`)
		}},
		{"an Azure timestamp holding a name", azure, func(w *world, _ *clitest.CostExplorer) {
			d := []string{"az", "storage", "blob", "download", "--account-name", "pcaz0fixtureexports", "--container-name", "fixture-exports",
				"--name", "fixture-root/pc-az0-account-fx01/20261201-20261231/202612170600/0f1x7ure-run-0002/part_0_0001.csv.gz",
				"--file", clitest.Tmp, "--auth-mode", "login", "--no-progress", "--output", "none", "--only-show-errors"}
			path := w.fixture("focus.csv", "BilledCost,BillingCurrency,ChargeCategory,ChargePeriodStart,ChargePeriodEnd,Tags\n"+
				"0.80,USD,Usage,pcaz0fixtureexports,2026-12-16T00:00:00Z,\n")
			w.on(d, func(a *clitest.Answer) { a.File = path })
		}},
		{"a Google currency holding an ID", azure, func(w *world, _ *clitest.CostExplorer) {
			w.on(w.focusRows("2026-12-17T06:30:00Z"), func(a *clitest.Answer) {
				a.Stdout = strings.Replace(a.Stdout, `"currency": "USD"`, `"currency": "polycloud-persist-fx01"`, 1)
			})
		}},
		{"a malformed AWS Tags value holding a name", azure, func(w *world, _ *clitest.CostExplorer) {
			w.awsRow(`111122223333,2026-12-15T18:00:00.000Z,2026-12-15T19:00:00.000Z,Usage,0.01,USD,,,"{""Name"":""pc-aws1-vm-fixture"""`)
		}},
		{"update errors holding names", "activate-tags", func(w *world, ce *clitest.CostExplorer) {
			ce.Keys["site"] = clitest.Inactive
			ce.UpdateErrors = []map[string]string{{"TagKey": "pc-aws0-fixture-exports", "Code": "fixture-session", "Message": "111122223333"}}
		}},
		{"a failed count whose stderr holds fixture IDs", "export-check", func(w *world, _ *clitest.CostExplorer) {
			w.set(clitest.Answer{Exit: 1, Stderr: "BigQuery error in query operation: Access Denied: Table polycloud-persist-fx01:gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us\n"},
				append(append([]string(nil), bqQuery...), "SELECT CAST(COUNT(*) AS STRING) AS n FROM `polycloud-persist-fx01.gcp_billing_immutable_01A2B3_C4D5E6_F7A8B9_us.gcp_billing_export_focus_01A2B3_C4D5E6_F7A8B9`"))
		}},
	}
	deny := denylist(t)
	for _, s := range scenarios {
		for _, sub := range []string{"report", "after-end", "activate-tags", "export-check"} {
			t.Run(s.name+"/"+sub, func(t *testing.T) {
				w := newWorld(t)
				ce := clitest.NewCostExplorer(clitest.Active, "2026-12-15T00:00:00Z", "2026-12-17T06:30:00Z")
				ce.Install(w.f)
				if s.setup != nil {
					s.setup(w, ce)
				}
				args := []string{sub, "--repo", w.repo}
				if sub != "export-check" {
					args = append(args, "--record", w.record)
				}
				code, out, errOut := w.run(args...)
				failed := code == 1 || code == 2
				if want := strings.Contains(" "+s.fails+" ", " "+sub+" "); failed != want {
					t.Errorf("exit %d, want a failure: %v\n%s%s", code, want, out, errOut)
				}
				texts := map[string]string{"stdout": out, "stderr": errOut}
				if data, err := os.ReadFile(filepath.Join(filepath.Dir(w.record), "aws-tags.json")); err == nil {
					texts["aws-tags.json"] = string(data)
				}
				for what, text := range texts {
					for _, d := range deny {
						if strings.Contains(text, d) {
							t.Errorf("%s holds the deny-list entry %q:\n%s", what, d, text)
						}
					}
				}
			})
		}
	}
}

// set sets a call's answer.
func (w *world) set(a clitest.Answer, call []string) {
	w.f.On(a, call[0], call[1:]...)
}

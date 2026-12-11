// Package e2e tests a test build of the cleanup core with the fake adapters (docs/plans/cleanup-core.md 3.15).
package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
)

var (
	repo   string // the repository root
	module string // tools/cleanup/core under it
	bin    string // the test build of the core, and the fake adapters as cleanup-fakea and cleanup-fakeb
)

// TestMain builds, once per test binary, the core and the fake adapter twice, offline, with output only in a
// temporary directory.
func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "cleanup-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := 1
	if err := build(tmp); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	os.RemoveAll(tmp)
	os.Exit(code)
}

func build(tmp string) error {
	var err error
	if repo, err = reporoot.FromWorkingDirectory(); err != nil {
		return err
	}
	module = filepath.Join(repo, "tools", "cleanup", "core")
	bin = filepath.Join(tmp, "bin")
	for _, b := range [][2]string{{"cleanup", "./cmd/cleanup"}, {"cleanup-fakea", "./testdata/fakeadapter"},
		{"cleanup-fakeb", "./testdata/fakeadapter"}} {
		cmd := exec.Command("go", "build", "-trimpath", "-o", filepath.Join(bin, b[0]), b[1])
		cmd.Dir = module
		cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off", "GOFLAGS=-mod=readonly -buildvcs=false")
		if out, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("building %s: %v\n%s", b[0], err, out)
		}
	}
	return nil
}

// fakeState is the fake adapter's state file, as testdata/fakeadapter/main.go reads it.
type fakeState struct {
	Records       []json.RawMessage `json:"records"`
	Refuse        map[string]string `json:"refuse,omitempty"`
	Pending       []string          `json:"pending,omitempty"`
	Finishing     []string          `json:"finishing,omitempty"`
	Stuck         []string          `json:"stuck,omitempty"`
	SelfSteps     []string          `json:"self_steps,omitempty"`
	FailStep      string            `json:"fail_step,omitempty"`
	InventoryFail bool              `json:"inventory_fail,omitempty"`
	NoEnd         bool              `json:"no_end,omitempty"`
	BadLine       string            `json:"bad_line,omitempty"`
	Stderr        []string          `json:"stderr,omitempty"`
}

// env is one test's root, fake clouds and environment.
type env struct {
	t       *testing.T
	bin     string            // where the core and its adapters are
	root    string            // --root
	fake    string            // FAKE_CLEANUP_DIR
	tmp     string            // the core's TMPDIR
	outputs string            // GITHUB_OUTPUT
	vars    map[string]string // LAB_ACTIVE_CLOUDS, LAB_LAST_SESSION_AT and any other variable
	setup   *contracts.Setup  // the root's setup, for the cost policy's values
	now     time.Time
	gh      *fakeGitHub // the fake GitHub API, once github started it
}

// committed are the files each root copies from the repository.
var committed = []string{
	contracts.CostPolicyPath, contracts.SitesPath, contracts.TenantsPath, contracts.CleanupSchemaPath,
	contracts.RecordSchemaPath, contracts.RulesPath,
}

// awayFromMidnight waits, when the time is within a minute before 00:00 UTC or 10 seconds after it, until 10 seconds
// past it, so that a test's times and the core's fall on the same UTC day, which the first-of-day check and the
// session IDs of today depend on. It waits at most once in a test binary's run.
func awayFromMidnight() {
	now := time.Now().UTC()
	into := now.Sub(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC))
	switch {
	case into < 10*time.Second:
		time.Sleep(10*time.Second - into)
	case into > 24*time.Hour-time.Minute:
		time.Sleep(24*time.Hour + 10*time.Second - into)
	}
}

// newEnv makes a root with copies of the committed files the core reads and both fake clouds' contracts with the
// switch on, empty fake clouds, and an hourly clock: LAB_LAST_SESSION_AT an hour ago.
func newEnv(t *testing.T) *env {
	t.Helper()
	awayFromMidnight()
	e := &env{t: t, bin: bin, root: t.TempDir(), fake: t.TempDir(), tmp: t.TempDir(), now: time.Now().UTC()}
	for _, rel := range committed {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		e.write(rel, string(data))
	}
	e.outputs = filepath.Join(t.TempDir(), "outputs")
	if err := os.WriteFile(e.outputs, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	e.contract("fakea", "on", "")
	e.contract("fakeb", "on", "")
	setup, err := contracts.LoadSetup(e.root)
	if err != nil {
		t.Fatal(err)
	}
	e.setup = setup
	e.vars = map[string]string{
		"LAB_ACTIVE_CLOUDS":   "fakea,fakeb",
		"LAB_LAST_SESSION_AT": e.now.Add(-time.Hour).Format("2006-01-02T15:04:05Z"),
	}
	return e
}

func (e *env) write(rel, content string) {
	e.t.Helper()
	path := filepath.Join(e.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// contract writes contracts/cleanup-<cloud>.yaml from the fixture testdata/contracts/cleanup-<cloud>.yaml, with the
// switch on, off or absent, and extra appended (refusals, say). The clouds without a fixture of their own, which only
// the discovery tests list (fakec, fakex, fakey), get fakea's with their own provider.
func (e *env) contract(cloud, sw, extra string) {
	e.t.Helper()
	fixture := cloud
	if cloud != "fakea" && cloud != "fakeb" {
		fixture = "fakea"
	}
	data, err := os.ReadFile(filepath.Join(module, "testdata", "contracts", "cleanup-"+fixture+".yaml"))
	if err != nil {
		e.t.Fatal(err)
	}
	text := string(data)
	edit := func(old, new string) {
		if !strings.Contains(text, old) {
			e.t.Fatalf("cleanup-%s.yaml has no line %q to adjust", fixture, strings.TrimSpace(old))
		}
		text = strings.Replace(text, old, new, 1)
	}
	if fixture != cloud {
		edit("provider: "+fixture+"\n", "provider: "+cloud+"\n")
	}
	switch sw {
	case "off":
		edit("delete_enabled: true\n", "delete_enabled: false\n")
	case "absent":
		edit("delete_enabled: true\n", "")
	}
	e.write("contracts/cleanup-"+cloud+".yaml", text+extra)
}

// state writes a fake cloud's state.
func (e *env) state(cloud string, st fakeState) {
	e.t.Helper()
	data, err := json.Marshal(st)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.fake, cloud+".json"), data, 0o644); err != nil {
		e.t.Fatal(err)
	}
}

// result is what a run of the core left: its exit code, stdout, stderr, the fake clouds' call logs, environment
// records and states, the outputs file, and the requests the fake GitHub API received during the run.
type result struct {
	code           int
	stdout, stderr string
	calls          map[string][]string
	envs           map[string][]string
	states         map[string]fakeState
	outputs        string
	api            []ghRequest
}

// run runs the core with a controlled environment and no stdin.
func (e *env) run(args ...string) result { return e.runIn("", args...) }

// runIn runs the core with stdin.
func (e *env) runIn(stdin string, args ...string) result {
	e.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(e.bin, "cleanup"), args...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + e.tmp, "TMPDIR=" + e.tmp,
		"FAKE_CLEANUP_DIR=" + e.fake, "GITHUB_OUTPUT=" + e.outputs}
	for k, v := range e.vars {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	seen := len(e.gh.received())
	err := cmd.Run()
	r := result{stdout: stdout.String(), stderr: stderr.String(), calls: map[string][]string{},
		envs: map[string][]string{}, states: map[string]fakeState{}, api: e.gh.received()[seen:]}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		r.code = exit.ExitCode()
	default:
		e.t.Fatalf("running the core: %v", err)
	}
	entries, err := os.ReadDir(e.fake)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		data, err := os.ReadFile(filepath.Join(e.fake, name))
		if err != nil {
			e.t.Fatal(err)
		}
		cloud, ext := strings.TrimSuffix(name, filepath.Ext(name)), filepath.Ext(name)
		switch ext {
		case ".calls":
			r.calls[cloud] = splitLines(string(data))
		case ".env":
			r.envs[cloud] = splitLines(string(data))
		case ".json":
			var st fakeState
			if err := json.Unmarshal(data, &st); err != nil {
				e.t.Fatal(err)
			}
			r.states[cloud] = st
		}
	}
	out, err := os.ReadFile(e.outputs)
	if err != nil {
		e.t.Fatal(err)
	}
	r.outputs = string(out)
	if left, _ := os.ReadDir(e.tmp); len(left) > 0 {
		e.t.Errorf("the core left %d entries in its TMPDIR", len(left))
	}
	return r
}

// ghRun is a workflow run as the fake GitHub API answers it.
type ghRun struct {
	ID         int64   `json:"id"`
	CreatedAt  string  `json:"created_at"`
	Status     string  `json:"status"`
	Conclusion *string `json:"conclusion"`
	HeadBranch string  `json:"head_branch"`
}

// ghRequest is a request the fake GitHub API received: its path and query, and whether it carried Authorization.
type ghRequest struct {
	Path, Query string
	Auth        bool
}

// fakeGitHub is the fake GitHub API on 127.0.0.1 (3.15): it serves the two endpoints of 3.9, this run (ID 1000,
// created at the test's now, on main) and the workflow's runs, which hold this run and the runs the test adds; or
// it answers every request with a status and body the test sets. It records every request it receives.
type fakeGitHub struct {
	srv      *httptest.Server
	mu       sync.Mutex
	self     ghRun
	runs     []ghRun
	status   int
	body     string
	requests []ghRequest
}

const (
	ghRepository = "owner/polycloud"
	ghRunID      = 1000
)

// github starts the fake GitHub API and points the core at it with the four variables of 3.9.
func (e *env) github() *fakeGitHub {
	e.t.Helper()
	g := &fakeGitHub{self: ghRun{ID: ghRunID, CreatedAt: e.now.Format("2006-01-02T15:04:05Z"), Status: "in_progress",
		HeadBranch: "main"}}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serve))
	e.t.Cleanup(g.srv.Close)
	e.gh = g
	e.vars["GITHUB_TOKEN"] = "dummy-job-token"
	e.vars["GITHUB_REPOSITORY"] = ghRepository
	e.vars["GITHUB_RUN_ID"] = fmt.Sprint(ghRunID)
	e.vars["GITHUB_API_URL"] = g.srv.URL
	return g
}

func (g *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, ghRequest{Path: r.URL.Path, Query: r.URL.RawQuery, Auth: r.Header.Get("Authorization") != ""})
	if g.status != 0 {
		w.WriteHeader(g.status)
		fmt.Fprint(w, g.body)
		return
	}
	switch r.URL.Path {
	case "/repos/" + ghRepository + "/actions/runs/" + fmt.Sprint(ghRunID):
		json.NewEncoder(w).Encode(g.self)
	case "/repos/" + ghRepository + "/actions/workflows/cleanup.yml/runs":
		runs := append([]ghRun{g.self}, g.runs...)
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(runs), "workflow_runs": runs})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// run adds an earlier run of the workflow, created at, with its status and conclusion ("" for none yet).
func (g *fakeGitHub) run(at time.Time, status, conclusion string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	r := ghRun{ID: int64(len(g.runs) + 1), CreatedAt: at.UTC().Format("2006-01-02T15:04:05Z"), Status: status, HeadBranch: "main"}
	if conclusion != "" {
		r.Conclusion = &conclusion
	}
	g.runs = append(g.runs, r)
}

// failedRun adds an earlier run that ended failure, so it emailed.
func (g *fakeGitHub) failedRun(at time.Time) { g.run(at, "completed", "failure") }

// answer makes the fake answer every request with status and body.
func (g *fakeGitHub) answer(status int, body string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.status, g.body = status, body
}

// received returns the requests so far; none without a fake.
func (g *fakeGitHub) received() []ghRequest {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]ghRequest(nil), g.requests...)
}

func splitLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

// has reports whether stdout holds exactly this line.
func (r result) has(line string) bool {
	for _, l := range splitLines(r.stdout) {
		if l == line {
			return true
		}
	}
	return false
}

// last is stdout's last line, the result line.
func (r result) last() string {
	l := splitLines(r.stdout)
	if len(l) == 0 {
		return ""
	}
	return l[len(l)-1]
}

// onlyInventory reports whether every cloud's call log holds only `inventory <mode>` lines.
func (r result) onlyInventory(mode string) bool {
	for _, calls := range r.calls {
		for _, c := range calls {
			if c != "inventory "+mode {
				return false
			}
		}
	}
	return true
}

func (r result) String() string {
	return fmt.Sprintf("exit %d\nstdout:\n%sstderr:\n%scalls: %q", r.code, r.stdout, r.stderr, r.calls)
}

// hash is the report's hash of an ID, computed here independently of the core.
func hash(cloud, id string) string {
	sum := sha256.Sum256([]byte(cloud + "\n" + id))
	return "h:" + hex.EncodeToString(sum[:])[:12]
}

// rec is a record the fake adapter prints.
type rec struct {
	ID, Type, Region, Scope, Name string
	Created                       *time.Time
	Step                          int
	Deleting                      bool
	Marking                       map[string]any
	Attributes                    map[string]string
	Extra                         map[string]any // properties outside the schema, for invalid records
}

func (r rec) raw() json.RawMessage {
	m := map[string]any{"version": 1, "kind": "record", "id": r.ID, "type": r.Type, "region": r.Region,
		"scope": r.Scope, "name": r.Name, "step": r.Step, "marking": r.Marking}
	if r.Created != nil {
		m["created_at"] = r.Created.UTC().Format("2006-01-02T15:04:05Z")
	}
	if r.Deleting {
		m["deleting"] = true
	}
	if r.Attributes != nil {
		m["attributes"] = r.Attributes
	}
	for k, v := range r.Extra {
		m[k] = v
	}
	data, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return data
}

func records(rs ...rec) []json.RawMessage {
	out := make([]json.RawMessage, len(rs))
	for i, r := range rs {
		out[i] = r.raw()
	}
	return out
}

// The markings the tests use, on real site codes.
func tags(session, stack, expires string) map[string]any {
	return map[string]any{"source": "tags", "pairs": map[string]any{
		"project": "polycloud", "session": session, "site": "aws1", "tenant": "platform", "package": "fake-pkg",
		"stack": stack, "expires": expires}}
}

func none() map[string]any { return map[string]any{"source": "none"} }

func byName() map[string]any { return map[string]any{"source": "name"} }

// session is the tests' session ID, of today.
func (e *env) session() string { return "s-" + e.now.Format("20060102") + "-01" }

// expiry is a utc- expiry d from now.
func (e *env) expiry(d time.Duration) string { return "utc-" + e.now.Add(d).Format("20060102-1504") }

// period is the cost policy's idle period, and warning its warning hours.
func (e *env) period() time.Duration {
	return time.Duration(e.setup.Policy.IdlePeriodDays) * 24 * time.Hour
}

func (e *env) warning() time.Duration {
	return time.Duration(e.setup.Policy.IdleWarningHours) * time.Hour
}

// clockAt sets the idle clock to at, and returns the due time the core computes from it: the clock, to the second,
// plus the idle period in days.
func (e *env) clockAt(at time.Time) time.Time {
	ts := at.UTC().Format("2006-01-02T15:04:05Z")
	e.vars["LAB_LAST_SESSION_AT"] = ts
	parsed, err := time.Parse("2006-01-02T15:04:05Z", ts)
	if err != nil {
		e.t.Fatal(err)
	}
	return parsed.AddDate(0, 0, e.setup.Policy.IdlePeriodDays)
}

// wipeDue sets the idle clock an hour past the idle period: a wipe is due, and neither the warning, an overdue wipe
// nor a missing clock applies.
func (e *env) wipeDue() { e.clockAt(e.now.Add(-e.period() - time.Hour)) }

// grace is the cost policy's grace period.
func (e *env) grace() time.Duration {
	return time.Duration(e.setup.Policy.GracePeriodHours) * time.Hour
}

// ago is the time d before now.
func (e *env) ago(d time.Duration) *time.Time {
	t := e.now.Add(-d)
	return &t
}

// The record kinds of the tests' fixture (3.15): fake:vm and fake:disk are billable, fake:export to fake:identity sit
// at steps 2 to 7, fake:budget is name-marked, fake:role is listed by no rule, and fake:service-role is excluded.
func (e *env) expiredVM(id string) rec {
	return rec{ID: id, Type: "fake:vm", Region: "us-east-1", Scope: "session", Name: "pc-aws1-vm-01", Step: 1,
		Marking: tags(e.session(), "aws1-fake", e.expiry(-2*time.Hour))}
}

// liveVM is a lab-marked session record whose expiry hasn't come: kept hourly, deleted by the wipe without a missed
// teardown.
func (e *env) liveVM(id string) rec {
	r := e.expiredVM(id)
	r.Marking = tags(e.session(), "aws1-fake", e.expiry(2*time.Hour))
	return r
}

func (e *env) unmarkedDisk(id string) rec {
	return rec{ID: id, Type: "fake:disk", Region: "us-east-1", Scope: "session", Name: "disk", Step: 1,
		Created: e.ago(e.grace() + time.Hour), Marking: none()}
}

func persistent(id, typ string, step int) rec {
	return rec{ID: id, Type: typ, Region: "global", Scope: "persistent", Name: "pc-aws1-baseline-" + fmt.Sprint(step),
		Step: step, Marking: tags("persistent", "aws1-baseline", "idle")}
}

func budget(id string) rec {
	return rec{ID: id, Type: "fake:budget", Region: "global", Scope: "persistent", Name: "pc-aws0-account-gross", Step: 3,
		Marking: byName()}
}

// labFixture is a lab at every wipe step: a live session record at step 1, then persistent lab records at steps 2
// to 7 (the budget name-marked), and the self-removal steps. Nothing in it is class 3 or 4, so a wipe of it fails no
// run on its own.
func (e *env) labFixture(cloud string) fakeState {
	return fakeState{Records: records(
		e.liveVM(cloud+"-vm"),
		persistent(cloud+"-export", "fake:export", 2),
		budget(cloud+"-budget"),
		persistent(cloud+"-index", "fake:index", 4),
		persistent(cloud+"-user", "fake:user", 5),
		persistent(cloud+"-trust", "fake:trust", 6),
		persistent(cloud+"-identity", "fake:identity", 7),
	), SelfSteps: []string{"remove-trust", "remove-identity"}}
}

// identities is what a cloud holds once only the cleanup's own trust and identity are left, with its self-removal
// steps.
func identities(cloud string) fakeState {
	return fakeState{Records: records(persistent(cloud+"-trust", "fake:trust", 6),
		persistent(cloud+"-identity", "fake:identity", 7)), SelfSteps: []string{"remove-trust", "remove-identity"}}
}

// fixture is the default fixture of 3.15's no-deletion tests: expired session-marked records, unmarked billable
// session-scope records past the grace period, and persistent lab records at steps 2 to 7.
func (e *env) fixture(cloud string) fakeState {
	return fakeState{Records: records(
		e.expiredVM(cloud+"-vm"),
		e.unmarkedDisk(cloud+"-disk"),
		persistent(cloud+"-export", "fake:export", 2),
		budget(cloud+"-budget"),
		persistent(cloud+"-index", "fake:index", 4),
		persistent(cloud+"-user", "fake:user", 5),
		persistent(cloud+"-trust", "fake:trust", 6),
		persistent(cloud+"-identity", "fake:identity", 7),
	), SelfSteps: []string{"remove-trust", "remove-identity"}}
}

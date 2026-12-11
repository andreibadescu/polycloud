package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/clock"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
)

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

// The test's own setup files, so the cases don't depend on other packages' committed contracts.
var testFiles = map[string]string{
	contracts.CostPolicyPath: lines("version: 1", "idle:", "  period_days: 7", "  warning_hours: 24", "cleanup:",
		"  grace_period_hours: 3"),
	contracts.RulesPath: lines(
		"patterns:",
		`  tag_value: "^[a-z]([-a-z0-9]*[a-z0-9])?$"`,
		`  session_id: "^s-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-(0[1-9]|[1-9][0-9])$"`,
		`  expires: "^utc-20[0-9]{2}(0[1-9]|1[0-2])(0[1-9]|[12][0-9]|3[01])-([01][0-9]|2[0-3])[0-5][0-9]$"`,
		`  token: "^[a-z][a-z0-9]*(-[a-z0-9]+)*$"`,
		`  qualifier: "^(z[1-3]|0[1-9]|[1-9][0-9]|[a-z][a-z0-9]{0,9})$"`,
		`  index: "^(0[1-9]|[1-9][0-9])$"`,
		"tag_keys:", "  - project", "  - session", "  - site", "  - tenant", "  - package", "  - stack", "  - expires",
		`description_prefix: "polycloud: "`,
		"limits:", "  tag_value: 63"),
	contracts.SitesPath:   lines("version: 1", "sites:", "  aws1:", "    provider: aws", "    slot: 1"),
	contracts.TenantsPath: lines("version: 1", "tenants:", "  platform: Shared platform services"),
	"contracts/cleanup-fakea.yaml": lines("version: 1", "provider: fakea", "delete_enabled: true", "billable_types:",
		`  - "fake:vm"`, "refusals:", `  - type: "fake:vm"`, "    codes:", `      - "DefaultResource"`),
	"contracts/cleanup-fakeb.yaml": lines("version: 1", "provider: fakeb", "delete_enabled: true", "billable_types:",
		`  - "fake:vm"`),
}

// newSetup loads the test's setup files, with this package's two committed schemas, from a temporary root.
func newSetup(t *testing.T) *contracts.Setup {
	t.Helper()
	repo, err := reporoot.FromWorkingDirectory()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	files := map[string]string{}
	for rel, content := range testFiles {
		files[rel] = content
	}
	for _, rel := range []string{contracts.CleanupSchemaPath, contracts.RecordSchemaPath} {
		data, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		files[rel] = string(data)
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := contracts.LoadSetup(root)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// testClock is the injected clock; the in-memory adapter's calls advance it.
type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

// memAdapter is an in-memory adapter: each call returns a set answer and advances the clock by took. Its calls are
// logged in calls and, as `<cloud> <call>`, in events when set.
type memAdapter struct {
	clock     *testClock
	took      time.Duration
	inventory adapter.Inventory
	deletion  func([]adapter.Request) adapter.Deletion
	calls     []string
	cloud     string
	events    *[]string
}

func (m *memAdapter) log(call string) {
	m.calls = append(m.calls, call)
	if m.events != nil {
		*m.events = append(*m.events, m.cloud+" "+call)
	}
}

func (m *memAdapter) Inventory(_ context.Context, mode string) adapter.Inventory {
	m.log("inventory " + mode)
	m.clock.now = m.clock.now.Add(m.took)
	return m.inventory
}

func (m *memAdapter) Delete(_ context.Context, mode string, reqs []adapter.Request) adapter.Deletion {
	m.log("delete " + mode)
	m.clock.now = m.clock.now.Add(m.took)
	if m.deletion == nil {
		results := map[string]adapter.Result{}
		for _, r := range reqs {
			results[r.ID] = adapter.Result{ID: r.ID, Outcome: "deleted"}
		}
		return adapter.Deletion{Call: adapter.Call{Outcome: adapter.OK}, Results: results}
	}
	return m.deletion(reqs)
}

func (m *memAdapter) SelfRemove(context.Context) adapter.SelfRemoval {
	m.log("self-remove")
	m.clock.now = m.clock.now.Add(m.took)
	return adapter.SelfRemoval{Call: adapter.Call{Outcome: adapter.OK},
		Steps: []adapter.Step{{Name: "remove-trust", Outcome: "ok"}, {Name: "remove-identity", Outcome: "ok"}}}
}

type memAdapters map[string]*memAdapter

func (m memAdapters) Find(c string) (Adapter, bool) {
	a, ok := m[c]
	if !ok {
		return nil, false
	}
	return a, true
}

var start = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

// The idle clocks the tests use, with the tests' 7-day idle period and 24-hour warning: an hour ago, so the run is
// hourly; and the idle period and an hour ago, so a wipe is due and not overdue, and no daily condition holds.
var (
	recent  = clock.TS(start.Add(-time.Hour))
	wipeDue = clock.TS(start.AddDate(0, 0, -7).Add(-time.Hour))
)

// expired is a lab-marked session record whose expiry has passed.
func expired(id string) adapter.Record {
	return adapter.Record{ID: id, Type: "fake:vm", Region: "us-east-1", Scope: "session", Name: "pc-aws1-vm-01", Step: 1,
		Marking: marking.Input{Source: "tags", Pairs: map[string]string{
			"project": "polycloud", "session": "s-20261215-01", "site": "aws1", "tenant": "platform",
			"package": "fake-pkg", "stack": "aws1-fake", "expires": "utc-20261215-1000"}}}
}

// identity is a persistent lab record at a self-removal step, 6 or 7.
func identity(id string, step int) adapter.Record {
	return adapter.Record{ID: id, Type: "fake:identity", Region: "global", Scope: "persistent", Name: "pc-aws1-baseline-7",
		Step: step, Marking: marking.Input{Source: "tags", Pairs: map[string]string{
			"project": "polycloud", "session": "persistent", "site": "aws1", "tenant": "platform",
			"package": "fake-pkg", "stack": "aws1-baseline", "expires": "idle"}}}
}

// unmarked is an unmarked billable session record with no created_at.
func unmarked(id string) adapter.Record {
	return adapter.Record{ID: id, Type: "fake:vm", Region: "us-east-1", Scope: "session", Name: "x", Step: 1,
		Marking: marking.Input{Source: "none"}}
}

func okInventory(records ...adapter.Record) adapter.Inventory {
	return adapter.Inventory{Call: adapter.Call{Outcome: adapter.OK}, Records: records}
}

// outputs is a $GITHUB_OUTPUT that logs each write in events, or fails every write.
type outputs struct {
	events *[]string
	fail   bool
}

func (o outputs) Write(b []byte) (int, error) {
	if o.fail {
		return 0, errors.New("disk full")
	}
	*o.events = append(*o.events, "output "+string(b))
	return len(b), nil
}

func newEngine(t *testing.T, c *testClock, adapters memAdapters) (*Engine, *bytes.Buffer) {
	var out bytes.Buffer
	return &Engine{Setup: newSetup(t), Adapters: adapters, Now: c.Now, Out: &out, Limits: adapter.Defaults(),
		Deadline: c.now.Add(RunDeadline)}, &out
}

func hasLine(out, line string) bool {
	for _, l := range strings.Split(out, "\n") {
		if l == line {
			return true
		}
	}
	return false
}

// TestCallTimeoutReported: a call that ends in timeout is reported with its duration and fails the run for its
// cloud only; the next cloud is still inventoried and processed.
func TestCallTimeoutReported(t *testing.T) {
	limit := 10*time.Minute + 10*time.Second
	t.Run("inventory", func(t *testing.T) {
		c := &testClock{start}
		a := &memAdapter{clock: c, took: limit, inventory: adapter.Inventory{Call: adapter.Call{Outcome: adapter.Timeout, Reason: "timeout"}}}
		b := &memAdapter{clock: c, took: time.Second, inventory: okInventory(expired("b1"))}
		e, out := newEngine(t, c, memAdapters{"fakea": a, "fakeb": b})
		code := e.Run(context.Background(), RunOptions{Clouds: []string{"fakea", "fakeb"}, Clock: recent})
		for _, want := range []string{
			"call inventory hourly timeout 610.0s",
			"inventory failed: timeout",
			"call inventory hourly ok 1.0s",
			"call delete hourly step 1 ok 1.0s",
			"cleanup: result failure: inventory failed fakea; teardown missed fakeb",
		} {
			if !hasLine(out.String(), want) {
				t.Errorf("no line %q in\n%s", want, out)
			}
		}
		if code != 1 || len(a.calls) != 1 || strings.Join(b.calls, ",") != "inventory hourly,delete hourly" {
			t.Errorf("exit %d, calls %q and %q", code, a.calls, b.calls)
		}
	})
	t.Run("delete", func(t *testing.T) {
		c := &testClock{start}
		a := &memAdapter{clock: c, took: limit, inventory: okInventory(expired("a1"), unmarked("a2")),
			deletion: func(reqs []adapter.Request) adapter.Deletion {
				return adapter.Deletion{Call: adapter.Call{Outcome: adapter.Timeout, Reason: "timeout"},
					Results: map[string]adapter.Result{"a1": {ID: "a1", Outcome: "deleted"}}}
			}}
		b := &memAdapter{clock: c, took: time.Second, inventory: okInventory()}
		e, out := newEngine(t, c, memAdapters{"fakea": a, "fakeb": b})
		code := e.Run(context.Background(), RunOptions{Clouds: []string{"fakea", "fakeb"}, Clock: recent})
		for _, want := range []string{
			"call delete hourly step 1 timeout 610.0s",
			"delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires utc-20261215-1000 deleted",
			"call inventory hourly ok 1.0s",
			"cleanup: result failure: teardown missed fakea; deletion failed fakea",
		} {
			if !hasLine(out.String(), want) {
				t.Errorf("no line %q in\n%s", want, out)
			}
		}
		if !strings.Contains(out.String(), " adapter stopped\n") || code != 1 || len(b.calls) != 1 {
			t.Errorf("exit %d, fakeb calls %q, report\n%s", code, b.calls, out)
		}
	})
}

// TestHourlyRefusals: an error on an unmarked record with a code the contract lists for its type is a listed
// refusal, the record kept as refused; the same code on a lab-marked record, or another code, is a failed deletion.
func TestHourlyRefusals(t *testing.T) {
	c := &testClock{start}
	a := &memAdapter{clock: c, inventory: okInventory(expired("lab"), unmarked("listed"), unmarked("other")),
		deletion: func(reqs []adapter.Request) adapter.Deletion {
			return adapter.Deletion{Call: adapter.Call{Outcome: adapter.OK}, Results: map[string]adapter.Result{
				"lab":    {ID: "lab", Outcome: "error", Code: "DefaultResource"},
				"listed": {ID: "listed", Outcome: "error", Code: "DefaultResource"},
				"other":  {ID: "other", Outcome: "error", Code: "AccessDenied"},
			}}
		}}
	e, out := newEngine(t, c, memAdapters{"fakea": a})
	code := e.Run(context.Background(), RunOptions{Clouds: []string{"fakea"}, Clock: recent})
	if code != 1 || !hasLine(out.String(), "cleanup: result failure: deletion failed fakea; listed refusal fakea") ||
		strings.Count(out.String(), "kept refused DefaultResource fake:vm us-east-1 h:") != 1 {
		t.Errorf("exit %d, report\n%s", code, out)
	}
}

// TestDryRunAndFailTest: a dry run deletes nothing and prints what it would delete; --fail-test is a dry run that
// always fails.
func TestDryRunAndFailTest(t *testing.T) {
	for _, o := range []RunOptions{{DryRun: true}, {FailTest: true}} {
		c := &testClock{start}
		a := &memAdapter{clock: c, inventory: okInventory(expired("a1"))}
		e, out := newEngine(t, c, memAdapters{"fakea": a})
		o.Clouds, o.Clock = []string{"fakea"}, recent
		code := e.Run(context.Background(), o)
		want, result := 0, "cleanup: result success"
		if o.FailTest {
			want, result = 1, "cleanup: result failure: failure test"
		}
		if code != want || len(a.calls) != 1 || !hasLine(out.String(), result) ||
			!hasLine(out.String(), "cloud fakea: mode hourly, deletion on, dry run") ||
			!hasLine(out.String(), "would delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires utc-20261215-1000") {
			t.Errorf("%+v: exit %d, calls %q, report\n%s", o, code, a.calls, out)
		}
	}
}

// emptyClouds are two clouds that hold only their self-removal steps, so a wipe finds both empty; each call takes a
// minute of the injected clock, and the shared events log every call and output write in order.
func emptyClouds(c *testClock, events *[]string) memAdapters {
	m := memAdapters{}
	for _, cloud := range []string{"fakea", "fakeb"} {
		m[cloud] = &memAdapter{clock: c, took: time.Minute, cloud: cloud, events: events,
			inventory: okInventory(identity(cloud+"-trust", 6), identity(cloud+"-identity", 7))}
	}
	return m
}

// TestRunDeadline: no call starts whose limit would end after the run deadline, and self-removal starts only with
// every listed cloud's self-remove limit left before it (3.3, 3.11; D2, D11).
func TestRunDeadline(t *testing.T) {
	both := []string{"fakea", "fakeb"}
	t.Run("call_not_started", func(t *testing.T) {
		c := &testClock{start}
		a := &memAdapter{clock: c, took: 9 * time.Minute, inventory: okInventory()}
		b := &memAdapter{clock: c, took: time.Minute, inventory: okInventory()}
		e, out := newEngine(t, c, memAdapters{"fakea": a, "fakeb": b})
		e.Deadline = start.Add(15 * time.Minute)
		var events []string
		e.Outputs = outputs{events: &events}
		code := e.Run(context.Background(), RunOptions{Clouds: both, Clock: wipeDue})
		for _, want := range []string{
			"call inventory full ok 540.0s",
			"empty",
			"call inventory full skipped: deadline 0.0s",
			"cleanup: result failure: deadline reached",
		} {
			if !hasLine(out.String(), want) {
				t.Errorf("no line %q in\n%s", want, out)
			}
		}
		if code != 1 || len(a.calls) != 1 || len(b.calls) != 0 || len(events) != 0 ||
			strings.Contains(out.String(), "self-removal") {
			t.Errorf("exit %d, calls %q and %q, outputs %q, report\n%s", code, a.calls, b.calls, events, out)
		}
	})
	t.Run("self_removal_fits", func(t *testing.T) {
		c := &testClock{start}
		var events []string
		e, out := newEngine(t, c, emptyClouds(c, &events))
		// Two inventories take two minutes; then exactly two self-remove limits are left.
		e.Deadline = start.Add(2*time.Minute + 2*(5*time.Minute+10*time.Second))
		e.Outputs = outputs{events: &events}
		code := e.Run(context.Background(), RunOptions{Clouds: both, Clock: wipeDue})
		want := []string{"fakea inventory full", "fakeb inventory full", "output self_removal=true\n",
			"fakea self-remove", "fakeb self-remove"}
		if code != 0 || strings.Join(events, ",") != strings.Join(want, ",") ||
			!hasLine(out.String(), "self-removal started: self_removal=true written") ||
			!hasLine(out.String(), "self-removal step remove-identity ok") ||
			!hasLine(out.String(), "cleanup: result success") {
			t.Errorf("exit %d, events %q, report\n%s", code, events, out)
		}
	})
	t.Run("self_removal_postponed", func(t *testing.T) {
		c := &testClock{start}
		var events []string
		e, out := newEngine(t, c, emptyClouds(c, &events))
		e.Deadline = start.Add(2*time.Minute + 2*(5*time.Minute+10*time.Second) - time.Second)
		e.Outputs = outputs{events: &events}
		code := e.Run(context.Background(), RunOptions{Clouds: both, Clock: wipeDue})
		if code != 1 || strings.Join(events, ",") != "fakea inventory full,fakeb inventory full" ||
			!hasLine(out.String(), "self-removal postponed: deadline") ||
			!hasLine(out.String(), "cleanup: result failure: deadline reached") {
			t.Errorf("exit %d, events %q, report\n%s", code, events, out)
		}
	})
}

// TestSelfRemovalOutputWriteFails: when self_removal=true can't be written, no self-remove is called and every
// listed cloud's self-removal fails (3.11, row 8; D11).
func TestSelfRemovalOutputWriteFails(t *testing.T) {
	c := &testClock{start}
	var events []string
	e, out := newEngine(t, c, emptyClouds(c, &events))
	e.Outputs = outputs{fail: true}
	code := e.Run(context.Background(), RunOptions{Clouds: []string{"fakea", "fakeb"}, Clock: wipeDue})
	if code != 1 || strings.Join(events, ",") != "fakea inventory full,fakeb inventory full" ||
		!hasLine(out.String(), "self-removal not started: self_removal=true could not be written") ||
		!hasLine(out.String(), "cleanup: result failure: self-removal failed fakea; self-removal failed fakeb") {
		t.Errorf("exit %d, events %q, report\n%s", code, events, out)
	}
	e.Outputs = nil
	events = nil
	if code = e.Run(context.Background(), RunOptions{Clouds: []string{"fakea", "fakeb"}, Clock: wipeDue}); code != 1 ||
		strings.Contains(strings.Join(events, ","), "self-remove") {
		t.Errorf("without GITHUB_OUTPUT: exit %d, events %q", code, events)
	}
}

// TestCheckInventory: valid input passes with a summary; problems are listed by line, in fixed text and the
// profile's error strings, never with the input's values or keys.
func TestCheckInventory(t *testing.T) {
	e, out := newEngine(t, &testClock{start}, memAdapters{})
	valid := lines(
		`{"version":1,"kind":"record","id":"a","type":"fake:vm","region":"global","scope":"session","name":"n","step":1,"marking":{"source":"none"}}`,
		`{"version":1,"kind":"end","count":1}`)
	if code := e.CheckInventory(strings.NewReader(valid)); code != 0 || out.String() != "inventory valid: 1 records, 0 lab-marked\n" {
		t.Errorf("exit %d, output %q", code, out)
	}
	out.Reset()
	invalid := lines(
		`{"version":1,"kind":"record","id":"zq-leak","type":"fake vm","region":"global","scope":"session","name":"zq-leak","step":1,"marking":{"source":"tags","pairs":{"zq leak":"203.0.113.7"}}}`,
		`zq-leak 203.0.113.7`,
		`{"version":1,"kind":"end","count":0}`,
		`{"version":1,"kind":"end","count":0}`)
	want := lines(
		"line 1: /marking/pairs/* propertyNames",
		"line 1: /type pattern",
		"line 2: not JSON",
		"line 4: line after end",
		"inventory invalid: 4 problems")
	if code := e.CheckInventory(strings.NewReader(invalid)); code != 1 || out.String() != want {
		t.Errorf("exit %d, output\n%s\nwant\n%s", code, out, want)
	}
	if strings.Contains(out.String(), "zq") || strings.Contains(out.String(), "203.0.113") {
		t.Errorf("a value reached the output:\n%s", out)
	}
}

package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/reporoot"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/schema"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := reporoot.FromWorkingDirectory()
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// recordSchema loads this package's own committed message schema.
func recordSchema(t *testing.T) *schema.Schema {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "contracts", "inventory-record.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	v, err := schema.DecodeJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	s := schema.New(v)
	if errs := s.ProfileErrors(); len(errs) > 0 {
		t.Fatal(errs)
	}
	return s
}

// buildFake builds the fake adapter into dir as the harness does (docs/plans/cleanup-core.md 3.15), offline, and
// returns its path.
func buildFake(t *testing.T, dir string) string {
	t.Helper()
	out := filepath.Join(dir, "fakeadapter")
	cmd := exec.Command("go", "build", "-trimpath", "-o", out, "./testdata/fakeadapter")
	cmd.Dir = filepath.Join(repoRoot(t), "tools", "cleanup", "core")
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off", "GOFLAGS=-mod=readonly -buildvcs=false")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the fake adapter: %v\n%s", err, msg)
	}
	return out
}

// fakeState is the part of the fake adapter's state these tests set.
type fakeState struct {
	Records    []json.RawMessage `json:"records"`
	SelfSteps  []string          `json:"self_steps,omitempty"`
	FailStep   string            `json:"fail_step,omitempty"`
	Refuse     map[string]string `json:"refuse,omitempty"`
	Pending    []string          `json:"pending,omitempty"`
	NoEnd      bool              `json:"no_end,omitempty"`
	BadLine    string            `json:"bad_line,omitempty"`
	Stderr     []string          `json:"stderr,omitempty"`
	Fail       bool              `json:"inventory_fail,omitempty"`
	Hang       map[string]string `json:"hang,omitempty"`
	LeaveChild string            `json:"leave_child,omitempty"`
	BigLine    string            `json:"big_line,omitempty"`
	Flood      string            `json:"flood,omitempty"`
}

func record(id string) json.RawMessage {
	return json.RawMessage(`{"version":1,"kind":"record","id":"` + id + `","type":"fake:vm","region":"global",` +
		`"scope":"session","name":"pc-aws1-vm-01","step":1,"marking":{"source":"none"}}`)
}

// fakeCloud copies the fake adapter to dir/cleanup-<cloud>, writes its state, and kills any hold copy it leaves
// when the test ends.
func fakeCloud(t *testing.T, fake, dir, cloud string, st fakeState, opts Options, sc *schema.Schema) *Process {
	t.Helper()
	data, err := os.ReadFile(fake)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "cleanup-"+cloud)
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	state, _ := json.Marshal(st)
	if err := os.WriteFile(filepath.Join(dir, cloud+".json"), state, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pid, err := os.ReadFile(filepath.Join(dir, cloud+".hold"))
		if err != nil {
			return
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(pid)))
		if err != nil || n <= 0 {
			return
		}
		// Only a hold copy that still runs: the PID of one that has gone may belong to another process by now.
		if cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", n)); err == nil && bytes.Contains(cmdline, []byte("hold")) {
			syscall.Kill(n, syscall.SIGKILL)
		}
	})
	return &Process{Path: path, Root: dir, Schema: sc, Opts: opts}
}

func shortOpts(timeout, waitDelay time.Duration) Options {
	o := Defaults()
	o.InventoryTimeout, o.DeleteTimeout, o.SelfRemoveTimeout, o.WaitDelay = timeout, timeout, timeout, waitDelay
	return o
}

// TestCallTimeout runs the built fake adapter in its hangs and floods: every call returns within its limit, the
// group kill and WaitDelay bound helper processes, and an early stop never waits for the adapter (3.4).
func TestCallTimeout(t *testing.T) {
	dir := t.TempDir()
	fake := buildFake(t, dir)
	t.Setenv("FAKE_CLEANUP_DIR", dir)
	sc := recordSchema(t)
	const timeout = 2 * time.Second
	reqs := func(n, size int) []Request {
		out := make([]Request, n)
		for i := range out {
			out[i] = Request{ID: fmt.Sprintf("id-%d-%s", i, strings.Repeat("x", size)), Type: "fake:vm", Region: "global", Step: 1}
		}
		return out
	}
	within := func(t *testing.T, start time.Time, max time.Duration) {
		t.Helper()
		if d := time.Since(start); d > max {
			t.Errorf("the call took %v, over %v", d, max)
		}
	}
	inventoryCases := []struct {
		name      string
		st        fakeState
		opts      Options
		max       time.Duration
		outcome   string
		reasonHas string
	}{
		{"inventory_hang_self", fakeState{Records: []json.RawMessage{record("a"), record("b")}, Hang: map[string]string{"inventory": "self"}},
			shortOpts(timeout, 30*time.Second), timeout + 2*time.Second, Timeout, "timeout"},
		{"inventory_hang_child", fakeState{Records: []json.RawMessage{record("a"), record("b")}, Hang: map[string]string{"inventory": "child"}},
			shortOpts(timeout, 30*time.Second), timeout + 2*time.Second, Timeout, "timeout"},
		{"inventory_hang_detached", fakeState{Records: []json.RawMessage{record("a"), record("b")}, Hang: map[string]string{"inventory": "detached"}},
			shortOpts(timeout, time.Second), timeout + 3*time.Second, Timeout, "timeout"},
		{"exit_leaving_child", fakeState{Records: []json.RawMessage{record("a")}, LeaveChild: "inventory"},
			shortOpts(timeout, time.Second), 3 * time.Second, Failed, "output left open"},
		{"line_over_limit", fakeState{BigLine: "inventory"},
			shortOpts(10*time.Second, time.Second), 3 * time.Second, Failed, "line over the limit"},
		{"output_over_limit", fakeState{Flood: "inventory"},
			func() Options { o := shortOpts(10*time.Second, time.Second); o.MaxOutput = 256 << 10; return o }(),
			3 * time.Second, Failed, "output over the limit"},
		{"protocol_error_then_flood", fakeState{BadLine: "not a message", Flood: "inventory"},
			shortOpts(10*time.Second, time.Second), 3 * time.Second, Failed, "line 1: not JSON"},
	}
	for _, tc := range inventoryCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := fakeCloud(t, fake, dir, strings.ReplaceAll(tc.name, "_", ""), tc.st, tc.opts, sc)
			start := time.Now()
			inv := p.Inventory(context.Background(), "hourly")
			within(t, start, tc.max)
			if inv.Outcome != tc.outcome || !strings.Contains(inv.Reason, tc.reasonHas) {
				t.Errorf("outcome %q, reason %q; want %q with %q", inv.Outcome, inv.Reason, tc.outcome, tc.reasonHas)
			}
			if inv.Records != nil {
				t.Errorf("the inventory wasn't discarded: %d records", len(inv.Records))
			}
		})
	}
	deleteCases := []struct {
		name    string
		st      fakeState
		reqs    []Request
		results int
	}{
		{"delete_hang_after_first_result", fakeState{Hang: map[string]string{"delete": "self"}}, reqs(3, 0), 1},
		{"delete_detached_not_reading", fakeState{Hang: map[string]string{"delete": "detached_unread"}}, reqs(1000, 100), 0},
	}
	for _, tc := range deleteCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := fakeCloud(t, fake, dir, strings.ReplaceAll(tc.name, "_", ""), tc.st, shortOpts(timeout, time.Second), sc)
			start := time.Now()
			del := p.Delete(context.Background(), "hourly", tc.reqs)
			within(t, start, timeout+3*time.Second)
			if del.Outcome != Timeout {
				t.Errorf("outcome %q (%s), want timeout", del.Outcome, del.Reason)
			}
			if len(del.Results) != tc.results {
				t.Errorf("%d results kept, want %d", len(del.Results), tc.results)
			}
			if tc.results == 1 {
				if r, ok := del.Results[tc.reqs[0].ID]; !ok || r.Outcome != "deleted" {
					t.Errorf("the first result wasn't kept: %+v", del.Results)
				}
			}
		})
	}
	t.Run("inventory_partial_line_at_timeout", func(t *testing.T) {
		t.Parallel()
		// A shell-script adapter, so the fake adapter's switches stay as 3.15 lists them: it prints the start of a
		// line and hangs, and the kill at the timeout leaves that line cut short.
		path := filepath.Join(t.TempDir(), "cleanup-partial")
		script := "#!/bin/sh\nprintf '{\"version\":1'\nsleep 30\n"
		if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		p := &Process{Path: path, Root: dir, Schema: sc, Opts: shortOpts(timeout, time.Second)}
		start := time.Now()
		inv := p.Inventory(context.Background(), "hourly")
		within(t, start, timeout+3*time.Second)
		if inv.Outcome != Timeout || inv.Reason != "timeout" || inv.Records != nil {
			t.Errorf("outcome %q, reason %q, %d records; want timeout", inv.Outcome, inv.Reason, len(inv.Records))
		}
	})
	t.Run("self_remove_hang_child", func(t *testing.T) {
		t.Parallel()
		st := fakeState{SelfSteps: []string{"remove-trust", "remove-identity"}, Hang: map[string]string{"self-remove": "child"}}
		p := fakeCloud(t, fake, dir, "selfremovehangchild", st, shortOpts(timeout, time.Second), sc)
		start := time.Now()
		sr := p.SelfRemove(context.Background())
		within(t, start, timeout+3*time.Second)
		if sr.Outcome != Timeout {
			t.Errorf("outcome %q (%s), want timeout", sr.Outcome, sr.Reason)
		}
	})
}

// TestCalls runs the built fake adapter through complete calls and the failures that aren't hangs.
func TestCalls(t *testing.T) {
	dir := t.TempDir()
	fake := buildFake(t, dir)
	t.Setenv("FAKE_CLEANUP_DIR", dir)
	t.Setenv("GITHUB_TOKEN", "dummy")
	sc := recordSchema(t)
	opts := shortOpts(30*time.Second, time.Second)
	ctx := context.Background()

	t.Run("inventory_ok", func(t *testing.T) {
		p := fakeCloud(t, fake, dir, "invok", fakeState{Records: []json.RawMessage{record("a"), record("b")},
			Stderr: []string{"one", "two"}}, opts, sc)
		inv := p.Inventory(ctx, "full")
		if inv.Outcome != OK || len(inv.Records) != 2 || inv.Records[1].ID != "b" || inv.StderrLines != 2 {
			t.Fatalf("%+v", inv)
		}
		r := inv.Records[0]
		if r.Type != "fake:vm" || r.Region != "global" || r.Scope != "session" || r.Step != 1 || r.Marking.Source != "none" ||
			r.HasCreated || r.Line != 1 {
			t.Errorf("record %+v", r)
		}
		calls, _ := os.ReadFile(filepath.Join(dir, "invok.calls"))
		if string(calls) != "inventory full\n" {
			t.Errorf("calls %q", calls)
		}
		env, _ := os.ReadFile(filepath.Join(dir, "invok.env"))
		if strings.Contains(string(env), "GITHUB_TOKEN") {
			t.Errorf("GITHUB_TOKEN reached the adapter: %q", env)
		}
	})
	for _, tc := range []struct {
		name, reason string
		st           fakeState
	}{
		{"inventory_exit_status", "exit status", fakeState{Fail: true}},
		{"inventory_no_end", "line 2: no end", fakeState{Records: []json.RawMessage{record("a")}, NoEnd: true}},
		{"inventory_schema_error", "line 1: (root) required step", fakeState{Records: []json.RawMessage{
			json.RawMessage(`{"version":1,"kind":"record","id":"x","type":"fake:vm","region":"global","scope":"session","name":"n","marking":{"source":"none"}}`)}}},
		{"inventory_id_repeats", "line 2: id repeats line 1", fakeState{Records: []json.RawMessage{record("a"), record("a")}}},
		{"inventory_wrong_kind", "line 1: kind result in an inventory", fakeState{Records: []json.RawMessage{
			json.RawMessage(`{"version":1,"kind":"result","id":"x","outcome":"deleted"}`)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := fakeCloud(t, fake, dir, strings.ReplaceAll(tc.name, "_", ""), tc.st, opts, sc)
			inv := p.Inventory(ctx, "hourly")
			if inv.Outcome != Failed || inv.Reason != tc.reason || inv.Records != nil {
				t.Errorf("outcome %q, reason %q, %d records; want failed, %q", inv.Outcome, inv.Reason, len(inv.Records), tc.reason)
			}
		})
	}
	t.Run("delete_outcomes", func(t *testing.T) {
		st := fakeState{Records: []json.RawMessage{record("a"), record("b"), record("c")},
			Refuse: map[string]string{"b": "AccessDenied"}, Pending: []string{"c"}}
		p := fakeCloud(t, fake, dir, "deleteoutcomes", st, opts, sc)
		reqs := []Request{{"a", "fake:vm", "global", 1}, {"b", "fake:vm", "global", 1}, {"c", "fake:vm", "global", 1}}
		del := p.Delete(ctx, "hourly", reqs)
		want := map[string]Result{"a": {"a", "deleted", ""}, "b": {"b", "error", "AccessDenied"}, "c": {"c", "pending", ""}}
		if del.Outcome != OK || !reflect.DeepEqual(del.Results, want) {
			t.Errorf("%+v", del)
		}
		calls, _ := os.ReadFile(filepath.Join(dir, "deleteoutcomes.calls"))
		if string(calls) != "delete hourly 1 a\ndelete hourly 1 b\ndelete hourly 1 c\n" {
			t.Errorf("calls %q", calls)
		}
	})
	t.Run("self_remove_step_fails", func(t *testing.T) {
		st := fakeState{SelfSteps: []string{"remove-trust", "remove-identity"}, FailStep: "remove-identity"}
		p := fakeCloud(t, fake, dir, "selfremovefails", st, opts, sc)
		sr := p.SelfRemove(ctx)
		want := []Step{{"remove-trust", "ok", ""}, {"remove-identity", "error", "FakeFailure"}}
		if sr.Outcome != Failed || sr.Reason != "exit status" || !reflect.DeepEqual(sr.Steps, want) {
			t.Errorf("%+v", sr)
		}
	})
}

func TestReduce(t *testing.T) {
	for in, want := range map[string]string{
		"(root) required step":                             "(root) required step",
		"(root) not id":                                    "(root) not id",
		"/type pattern":                                    "/type pattern",
		"/marking required pairs":                          "/marking required pairs",
		"/marking/pairs/owner maxLength":                   "/marking/pairs/* maxLength",
		"/marking/pairs/Bad Key 203.0.113.9 propertyNames": "/marking/pairs/* propertyNames",
		"/attributes/email type":                           "/attributes/* type",
		"/secret 203.0.113.9 additionalProperties":         "/* additionalProperties",
		"/x required id additionalProperties":              "/* additionalProperties",
		"/marking/x additionalProperties":                  "/marking/* additionalProperties",
		"something else entirely":                          "schema error",
		"(root) required secret-key":                       "schema error",
		"":                                                 "schema error",
	} {
		if got := Reduce(in); got != want {
			t.Errorf("Reduce(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestInventoryParser(t *testing.T) {
	sc := recordSchema(t)
	feed := func(lines ...string) []string {
		p := NewInventoryParser(sc)
		var out []string
		for i, l := range lines {
			for _, pr := range p.Line(i+1, []byte(l)) {
				out = append(out, pr.String())
			}
		}
		for _, pr := range p.EOF(len(lines) + 1) {
			out = append(out, pr.String())
		}
		return out
	}
	end := func(n int) string { return fmt.Sprintf(`{"version":1,"kind":"end","count":%d}`, n) }
	rec := func(id string) string { return string(record(id)) }
	for name, tc := range map[string]struct {
		lines []string
		want  []string
	}{
		"valid":         {[]string{rec("a"), rec("b"), end(2)}, nil},
		"empty":         {[]string{end(0)}, nil},
		"no_end":        {[]string{rec("a")}, []string{"line 2: no end"}},
		"nothing":       {nil, []string{"line 1: no end"}},
		"count_differs": {[]string{rec("a"), end(2)}, []string{"line 2: end count differs from the records read"}},
		"after_end":     {[]string{end(0), rec("a")}, []string{"line 2: line after end"}},
		"id_repeats":    {[]string{rec("a"), rec("a"), end(1)}, []string{"line 2: id repeats line 1"}},
		"not_json":      {[]string{"{", end(0)}, []string{"line 1: not JSON"}},
		"two_values":    {[]string{rec("a") + " {}", end(0)}, []string{"line 1: not JSON"}},
		"wrong_kind":    {[]string{`{"version":1,"kind":"step","name":"x","outcome":"ok"}`, end(0)}, []string{"line 1: kind step in an inventory"}},
		"unknown_key": {[]string{strings.Replace(rec("a"), `"version":1`, `"version":1,"zz 203.0.113.9":"v"`, 1), end(0)},
			[]string{"line 1: /* additionalProperties"}},
		"pair_key": {[]string{strings.Replace(rec("a"), `{"source":"none"}`, `{"source":"tags","pairs":{"Owner Mail":"x@example.invalid"}}`, 1), end(0)},
			[]string{"line 1: /marking/pairs/* propertyNames"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := feed(tc.lines...); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestScan(t *testing.T) {
	read := func(in string, maxLine int, maxOutput int64) ([]string, int, *Problem, bool) {
		var lines []string
		n, pr, stopped := Scan(strings.NewReader(in), maxLine, maxOutput, func(_ int, data []byte) bool {
			lines = append(lines, string(data))
			return true
		})
		return lines, n, pr, stopped
	}
	if lines, n, pr, stopped := read("a\nb\nc", 16, 100); !reflect.DeepEqual(lines, []string{"a", "b", "c"}) || n != 3 || pr != nil || stopped {
		t.Errorf("%q %d %v %v", lines, n, pr, stopped)
	}
	if _, _, pr, stopped := read("0123456789abcdef\n", 16, 100); pr != nil || stopped {
		t.Errorf("a line of exactly the limit was refused: %v", pr)
	}
	if _, _, pr, stopped := read("ok\n0123456789abcdefg\n", 16, 100); pr == nil || pr.String() != "line 2: line over the limit" || !stopped {
		t.Errorf("%v %v", pr, stopped)
	}
	if _, _, pr, stopped := read("0123456789\n0123456789\n", 16, 15); pr == nil || pr.String() != "line 2: output over the limit" || !stopped {
		t.Errorf("%v %v", pr, stopped)
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write("cleanup-good", 0o755)
	write("cleanup-plain", 0o644)
	if err := os.Symlink(filepath.Join(dir, "cleanup-good"), filepath.Join(dir, "cleanup-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "cleanup-dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if p, ok := Find(dir, "good"); !ok || p != filepath.Join(dir, "cleanup-good") {
		t.Errorf("Find(good) = %q, %v", p, ok)
	}
	for _, c := range []string{"plain", "link", "dir", "missing", "../x", "Good", ""} {
		if _, ok := Find(dir, c); ok {
			t.Errorf("Find(%q) found an adapter", c)
		}
	}
	if _, ok := Find("", "good"); ok {
		t.Error("Find with no directory found an adapter")
	}
}

func TestEnvironment(t *testing.T) {
	in := []string{"PATH=/bin", "GITHUB_TOKEN=x", "GH_TOKEN=x", "GITHUB_OUTPUT=/o", "GITHUB_ENV=/e", "GITHUB_PATH=/p",
		"GITHUB_STATE=/s", "GITHUB_STEP_SUMMARY=/m", "ACTIONS_ID_TOKEN_REQUEST_URL=u", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=t",
		"GITHUB_REPOSITORY=o/r"}
	want := []string{"PATH=/bin", "ACTIONS_ID_TOKEN_REQUEST_URL=u", "ACTIONS_ID_TOKEN_REQUEST_TOKEN=t", "GITHUB_REPOSITORY=o/r"}
	if got := Environment(in); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

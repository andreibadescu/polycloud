package e2e

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// callLine is a call line of the report, with its duration (3.14).
var callLine = regexp.MustCompile(`^call (inventory (hourly|full)|delete (hourly|wipe|destroy) step [1-7]|self-remove|github runs?) (ok|failed|timeout|skipped: deadline) [0-9]+\.[0-9]s$`)

// since returns the calls a cloud logged after the first n.
func since(calls []string, n int) []string {
	if n > len(calls) {
		return nil
	}
	return calls[n:]
}

func joined(calls []string) string { return strings.Join(calls, ",") }

// index is the position of the first stdout line equal to line, or with its prefix when prefix is set; -1 if none.
func (r result) index(line string, prefix bool) int {
	for i, l := range splitLines(r.stdout) {
		if l == line || prefix && strings.HasPrefix(l, line) {
			return i
		}
	}
	return -1
}

// TestWipeOrder: with the idle clock past the idle period, the wipe deletes steps 1 to 5 in order through delete
// --mode wipe, never sends steps 6 and 7, and writes no self_removal line in a run that deleted something; every call
// line has its duration (D2).
func TestWipeOrder(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	e.state("fakea", e.labFixture("fakea"))
	r := e.run("run", "--root", e.root)
	want := "inventory full,delete wipe 1 fakea-vm,delete wipe 2 fakea-export,delete wipe 3 fakea-budget," +
		"delete wipe 4 fakea-index,delete wipe 5 fakea-user"
	if joined(r.calls["fakea"]) != want || joined(r.calls["fakeb"]) != "inventory full" {
		t.Errorf("calls %q and %q", r.calls["fakea"], r.calls["fakeb"])
	}
	if r.code != 0 || r.outputs != "" || r.last() != "cleanup: result success" || r.stderr != "" ||
		!r.has("cloud fakea: mode wipe, deletion on") || !r.has("not empty: 5 objects at step 1") || !r.has("empty") ||
		!strings.HasSuffix(splitLines(r.stdout)[0], ", mode wipe") || len(r.states["fakea"].Records) != 2 {
		t.Errorf("%s\noutputs %q", r, r.outputs)
	}
	calls := 0
	for _, l := range splitLines(r.stdout) {
		if strings.HasPrefix(l, "call ") {
			calls++
			if !callLine.MatchString(l) {
				t.Errorf("call line without its duration: %q", l)
			}
		}
	}
	if calls != 7 {
		t.Errorf("%d call lines\n%s", calls, r)
	}
}

// TestWipeMissingClock: with the idle clock missing while lab resources exist, an hourly inventory decides, the wipe
// lists again in full mode and runs, and every run fails with the phrase, whatever ran earlier that day, without
// asking GitHub (D2, 3.13 row 14).
func TestWipeMissingClock(t *testing.T) {
	t.Run("wipe_starts_fails", func(t *testing.T) {
		e := newEnv(t)
		delete(e.vars, "LAB_LAST_SESSION_AT")
		e.state("fakea", e.labFixture("fakea"))
		r := e.run("run", "--root", e.root)
		want := "inventory hourly,inventory full,delete wipe 1 fakea-vm,delete wipe 2 fakea-export," +
			"delete wipe 3 fakea-budget,delete wipe 4 fakea-index,delete wipe 5 fakea-user"
		if r.code != 1 || r.last() != "cleanup: result failure: idle clock missing: wiping" ||
			joined(r.calls["fakea"]) != want || joined(r.calls["fakeb"]) != "inventory hourly,inventory full" ||
			!strings.Contains(splitLines(r.stdout)[0], ", idle clock missing, mode wipe") || r.outputs != "" {
			t.Errorf("first run\n%s", r)
		}
		na, nb := len(r.calls["fakea"]), len(r.calls["fakeb"])
		r = e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: idle clock missing: wiping" ||
			joined(since(r.calls["fakea"], na)) != "inventory hourly,inventory full,self-remove" ||
			joined(since(r.calls["fakeb"], nb)) != "inventory hourly,inventory full,self-remove" ||
			r.outputs != "self_removal=true\n" {
			t.Errorf("second run, still wiping\n%s\noutputs %q", r, r.outputs)
		}
	})
	t.Run("earlier_failed_run_today_still_fails", func(t *testing.T) {
		e := newEnv(t)
		delete(e.vars, "LAB_LAST_SESSION_AT")
		g := e.github()
		g.failedRun(e.now.Add(-2 * time.Second))
		e.state("fakea", e.labFixture("fakea"))
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: idle clock missing: wiping" || len(r.api) != 0 {
			t.Errorf("%s\nGitHub requests %+v", r, r.api)
		}
	})
}

// TestWipeMissingClockNoLabResources: with the idle clock missing and no lab-marked resource anywhere, the run stays
// hourly (D2).
func TestWipeMissingClockNoLabResources(t *testing.T) {
	e := newEnv(t)
	delete(e.vars, "LAB_LAST_SESSION_AT")
	young := e.unmarkedDisk("disk-1")
	young.Created = e.ago(time.Minute)
	role := rec{ID: "role-1", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
	svc := e.expiredVM("svc-1")
	svc.Type, svc.Attributes = "fake:service-role", map[string]string{"path": "/service-role/"}
	e.state("fakea", fakeState{Records: records(young, role, svc)})
	r := e.run("run", "--root", e.root)
	if r.code != 0 || r.last() != "cleanup: result success" || joined(r.calls["fakea"]) != "inventory hourly" ||
		joined(r.calls["fakeb"]) != "inventory hourly" ||
		!strings.Contains(splitLines(r.stdout)[0], ", idle clock missing, mode hourly") ||
		!r.has("cloud fakea: mode hourly, deletion on") {
		t.Errorf("%s", r)
	}
}

// TestWipeRetriesHourly: a pending deletion at step 1 holds steps 2 to 5 until a later run finds it gone; then the
// wipe continues, and the run after finds only the cleanup identities and self-removes (D2).
func TestWipeRetriesHourly(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	st := e.labFixture("fakea")
	st.Pending = []string{"fakea-vm"}
	e.state("fakea", st)
	r := e.run("run", "--root", e.root)
	if r.code != 0 || joined(r.calls["fakea"]) != "inventory full,delete wipe 1 fakea-vm" ||
		!r.has("delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires "+e.expiry(2*time.Hour)+" pending") ||
		!r.has("not empty: 5 objects at step 1") || r.outputs != "" {
		t.Errorf("first run\n%s", r)
	}
	n := len(r.calls["fakea"])
	r = e.run("run", "--root", e.root)
	if r.code != 0 || joined(since(r.calls["fakea"], n)) != "inventory full,delete wipe 2 fakea-export,"+
		"delete wipe 3 fakea-budget,delete wipe 4 fakea-index,delete wipe 5 fakea-user" || r.outputs != "" {
		t.Errorf("second run\n%s", r)
	}
	n = len(r.calls["fakea"])
	r = e.run("run", "--root", e.root)
	if r.code != 0 || joined(since(r.calls["fakea"], n)) != "inventory full,self-remove" ||
		r.outputs != "self_removal=true\n" || len(r.states["fakea"].Records) != 0 {
		t.Errorf("third run\n%s\noutputs %q", r, r.outputs)
	}
}

// TestWipeSelfRemovalRun: a wipe run that finds every listed cloud holding only the cleanup identities calls
// self-remove in each, and self_removal=true is the outputs file's only line (D2).
func TestWipeSelfRemovalRun(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	e.state("fakea", identities("fakea"))
	e.state("fakeb", identities("fakeb"))
	r := e.run("run", "--root", e.root)
	if r.code != 0 || r.last() != "cleanup: result success" || r.outputs != "self_removal=true\n" ||
		joined(r.calls["fakea"]) != "inventory full,self-remove" || joined(r.calls["fakeb"]) != "inventory full,self-remove" ||
		!r.has("cloud fakeb: self-removal") || !r.has("self-removal step remove-identity ok") ||
		len(r.states["fakea"].Records) != 0 || len(r.states["fakeb"].Records) != 0 {
		t.Errorf("%s\noutputs %q", r, r.outputs)
	}
}

// TestWipeOverdue: a wipe still not finished at due + warning_hours fails the first run of the UTC day since that
// moment, and not a later one that day; before that moment it fails nothing (D2, 3.13 row 13).
func TestWipeOverdue(t *testing.T) {
	// setup sets the clock an hour past due + warning_hours when overdue, else an hour past due, with a stuck
	// deletion at step 1 in fakea.
	setup := func(t *testing.T, overdue bool) (*env, *fakeGitHub, time.Time) {
		e := newEnv(t)
		behind := time.Hour
		if overdue {
			behind += e.warning()
		}
		due := e.clockAt(e.now.Add(-e.period() - behind))
		g := e.github()
		st := identities("fakea")
		st.Records = append(st.Records, records(e.liveVM("fakea-vm"))...)
		st.Stuck = []string{"fakea-vm"}
		e.state("fakea", st)
		return e, g, due
	}
	t.Run("first_run_of_day_fails", func(t *testing.T) {
		e, _, due := setup(t, true)
		r := e.run("run", "--root", e.root)
		midnight := time.Date(e.now.Year(), e.now.Month(), e.now.Day(), 0, 0, 0, 0, time.UTC)
		from := due.Add(e.warning())
		if midnight.After(from) {
			from = midnight
		}
		if r.code != 1 || r.last() != "cleanup: result failure: wipe overdue fakea" || !r.has("not empty: 1 objects at step 1") ||
			r.outputs != "" || strings.Contains(joined(r.calls["fakea"]), "self-remove") {
			t.Errorf("%s", r)
		}
		if len(r.api) != 2 || !r.api[0].Auth || !r.api[1].Auth {
			t.Fatalf("GitHub requests %+v", r.api)
		}
		q, err := url.ParseQuery(r.api[1].Query)
		if err != nil || q.Get("branch") != "main" || q.Get("per_page") != "100" ||
			q.Get("created") != ">="+from.Format("2006-01-02T15:04:05Z") {
			t.Errorf("list query %q", r.api[1].Query)
		}
	})
	t.Run("later_run_same_day", func(t *testing.T) {
		e, g, _ := setup(t, true)
		g.failedRun(e.now.Add(-2 * time.Second))
		r := e.run("run", "--root", e.root)
		if r.code != 0 || r.last() != "cleanup: result success" || !r.has("not empty: 1 objects at step 1") || len(r.api) != 2 {
			t.Errorf("%s", r)
		}
	})
	t.Run("not_yet_overdue", func(t *testing.T) {
		e, _, _ := setup(t, false)
		r := e.run("run", "--root", e.root)
		if r.code != 0 || r.last() != "cleanup: result success" || !r.has("not empty: 1 objects at step 1") || len(r.api) != 0 {
			t.Errorf("%s\nGitHub requests %+v", r, r.api)
		}
	})
}

// TestSelfRemoval: self-removal starts only in a run that found every listed cloud empty; once self_removal=true is
// written, every cloud's self-remove is called, and one that fails after another removed itself fails the run once
// (D11).
func TestSelfRemoval(t *testing.T) {
	t.Run("only_when_every_cloud_empty", func(t *testing.T) {
		e := newEnv(t)
		e.wipeDue()
		e.state("fakea", identities("fakea"))
		st := identities("fakeb")
		st.Records = append(st.Records, records(budget("fakeb-budget"))...)
		e.state("fakeb", st)
		r := e.run("run", "--root", e.root)
		if r.code != 0 || r.outputs != "" || joined(r.calls["fakea"]) != "inventory full" ||
			joined(r.calls["fakeb"]) != "inventory full,delete wipe 3 fakeb-budget" ||
			strings.Contains(r.stdout, "self-removal") {
			t.Errorf("%s\noutputs %q", r, r.outputs)
		}
	})
	t.Run("one_cloud_fails_after_another_removed", func(t *testing.T) {
		e := newEnv(t)
		e.wipeDue()
		e.state("fakea", identities("fakea"))
		st := identities("fakeb")
		st.FailStep = "remove-identity"
		e.state("fakeb", st)
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: self-removal failed fakeb" ||
			r.outputs != "self_removal=true\n" ||
			joined(r.calls["fakea"]) != "inventory full,self-remove" || joined(r.calls["fakeb"]) != "inventory full,self-remove" ||
			len(r.states["fakea"].Records) != 0 || len(r.states["fakeb"].Records) != 2 ||
			!r.has("self-removal step remove-identity FakeFailure") {
			t.Errorf("%s\noutputs %q", r, r.outputs)
		}
		written, first := r.index("self-removal started: self_removal=true written", false), r.index("call self-remove ", true)
		if written < 0 || first < 0 || written > first {
			t.Errorf("self_removal=true not written before the first self-remove call\n%s", r)
		}
	})
}

// TestWipeNotLabObjects: besides lab objects, an unmarked object of the fallback-name type, an unmarked non-billable
// object of a type no rule lists and a provider-owned object are reported in every run and never deleted or failed
// on, and the wipe still reaches self-removal (D14).
func TestWipeNotLabObjects(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	st := e.labFixture("fakea")
	fallback := rec{ID: "fakea-other-budget", Type: "fake:budget", Region: "global", Scope: "persistent",
		Name: "monthly-budget", Step: 3, Marking: byName()}
	role := rec{ID: "fakea-role", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
	svc := rec{ID: "fakea-svc", Type: "fake:service-role", Region: "global", Scope: "persistent", Name: "s", Step: 5,
		Marking: none(), Attributes: map[string]string{"path": "/service-role/"}}
	st.Records = append(st.Records, records(fallback, role, svc)...)
	st.Pending = []string{"fakea-vm"}
	e.state("fakea", st)
	lab := map[string]bool{"fakea-vm": true, "fakea-export": true, "fakea-budget": true, "fakea-index": true,
		"fakea-user": true}
	reported := []string{
		"kept not-lab fake:budget global " + hash("fakea", fallback.ID),
		"kept not-lab fake:role global " + hash("fakea", role.ID),
		"kept excluded service-roles fake:service-role global " + hash("fakea", svc.ID),
	}
	var r result
	for run := 1; run <= 3; run++ {
		r = e.run("run", "--root", e.root)
		if r.code != 0 || r.last() != "cleanup: result success" {
			t.Errorf("run %d\n%s", run, r)
		}
		for _, line := range reported {
			if !r.has(line) {
				t.Errorf("run %d: no line %q\n%s", run, line, r)
			}
		}
	}
	for _, c := range r.calls["fakea"] {
		if id, ok := strings.CutPrefix(c, "delete wipe "); ok && !lab[id[2:]] {
			t.Errorf("a deletion of a non-lab object: %q", c)
		}
	}
	if calls := r.calls["fakea"]; calls[len(calls)-1] != "self-remove" || r.outputs != "self_removal=true\n" ||
		len(r.states["fakea"].Records) != 3 {
		t.Errorf("calls %q, outputs %q, %d records left", calls, r.outputs, len(r.states["fakea"].Records))
	}
}

// refusals is the cleanup contract's refusal of DefaultResource on fake:disk.
const refusals = "refusals:\n  - type: \"fake:disk\"\n    codes:\n      - \"DefaultResource\"\n"

// TestWipeListedRefusalUnmarked: an unmarked object whose deletion is refused with a code its contract lists for its
// type is reported as refused, isn't counted against empty, and fails only the first run of the UTC day; the wipe
// still reaches self-removal (D15).
func TestWipeListedRefusalUnmarked(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	e.contract("fakea", "on", refusals)
	g := e.github()
	st := e.labFixture("fakea")
	st.Records = append(records(e.unmarkedDisk("fakea-disk")), st.Records[1:]...)
	st.Refuse = map[string]string{"fakea-disk": "DefaultResource"}
	e.state("fakea", st)
	refused := "kept refused DefaultResource fake:disk us-east-1 " + hash("fakea", "fakea-disk")
	r := e.run("run", "--root", e.root)
	if r.code != 1 || r.last() != "cleanup: result failure: listed refusal fakea" || !r.has(refused) ||
		r.outputs != "" || len(r.api) != 2 {
		t.Errorf("first run of the day\n%s", r)
	}
	g.failedRun(e.now.Add(-2 * time.Second))
	n := len(r.calls["fakea"])
	r = e.run("run", "--root", e.root)
	if r.code != 0 || r.last() != "cleanup: result success" || !r.has(refused) || !r.has("empty") ||
		joined(since(r.calls["fakea"], n)) != "inventory full,delete wipe 1 fakea-disk,self-remove" ||
		r.outputs != "self_removal=true\n" || len(r.api) != 2 {
		t.Errorf("a later run that day\n%s\noutputs %q", r, r.outputs)
	}
}

// TestWipeRefusalLabMarked: a lab-marked object whose deletion is refused, with a listed code or any other, counts
// against empty and fails every run, and self-removal never starts while it exists (D16).
func TestWipeRefusalLabMarked(t *testing.T) {
	for name, code := range map[string]string{"listed_code": "DefaultResource", "other_code": "AccessDenied"} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.wipeDue()
			e.contract("fakea", "on", refusals)
			disk := e.liveVM("fakea-disk")
			disk.Type = "fake:disk"
			st := identities("fakea")
			st.Records = append(st.Records, records(disk)...)
			st.Refuse = map[string]string{"fakea-disk": code}
			e.state("fakea", st)
			for run := 1; run <= 2; run++ {
				r := e.run("run", "--root", e.root)
				if r.code != 1 || r.last() != "cleanup: result failure: deletion failed fakea" ||
					!r.has("not empty: 1 objects at step 1") || strings.Contains(joined(r.calls["fakea"]), "self-remove") ||
					r.outputs != "" {
					t.Errorf("run %d\n%s", run, r)
				}
			}
		})
	}
}

// TestAdapterEnvironment: with all nine variables of 3.15's list in the core's environment, each adapter subcommand
// sees only the two OIDC request variables, over a two-run wipe that reaches self-removal (SEC-2). The scrub stops
// accidents, not hostile code (3.4).
func TestAdapterEnvironment(t *testing.T) {
	e := newEnv(t)
	e.wipeDue()
	for _, name := range []string{"GITHUB_TOKEN", "GH_TOKEN", "GITHUB_ENV", "GITHUB_PATH", "GITHUB_STATE",
		"GITHUB_STEP_SUMMARY", "ACTIONS_ID_TOKEN_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_TOKEN"} {
		e.vars[name] = "dummy-" + strings.ToLower(name)
	}
	e.state("fakea", e.labFixture("fakea"))
	e.run("run", "--root", e.root)
	r := e.run("run", "--root", e.root)
	if r.outputs != "self_removal=true\n" {
		t.Fatalf("the wipe didn't reach self-removal\n%s", r)
	}
	seen := map[string][]string{}
	for _, l := range r.envs["fakea"] {
		sub, name, _ := strings.Cut(l, " ")
		seen[sub] = append(seen[sub], name)
	}
	for _, sub := range []string{"inventory", "delete", "self-remove"} {
		names := map[string]int{}
		for _, n := range seen[sub] {
			names[n]++
		}
		if len(names) != 2 || names["ACTIONS_ID_TOKEN_REQUEST_URL"] == 0 || names["ACTIONS_ID_TOKEN_REQUEST_TOKEN"] == 0 {
			t.Errorf("%s saw %q", sub, seen[sub])
		}
	}
}

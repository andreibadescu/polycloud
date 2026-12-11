package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// noCallsNoOut checks a usage error: exit 2, one stderr line that names the flag and holds none of the values, no
// adapter call at all, and no --out file.
func noCallsNoOut(t *testing.T, r result, out, flag string, values ...string) {
	t.Helper()
	lines := splitLines(r.stderr)
	if r.code != 2 || len(lines) != 1 || !strings.HasPrefix(lines[0], "cleanup: ") || !strings.Contains(lines[0], flag) {
		t.Errorf("want exit 2 and one stderr line naming %s\n%s", flag, r)
	}
	for _, v := range values {
		if v != "" && (strings.Contains(r.stderr, v) || strings.Contains(r.stdout, v)) {
			t.Errorf("the value %q was printed\n%s", v, r)
		}
	}
	if len(r.calls) != 0 || r.stdout != "" {
		t.Errorf("an adapter was called or a report printed\n%s", r)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("the --out file exists: %v", err)
	}
}

// TestNoDeleteCommands: with the switch on in both fake contracts, run --dry-run, run --fail-test, destroy --dry-run,
// leftover and stack make no delete or self-remove call and never write self_removal, and their malformed flags, or
// --clouds and --clock without --dry-run, call nothing (D3, D8, D13, REPO-8).
func TestNoDeleteCommands(t *testing.T) {
	setup := func(t *testing.T) (*env, string) {
		e := newEnv(t)
		e.state("fakea", e.fixture("fakea"))
		e.state("fakeb", e.fixture("fakeb"))
		return e, filepath.Join(t.TempDir(), "leftover.json")
	}
	noDeletion := func(t *testing.T, r result, mode string, code int) {
		t.Helper()
		if r.code != code || !r.onlyInventory(mode) || len(r.calls) == 0 || strings.Contains(r.outputs, "self_removal") ||
			r.stderr != "" {
			t.Errorf("want exit %d and only inventory %s calls\n%s", code, mode, r)
		}
	}
	// wipeDueTS is an idle clock past the idle period, for --clock.
	wipeDueTS := func(e *env) string {
		return e.now.Add(-e.period() - time.Hour).Format("2006-01-02T15:04:05Z")
	}
	// onlyIdentities leaves both clouds holding class 1 objects and their self-removal steps only, so a wipe run
	// that isn't dry would self-remove.
	onlyIdentities := func(e *env) {
		for _, c := range []string{"fakea", "fakeb"} {
			st := identities(c)
			st.Records = append(st.Records, records(rec{ID: c + "-role", Type: "fake:role", Region: "global",
				Scope: "session", Name: "r", Step: 5, Marking: none()})...)
			e.state(c, st)
		}
	}
	t.Run("run_dry_run_candidates", func(t *testing.T) {
		e, _ := setup(t)
		delete(e.vars, "LAB_ACTIVE_CLOUDS")
		delete(e.vars, "LAB_LAST_SESSION_AT")
		r := e.run("run", "--root", e.root, "--dry-run", "--clouds", "fakea,fakeb", "--clock", wipeDueTS(e))
		noDeletion(t, r, "full", 0)
		for _, line := range []string{
			"cloud fakea: mode wipe, deletion on, dry run",
			"would delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires " + e.expiry(-2*time.Hour),
			"would delete step 1 fake:disk us-east-1 " + hash("fakea", "fakea-disk"),
			"would delete step 2 fake:export global pc-aws1-baseline-2 site aws1 expires idle",
			"would delete step 3 fake:budget global pc-aws0-account-gross site aws0 expires idle",
			"would delete step 4 fake:index global pc-aws1-baseline-4 site aws1 expires idle",
			"would delete step 5 fake:user global pc-aws1-baseline-5 site aws1 expires idle",
			"cleanup: result success",
		} {
			if !r.has(line) {
				t.Errorf("no line %q\n%s", line, r)
			}
		}
		if strings.Contains(r.stdout, "would delete step 6") || r.outputs != "" {
			t.Errorf("%s", r)
		}
	})
	t.Run("run_dry_run_wipe_due", func(t *testing.T) {
		e, _ := setup(t)
		e.wipeDue()
		onlyIdentities(e)
		r := e.run("run", "--root", e.root, "--dry-run")
		noDeletion(t, r, "full", 0)
		if r.outputs != "" || strings.Contains(r.stdout, "self-removal") || r.last() != "cleanup: result success" {
			t.Errorf("%s", r)
		}
	})
	t.Run("run_fail_test_wipe_due", func(t *testing.T) {
		e, _ := setup(t)
		e.wipeDue()
		onlyIdentities(e)
		r := e.run("run", "--root", e.root, "--fail-test")
		noDeletion(t, r, "full", 1)
		if r.outputs != "fail_test=true\n" || strings.Contains(r.stdout, "self-removal") ||
			r.last() != "cleanup: result failure: failure test" || !r.has("cloud fakea: mode wipe, deletion on, dry run") {
			t.Errorf("%s\noutputs %q", r, r.outputs)
		}
	})
	t.Run("destroy_dry_run", func(t *testing.T) {
		e, _ := setup(t)
		r := e.run("destroy", "--root", e.root, "--clouds", "fakea,fakeb", "--dry-run")
		noDeletion(t, r, "full", 0)
		for _, line := range []string{
			"cloud fakeb: mode destroy, deletion on, dry run",
			"would delete step 1 fake:disk us-east-1 " + hash("fakeb", "fakeb-disk"),
			"would delete step 6 fake:trust global pc-aws1-baseline-6 site aws1 expires idle",
			"would delete step 7 fake:identity global pc-aws1-baseline-7 site aws1 expires idle",
			"cleanup: result success",
		} {
			if !r.has(line) {
				t.Errorf("no line %q\n%s", line, r)
			}
		}
	})
	t.Run("clouds_without_dry_run_refused", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("run", "--root", e.root, "--clouds", "fakea")
		noCallsNoOut(t, r, out, "--clouds")
	})
	t.Run("clock_without_dry_run_refused", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("run", "--root", e.root, "--clock", wipeDueTS(e))
		noCallsNoOut(t, r, out, "--clock", wipeDueTS(e))
	})
	t.Run("run_dry_run_empty_clouds", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("run", "--root", e.root, "--dry-run", "--clouds", "")
		noCallsNoOut(t, r, out, "--clouds")
	})
	t.Run("destroy_empty_clouds", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("destroy", "--root", e.root, "--clouds", "")
		noCallsNoOut(t, r, out, "--clouds")
	})
	t.Run("leftover_session", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--session", e.session(), "--out", out)
		noDeletion(t, r, "hourly", 1)
	})
	t.Run("leftover_session_malformed", func(t *testing.T) {
		for _, id := range []string{"persistent", "", "s-20260230-01", "s-2026123-01"} {
			e, out := setup(t)
			r := e.run("leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--session", id, "--out", out)
			noCallsNoOut(t, r, out, "--session", id)
		}
	})
	t.Run("leftover_session_and_all", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--session", e.session(), "--all", "--out", out)
		noCallsNoOut(t, r, out, "--session", e.session())
	})
	t.Run("leftover_neither", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--out", out)
		noCallsNoOut(t, r, out, "--session")
	})
	t.Run("leftover_all", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--all", "--out", out)
		noDeletion(t, r, "full", 1)
	})
	t.Run("leftover_all_empty_clouds", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("leftover", "--root", e.root, "--all", "--out", out, "--clouds", "")
		noCallsNoOut(t, r, out, "--clouds")
	})
	t.Run("stack_none_exit_0", func(t *testing.T) {
		e, _ := setup(t)
		r := e.run("stack", "--root", e.root, "--cloud", "fakea", "--instance", "aws1-other")
		noDeletion(t, r, "hourly", 0)
		if r.last() != "cleanup: stack clear" || len(r.calls["fakeb"]) != 0 {
			t.Errorf("%s", r)
		}
	})
	t.Run("stack_some_exit_3", func(t *testing.T) {
		e, _ := setup(t)
		r := e.run("stack", "--root", e.root, "--cloud", "fakea", "--instance", "aws1-baseline")
		noDeletion(t, r, "hourly", 3)
		if r.last() != "cleanup: stack carried by 5 objects" ||
			!r.has("stack object fake:trust global pc-aws1-baseline-6 site aws1 expires idle") {
			t.Errorf("%s", r)
		}
	})
	t.Run("stack_name_marked_exit_3", func(t *testing.T) {
		e, _ := setup(t)
		r := e.run("stack", "--root", e.root, "--cloud", "fakeb", "--instance", "aws0-account")
		noDeletion(t, r, "hourly", 3)
		if r.last() != "cleanup: stack carried by 1 objects" {
			t.Errorf("%s", r)
		}
	})
	t.Run("stack_incomplete_exit_4", func(t *testing.T) {
		e, _ := setup(t)
		st := e.fixture("fakea")
		st.InventoryFail = true
		e.state("fakea", st)
		r := e.run("stack", "--root", e.root, "--cloud", "fakea", "--instance", "aws1-baseline")
		noDeletion(t, r, "hourly", 4)
		if r.last() != "cleanup: stack check incomplete" {
			t.Errorf("%s", r)
		}
	})
	t.Run("stack_malformed_flags", func(t *testing.T) {
		e, out := setup(t)
		r := e.run("stack", "--root", e.root, "--cloud", "../x", "--instance", "aws1-baseline")
		noCallsNoOut(t, r, out, "--cloud", "../x")
		r = e.run("stack", "--root", e.root, "--cloud", "fakea", "--instance", "aws1 baseline")
		noCallsNoOut(t, r, out, "--instance", "aws1 baseline")
	})
}

// leftoverDoc is leftover.json, as the tests read it.
type leftoverDoc struct {
	Version   int    `json:"version"`
	Kind      string `json:"kind"`
	Session   string `json:"session"`
	All       bool   `json:"all"`
	CheckedAt string `json:"checked_at"`
	Result    string `json:"result"`
	Clouds    []struct {
		Provider  string `json:"provider"`
		Inventory string `json:"inventory"`
		Lab       []struct {
			Type, Region, Hash, Site, Session, Expires string
			Name                                       *string
		} `json:"lab"`
		Unmarked []struct {
			Type, Region, Hash string
			Billable           bool
		} `json:"unmarked"`
		Counts []struct {
			Class, Type, Region string
			Count               int
		} `json:"counts"`
	} `json:"clouds"`
}

func readLeftover(t *testing.T, path string) leftoverDoc {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc leftoverDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != 1 || doc.Kind != "leftover" || len(doc.Clouds) != 2 || doc.Clouds[0].Provider != "fakea" ||
		doc.Clouds[1].Provider != "fakeb" {
		t.Errorf("leftover.json %s", data)
	}
	if _, err := time.Parse("2006-01-02T15:04:05Z", doc.CheckedAt); err != nil {
		t.Errorf("checked_at %q", doc.CheckedAt)
	}
	return doc
}

// TestLeftover: leftover --session fails on a resource of the session in any region and passes when there is none;
// leftover --all fails on any non-excluded lab-marked resource, and reports unmarked ones without failing (D8, D13).
func TestLeftover(t *testing.T) {
	run := func(e *env, flag ...string) (result, leftoverDoc) {
		out := filepath.Join(e.t.TempDir(), "leftover.json")
		args := append([]string{"leftover", "--root", e.root, "--clouds", "fakea,fakeb", "--out", out}, flag...)
		r := e.run(args...)
		return r, readLeftover(e.t, out)
	}
	t.Run("session_unused_region", func(t *testing.T) {
		e := newEnv(t)
		vm := e.expiredVM("vm-1")
		vm.Region = "ap-southeast-7"
		e.state("fakea", fakeState{Records: records(vm, persistent("p-1", "fake:export", 2))})
		r, doc := run(e, "--session", e.session())
		lab := doc.Clouds[0].Lab
		if r.code != 1 || doc.Result != "leftovers" || doc.Session != e.session() || doc.All || len(lab) != 1 ||
			lab[0].Region != "ap-southeast-7" || lab[0].Hash != hash("fakea", "vm-1") || lab[0].Session != e.session() ||
			lab[0].Name == nil || *lab[0].Name != "pc-aws1-vm-01" || doc.Clouds[0].Inventory != "complete" {
			t.Errorf("%s\n%+v", r, doc)
		}
		if !r.has("leftover fake:vm ap-southeast-7 pc-aws1-vm-01 site aws1 expires "+e.expiry(-2*time.Hour)) ||
			r.last() != "cleanup: leftover leftovers" {
			t.Errorf("%s", r)
		}
	})
	t.Run("session_clean", func(t *testing.T) {
		e := newEnv(t)
		other := e.expiredVM("vm-2")
		other.Marking = tags("s-20261201-01", "aws1-fake", e.expiry(-2*time.Hour))
		role := rec{ID: "role-1", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
		e.state("fakea", fakeState{Records: records(other, role, persistent("p-1", "fake:export", 2), budget("b-1"))})
		r, doc := run(e, "--session", e.session())
		if r.code != 0 || doc.Result != "clean" || len(doc.Clouds[0].Lab) != 0 || len(doc.Clouds[0].Unmarked) != 0 ||
			len(doc.Clouds[0].Counts) == 0 || r.last() != "cleanup: leftover clean" {
			t.Errorf("%s\n%+v", r, doc)
		}
	})
	t.Run("session_unmarked_billable", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakeb", fakeState{Records: records(e.unmarkedDisk("disk-1"))})
		r, doc := run(e, "--session", e.session())
		u := doc.Clouds[1].Unmarked
		if r.code != 1 || len(u) != 1 || !u[0].Billable || u[0].Hash != hash("fakeb", "disk-1") ||
			!r.has("leftover unmarked-billable fake:disk us-east-1 "+hash("fakeb", "disk-1")) {
			t.Errorf("%s\n%+v", r, doc)
		}
	})
	t.Run("all_lab_resource", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakeb", fakeState{Records: records(e.expiredVM("vm-1"))})
		r, doc := run(e, "--all")
		if r.code != 1 || doc.Result != "leftovers" || !doc.All || doc.Session != "" || len(doc.Clouds[1].Lab) != 1 ||
			!r.onlyInventory("full") {
			t.Errorf("%s\n%+v", r, doc)
		}
	})
	t.Run("all_unmarked_reported_not_failed", func(t *testing.T) {
		e := newEnv(t)
		role := rec{ID: "role-1", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
		svc := rec{ID: "svc-1", Type: "fake:service-role", Region: "global", Scope: "session", Name: "s", Step: 5,
			Marking: none(), Attributes: map[string]string{"path": "/service-role/"}}
		e.state("fakea", fakeState{Records: records(e.unmarkedDisk("disk-1"), role, svc)})
		r, doc := run(e, "--all")
		u := doc.Clouds[0].Unmarked
		if r.code != 0 || doc.Result != "clean" || len(u) != 2 || u[0].Hash != hash("fakea", "disk-1") || !u[0].Billable ||
			u[1].Hash != hash("fakea", "role-1") || u[1].Billable {
			t.Errorf("%s\n%+v", r, doc)
		}
		for _, line := range []string{
			"unmarked billable fake:disk us-east-1 " + hash("fakea", "disk-1"),
			"unmarked not billable fake:role global " + hash("fakea", "role-1"),
			"count excluded fake:service-role global 1",
		} {
			if !r.has(line) {
				t.Errorf("no line %q\n%s", line, r)
			}
		}
	})
	t.Run("all_lab_marked_fails", func(t *testing.T) {
		e := newEnv(t)
		role := rec{ID: "role-1", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
		e.state("fakea", fakeState{Records: records(role, budget("b-1"))})
		r, doc := run(e, "--all")
		lab := doc.Clouds[0].Lab
		if r.code != 1 || doc.Result != "leftovers" || len(lab) != 1 || lab[0].Name == nil ||
			*lab[0].Name != "pc-aws0-account-gross" || lab[0].Site != "aws0" || lab[0].Session != "persistent" ||
			lab[0].Expires != "idle" || len(doc.Clouds[0].Unmarked) != 1 {
			t.Errorf("%s\n%+v", r, doc)
		}
	})
	t.Run("incomplete", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakeb", fakeState{InventoryFail: true})
		r, doc := run(e, "--all")
		if r.code != 4 || doc.Result != "incomplete" || doc.Clouds[1].Inventory != "failed" {
			t.Errorf("%s\n%+v", r, doc)
		}
		e.state("fakea", fakeState{Records: records(e.expiredVM("vm-1"))})
		if r, doc = run(e, "--all"); r.code != 1 || doc.Result != "leftovers" {
			t.Errorf("leftovers found elsewhere: %s\n%+v", r, doc)
		}
	})
}

package e2e

import (
	"strings"
	"testing"
	"time"
)

// TestHourlyClasses: each hourly class of 3.8 is handled as specified (D1).
func TestHourlyClasses(t *testing.T) {
	type check func(t *testing.T, e *env, r result)
	deleted := func(id, line string) check {
		return func(t *testing.T, e *env, r result) {
			if strings.Join(r.calls["fakea"], ",") != "inventory hourly,delete hourly 1 "+id {
				t.Errorf("calls %q", r.calls["fakea"])
			}
			if !r.has(line) || r.code != 1 || r.last() != "cleanup: result failure: teardown missed fakea" {
				t.Errorf("want the line %q and a missed teardown\n%s", line, r)
			}
		}
	}
	kept := func(line string) check {
		return func(t *testing.T, e *env, r result) {
			if strings.Join(r.calls["fakea"], ",") != "inventory hourly" || len(r.states["fakea"].Records) != 1 {
				t.Errorf("calls %q, %d records left", r.calls["fakea"], len(r.states["fakea"].Records))
			}
			if !r.has(line) || r.code != 0 || r.last() != "cleanup: result success" {
				t.Errorf("want the line %q and success\n%s", line, r)
			}
		}
	}
	cases := []struct {
		name  string
		rec   func(e *env) rec
		check func(e *env) check
	}{
		{"excluded_with_past_expiry_untouched",
			func(e *env) rec {
				r := e.expiredVM("role-1")
				r.Type, r.Attributes = "fake:service-role", map[string]string{"path": "/service-role/"}
				return r
			},
			func(e *env) check {
				return kept("kept excluded service-roles fake:service-role us-east-1 " + hash("fakea", "role-1"))
			}},
		{"idle_kept",
			func(e *env) rec { return persistent("vm-1", "fake:vm", 1) },
			func(e *env) check { return kept("count persistent fake:vm global 1") }},
		{"expired_deleted",
			func(e *env) rec { return e.expiredVM("vm-1") },
			func(e *env) check {
				return deleted("vm-1", "delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires "+e.expiry(-2*time.Hour)+" deleted")
			}},
		{"future_expiry_kept",
			func(e *env) rec {
				r := e.expiredVM("vm-1")
				r.Marking = tags(e.session(), "aws1-fake", e.expiry(2*time.Hour))
				return r
			},
			func(e *env) check { return kept("count live fake:vm us-east-1 1") }},
		{"malformed_expiry_billable_deleted_as_unmarked",
			func(e *env) rec {
				r := e.expiredVM("vm-1")
				r.Marking, r.Created = tags(e.session(), "aws1-fake", "utc-2026-12-01"), e.ago(e.grace()+time.Hour)
				return r
			},
			func(e *env) check {
				return deleted("vm-1", "delete step 1 fake:vm us-east-1 "+hash("fakea", "vm-1")+" deleted")
			}},
		{"malformed_expiry_nonbillable_reported",
			func(e *env) rec {
				r := e.expiredVM("role-1")
				r.Type, r.Marking = "fake:role", tags(e.session(), "aws1-fake", "utc-20261301-0000")
				return r
			},
			func(e *env) check { return kept("kept not-lab fake:role us-east-1 " + hash("fakea", "role-1")) }},
		{"unmarked_nonbillable_reported_only",
			func(e *env) rec {
				return rec{ID: "role-1", Type: "fake:role", Region: "global", Scope: "session", Name: "r", Step: 5, Marking: none()}
			},
			func(e *env) check { return kept("kept not-lab fake:role global " + hash("fakea", "role-1")) }},
		{"unmarked_billable_within_grace_kept",
			func(e *env) rec {
				r := e.unmarkedDisk("disk-1")
				r.Created = e.ago(e.grace() - time.Hour)
				return r
			},
			func(e *env) check {
				return kept("kept unmarked-billable within grace fake:disk us-east-1 " + hash("fakea", "disk-1"))
			}},
		{"unmarked_billable_persistent_scope_reported",
			func(e *env) rec {
				r := e.unmarkedDisk("disk-1")
				r.Scope = "persistent"
				return r
			},
			func(e *env) check {
				return kept("kept unmarked-billable persistent scope fake:disk us-east-1 " + hash("fakea", "disk-1"))
			}},
		{"unmarked_billable_no_created_at_deleted",
			func(e *env) rec {
				r := e.unmarkedDisk("disk-1")
				r.Created = nil
				return r
			},
			func(e *env) check {
				return deleted("disk-1", "delete step 1 fake:disk us-east-1 "+hash("fakea", "disk-1")+" deleted")
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.state("fakea", fakeState{Records: records(tc.rec(e))})
			r := e.run("run", "--root", e.root)
			tc.check(e)(t, e, r)
			if r.stderr != "" || strings.Contains(r.outputs, "self_removal") || len(r.calls["fakeb"]) != 1 {
				t.Errorf("stderr %q, outputs %q, fakeb calls %q", r.stderr, r.outputs, r.calls["fakeb"])
			}
		})
	}
}

// TestDeletionSwitch: nothing is deleted for a cloud whose delete_enabled is off or absent (D3), in an hourly run, a
// wipe, destroy and destroy --dry-run: each prints what it would delete; hourly passes, the wipe and destroy fail
// with deletion off, and destroy --dry-run passes, since row 6 doesn't apply to a dry run.
func TestDeletionSwitch(t *testing.T) {
	for _, sw := range []string{"off", "absent"} {
		t.Run(sw, func(t *testing.T) {
			setup := func(t *testing.T) *env {
				e := newEnv(t)
				e.contract("fakea", sw, "")
				e.state("fakea", e.fixture("fakea"))
				return e
			}
			check := func(t *testing.T, e *env, r result, mode string, code int, last string, lines ...string) {
				t.Helper()
				for _, line := range lines {
					if !r.has(line) {
						t.Errorf("no line %q\n%s", line, r)
					}
				}
				if r.code != code || r.last() != last || !r.onlyInventory(mode) || len(r.states["fakea"].Records) != 8 ||
					strings.Contains(r.outputs, "self_removal") {
					t.Errorf("want exit %d, %q and only inventories\n%s", code, last, r)
				}
			}
			vm := "would delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires "
			t.Run("hourly", func(t *testing.T) {
				e := setup(t)
				r := e.run("run", "--root", e.root)
				check(t, e, r, "hourly", 0, "cleanup: result success", "cloud fakea: mode hourly, deletion off",
					vm+e.expiry(-2*time.Hour), "would delete step 1 fake:disk us-east-1 "+hash("fakea", "fakea-disk"))
			})
			t.Run("wipe", func(t *testing.T) {
				e := setup(t)
				e.wipeDue()
				r := e.run("run", "--root", e.root)
				check(t, e, r, "full", 1, "cleanup: result failure: deletion off fakea", "cloud fakea: mode wipe, deletion off",
					vm+e.expiry(-2*time.Hour), "would delete step 5 fake:user global pc-aws1-baseline-5 site aws1 expires idle")
				if strings.Contains(r.stdout, "would delete step 6") {
					t.Errorf("a run would send step 6\n%s", r)
				}
			})
			t.Run("destroy", func(t *testing.T) {
				e := setup(t)
				r := e.run("destroy", "--root", e.root, "--clouds", "fakea")
				check(t, e, r, "full", 1, "cleanup: result failure: deletion off fakea", "cloud fakea: mode destroy, deletion off",
					vm+e.expiry(-2*time.Hour), "would delete step 7 fake:identity global pc-aws1-baseline-7 site aws1 expires idle")
			})
			t.Run("destroy_dry_run", func(t *testing.T) {
				e := setup(t)
				r := e.run("destroy", "--root", e.root, "--clouds", "fakea", "--dry-run")
				check(t, e, r, "full", 0, "cleanup: result success", "cloud fakea: mode destroy, deletion off, dry run",
					"would delete step 7 fake:identity global pc-aws1-baseline-7 site aws1 expires idle")
			})
		})
	}
}

// TestFailures: the run fails on class 3 or 4 deletions and on failed deletions, and on the first run of the UTC day
// in the warning window, which only an earlier run that failed that day since the window opened takes away; a check
// that can't be made counts as first, and the token goes nowhere but the allowed URLs (D4).
func TestFailures(t *testing.T) {
	t.Run("class3", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakea", fakeState{Records: records(e.expiredVM("vm-1"), persistent("vm-2", "fake:vm", 1))})
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: teardown missed fakea" ||
			strings.Join(r.calls["fakea"], ",") != "inventory hourly,delete hourly 1 vm-1" {
			t.Errorf("%s", r)
		}
	})
	t.Run("class4", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakeb", fakeState{Records: records(e.unmarkedDisk("disk-1"))})
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: teardown missed fakeb" ||
			strings.Join(r.calls["fakeb"], ",") != "inventory hourly,delete hourly 1 disk-1" {
			t.Errorf("%s", r)
		}
	})
	// warning sets the idle clock so that now is in the warning window, the window having opened open ago, and
	// returns the phrase of row 9 with the due time the core computes.
	warning := func(e *env, open time.Duration) string {
		due := e.clockAt(e.now.Add(e.warning() - open - e.period()))
		return "idle wipe due at " + due.Format("2006-01-02T15:04:05Z") + ": start a session or run make create-all before then"
	}
	t.Run("warning_first_run_of_day", func(t *testing.T) {
		e := newEnv(t)
		phrase := warning(e, 12*time.Hour)
		e.github()
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: "+phrase || len(r.api) != 2 || !r.api[0].Auth ||
			!r.onlyInventory("hourly") || !strings.Contains(splitLines(r.stdout)[0], ", mode hourly") {
			t.Errorf("%s\nGitHub requests %+v", r, r.api)
		}
	})
	t.Run("warning_later_run_same_day", func(t *testing.T) {
		e := newEnv(t)
		warning(e, 12*time.Hour)
		e.github().failedRun(e.now.Add(-2 * time.Second))
		r := e.run("run", "--root", e.root)
		if r.code != 0 || r.last() != "cleanup: result success" || len(r.api) != 2 {
			t.Errorf("%s", r)
		}
	})
	t.Run("warning_earlier_cancelled_run_today", func(t *testing.T) {
		e := newEnv(t)
		phrase := warning(e, 12*time.Hour)
		e.github().run(e.now.Add(-2*time.Second), "completed", "cancelled")
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: "+phrase {
			t.Errorf("%s", r)
		}
	})
	t.Run("warning_window_opened_today", func(t *testing.T) {
		e := newEnv(t)
		phrase := warning(e, 30*time.Minute)
		e.github().failedRun(e.now.Add(-45 * time.Minute))
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: "+phrase || len(r.api) != 2 {
			t.Errorf("%s", r)
		}
	})
	t.Run("api_unreachable_counts_as_first", func(t *testing.T) {
		e := newEnv(t)
		phrase := warning(e, 12*time.Hour)
		g := e.github()
		g.failedRun(e.now.Add(-2 * time.Second))
		g.srv.Close()
		r := e.run("run", "--root", e.root)
		if r.code != 1 || r.last() != "cleanup: result failure: "+phrase || r.index("call github run failed ", true) < 0 {
			t.Errorf("%s", r)
		}
	})
	for name, url := range map[string]func(port string) string{
		"token_not_sent_to_localhost": func(port string) string { return "http://localhost:" + port },
		"token_not_sent_with_path":    func(port string) string { return "http://127.0.0.1:" + port + "/x" },
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			phrase := warning(e, 12*time.Hour)
			g := e.github()
			g.failedRun(e.now.Add(-2 * time.Second))
			e.vars["GITHUB_API_URL"] = url(strings.TrimPrefix(g.srv.URL, "http://127.0.0.1:"))
			r := e.run("run", "--root", e.root)
			if r.code != 1 || r.last() != "cleanup: result failure: "+phrase || len(g.received()) != 0 ||
				!r.has("first-of-day check not made: API URL not allowed") {
				t.Errorf("%s\nGitHub requests %+v", r, g.received())
			}
		})
	}
	t.Run("failed_deletion", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakea", fakeState{Records: records(e.expiredVM("vm-1")), Refuse: map[string]string{"vm-1": "AccessDenied"}})
		r := e.run("run", "--root", e.root)
		line := "delete step 1 fake:vm us-east-1 pc-aws1-vm-01 site aws1 expires " + e.expiry(-2*time.Hour) + " error AccessDenied"
		if r.code != 1 || r.last() != "cleanup: result failure: deletion failed fakea" || !r.has(line) ||
			len(r.states["fakea"].Records) != 1 {
			t.Errorf("%s", r)
		}
	})
}

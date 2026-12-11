package e2e

import (
	"strings"
	"testing"
	"time"
)

// leaks are distinctive strings, an address and an email that the fixtures put in IDs, non-lab names, attributes,
// marking pairs and text, adapter stderr, malformed lines and variables. None may reach stdout or stderr (3.14).
var leaks = []string{"zq-leak", "203.0.113.", "owner@example.invalid", "ip-10-32-7-9"}

func noLeak(t *testing.T, r result) {
	t.Helper()
	for _, s := range leaks {
		if strings.Contains(r.stdout, s) || strings.Contains(r.stderr, s) {
			t.Errorf("%q was printed\n%s", s, r)
		}
	}
}

// TestReportPublicFields: on a fixture inventory full of values the report must not print, it prints lab names,
// counts and hashes only (D6).
func TestReportPublicFields(t *testing.T) {
	e := newEnv(t)
	labTags := func(expires string) map[string]any {
		m := tags(e.session(), "aws1-fake", expires)
		pairs := m["pairs"].(map[string]any)
		pairs["owner"] = "zq-leak-pair owner@example.invalid"
		pairs["address"] = "203.0.113.77"
		return m
	}
	live := rec{ID: "zq-leak-id-1 203.0.113.70", Type: "fake:vm", Region: "us-east-1", Scope: "session",
		Name: "pc-aws1-web-01", Step: 1, Marking: labTags(e.expiry(2 * time.Hour)),
		Attributes: map[string]string{"email": "owner@example.invalid"}}
	expiredNode := rec{ID: "zq-leak-id-2 203.0.113.71", Type: "fake:vm", Region: "us-east-1", Scope: "session",
		Name: "ip-10-32-7-9.zq-leak.internal", Step: 1, Marking: labTags(e.expiry(-2 * time.Hour))}
	nonLab := rec{ID: "zq-leak-id-3", Type: "fake:role", Region: "global", Scope: "session",
		Name: "zq-leak-role owner@example.invalid", Step: 5,
		Marking: map[string]any{"source": "description", "text": "zq-leak description 203.0.113.72"}}
	young := rec{ID: "zq-leak-id-4", Type: "fake:disk", Region: "us-east-1", Scope: "session", Name: "zq-leak-disk",
		Step: 1, Created: e.ago(time.Minute), Marking: map[string]any{"source": "metadata",
			"pairs": map[string]any{"note": "zq-leak 203.0.113.73"}}}
	excluded := rec{ID: "zq-leak-id-5", Type: "fake:service-role", Region: "global", Scope: "session",
		Name: "zq-leak-svc", Step: 5, Marking: none(), Attributes: map[string]string{"path": "/service-role/"}}
	e.state("fakea", fakeState{Records: records(live, expiredNode, nonLab, young, excluded),
		Stderr: []string{"zq-leak API error from 203.0.113.74 for owner@example.invalid"}})
	r := e.run("run", "--root", e.root)
	noLeak(t, r)
	for _, line := range []string{
		"delete step 1 fake:vm us-east-1 name withheld " + hash("fakea", expiredNode.ID) + " site aws1 expires " +
			e.expiry(-2*time.Hour) + " deleted",
		"kept not-lab fake:role global " + hash("fakea", nonLab.ID),
		"kept unmarked-billable within grace fake:disk us-east-1 " + hash("fakea", young.ID),
		"kept excluded service-roles fake:service-role global " + hash("fakea", excluded.ID),
		"count live fake:vm us-east-1 1",
		"count expired fake:vm us-east-1 1",
		"adapter wrote 1 stderr lines, not shown",
	} {
		if !r.has(line) {
			t.Errorf("no line %q\n%s", line, r)
		}
	}
	if r.stderr != "" {
		t.Errorf("stderr %q", r.stderr)
	}
}

// TestPublicLogErrorPaths: the same values on the error paths reach neither stream, the GitHub API's answer
// included (D6).
func TestPublicLogErrorPaths(t *testing.T) {
	leaky := rec{ID: "zq-leak-id 203.0.113.80", Type: "fake:vm", Region: "us-east-1", Scope: "session",
		Name: "zq-leak-name owner@example.invalid", Step: 1, Marking: none()}
	t.Run("schema_invalid_record", func(t *testing.T) {
		e := newEnv(t)
		bad := leaky
		bad.Extra = map[string]any{"zz_extra": "zq-leak 203.0.113.81"}
		e.state("fakea", fakeState{Records: records(bad)})
		r := e.run("run", "--root", e.root)
		noLeak(t, r)
		if r.code != 1 || r.last() != "cleanup: result failure: inventory failed fakea" ||
			!r.has("inventory failed: line 1: /* additionalProperties") {
			t.Errorf("%s", r)
		}
	})
	t.Run("bad_line", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakea", fakeState{Records: records(leaky), BadLine: "zq-leak not a message 203.0.113.82 owner@example.invalid"})
		r := e.run("run", "--root", e.root)
		noLeak(t, r)
		if r.code != 1 || r.last() != "cleanup: result failure: inventory failed fakea" || !r.has("inventory failed: line 1: not JSON") {
			t.Errorf("%s", r)
		}
	})
	t.Run("no_end", func(t *testing.T) {
		e := newEnv(t)
		e.state("fakea", fakeState{Records: records(leaky), NoEnd: true})
		r := e.run("run", "--root", e.root)
		noLeak(t, r)
		if r.code != 1 || r.last() != "cleanup: result failure: inventory failed fakea" || !r.has("inventory failed: line 2: no end") {
			t.Errorf("%s", r)
		}
	})
	t.Run("github_api_500", func(t *testing.T) {
		e := newEnv(t)
		due := e.clockAt(e.now.Add(e.warning() - 12*time.Hour - e.period()))
		e.github().answer(500, "zq-leak internal error at 203.0.113.85 for owner@example.invalid")
		r := e.run("run", "--root", e.root)
		noLeak(t, r)
		want := "cleanup: result failure: idle wipe due at " + due.Format("2006-01-02T15:04:05Z") +
			": start a session or run make create-all before then"
		if r.code != 1 || r.last() != want || len(r.api) != 1 || r.index("call github run failed ", true) < 0 ||
			r.stderr != "" {
			t.Errorf("%s", r)
		}
	})
	t.Run("malformed_cloud_list", func(t *testing.T) {
		e := newEnv(t)
		e.vars["LAB_ACTIVE_CLOUDS"] = "zq-leak,203.0.113.83,owner@example.invalid"
		r := e.run("run", "--root", e.root)
		noLeak(t, r)
		if r.code != 1 || r.last() != "cleanup: result failure: cloud list malformed" || len(r.calls) != 0 {
			t.Errorf("%s", r)
		}
	})
	t.Run("flag_value_usage_error", func(t *testing.T) {
		e := newEnv(t)
		r := e.run("run", "--root", e.root, "--dry-run", "--clouds", "zq-leak 203.0.113.84 owner@example.invalid")
		noLeak(t, r)
		if r.code != 2 || len(splitLines(r.stderr)) != 1 || !strings.Contains(r.stderr, "--clouds") || r.stdout != "" ||
			len(r.calls) != 0 {
			t.Errorf("%s", r)
		}
	})
}

// TestAdapterStderrHidden: an adapter's stderr is counted, never shown.
func TestAdapterStderrHidden(t *testing.T) {
	e := newEnv(t)
	e.state("fakeb", fakeState{Stderr: []string{"zq-leak dial 203.0.113.90:443 failed", "owner@example.invalid", "zq-leak"}})
	r := e.run("run", "--root", e.root)
	noLeak(t, r)
	if r.code != 0 || !r.has("adapter wrote 3 stderr lines, not shown") || r.stderr != "" {
		t.Errorf("%s", r)
	}
}

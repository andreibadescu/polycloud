package cloud

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
)

// recordCopy copies the fixture record into a directory of its own, where activate-tags writes aws-tags.json.
func recordCopy(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(testdata + "records/s-20261215-01/run.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "run.yaml")
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// activate runs activate-tags against a fake Cost Explorer at run, for the record at record.
func activate(t *testing.T, ce *clitest.CostExplorer, run, record string) (TagsResult, *clitest.Fake) {
	t.Helper()
	f, env := lab(t)
	env.Now = at(run)
	ce.Now = run
	ce.ResetRequests()
	ce.Install(f)
	return ActivateTags(context.Background(), env, awsAccount(t), record, shared(t)), f
}

// checkTags compares the aws-tags.json written next to record with its golden file, byte for byte, or checks that
// none was written.
func checkTags(t *testing.T, record, golden string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(filepath.Dir(record), TagsFile))
	if golden == "" {
		if err == nil {
			t.Errorf("aws-tags.json written:\n%s", got)
		}
		return
	}
	if err != nil {
		t.Fatalf("aws-tags.json not written: %v", err)
	}
	want, err := os.ReadFile(testdata + "golden/aws-tags/" + golden + ".json")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Errorf("aws-tags.json differs from %s:\n%s", golden, got)
	}
	public(t, "aws-tags.json", string(got))
}

const allActive = "activate-tags aws: passed, 7 active, 0 inactive, 0 missing"

// active is a fake whose seven keys are active, last updated at updated.
func active(updated string) *clitest.CostExplorer {
	return clitest.NewCostExplorer(clitest.Active, updated, "")
}

// history is a fake with every key active since 2026-12-15 (effective_by 2026-12-17T00:00:00Z) and the given
// backfill requests.
func history(requests ...map[string]string) *clitest.CostExplorer {
	ce := active("2026-12-15T00:00:00Z")
	ce.Backfills = requests
	return ce
}

func request(status, requestedAt string, extra ...string) map[string]string {
	r := map[string]string{"BackfillFrom": "2026-12-01T00:00:00Z", "RequestedAt": requestedAt, "BackfillStatus": status,
		"LastUpdatedAt": requestedAt}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i+1] == "" {
			delete(r, extra[i])
		} else {
			r[extra[i]] = extra[i+1]
		}
	}
	return r
}

// TestBackfill is every case of plan 3.17's backfill table, for the fixture session (started_at
// 2026-12-15T18:00:00Z), each with its aws-tags.json golden file, exit code, stdout and Cost Explorer requests.
func TestBackfill(t *testing.T) {
	const histErr = "activate-tags aws backfill: error, aws ce list-cost-allocation-tag-backfill-history answer"
	cases := []struct {
		name     string
		ce       func() *clitest.CostExplorer
		run      string
		golden   string
		exit     int
		requests int
		keys     string
		backfill string
	}{
		{"active since the 1st", func() *clitest.CostExplorer { return active("2026-12-01T00:00:00Z") }, "2026-12-17T06:30:00Z",
			"not-needed", 0, 1, allActive, "activate-tags aws backfill: not-needed, 1 Cost Explorer request in this run"},
		{"two missing", func() *clitest.CostExplorer {
			ce := active("2026-12-01T00:00:00Z")
			ce.Keys["tenant"], ce.Keys["expires"] = clitest.Missing, clitest.Missing
			return ce
		}, "2026-12-17T06:30:00Z", "two-missing", 3, 1,
			"activate-tags aws: pending, 5 active, 0 inactive, 2 missing, missing tenant expires",
			"activate-tags aws backfill: deferred, 1 Cost Explorer request in this run"},
		{"all inactive, activated by this run", func() *clitest.CostExplorer {
			return clitest.NewCostExplorer(clitest.Inactive, "2026-11-20T00:00:00Z", "")
		}, "2026-12-15T18:01:00Z", "activated-now", 0, 2,
			allActive + ", 7 activated in this run",
			"activate-tags aws backfill: deferred until 2026-12-17T00:00:00Z, 2 Cost Explorer requests in this run"},
		{"active, before effective_by", func() *clitest.CostExplorer { return active("2026-12-15T00:00:00Z") }, "2026-12-16T10:00:00Z",
			"deferred", 0, 1, allActive, "activate-tags aws backfill: deferred until 2026-12-17T00:00:00Z, 1 Cost Explorer request in this run"},
		{"empty history", func() *clitest.CostExplorer { return history() }, "2026-12-17T06:30:00Z",
			"requested-new", 0, 3, allActive, "activate-tags aws backfill: requested from 2026-12-01, 3 Cost Explorer requests in this run"},
		{"a covering request in progress", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17T01:00:00Z"))
		}, "2026-12-17T06:30:00Z", "requested-processing", 0, 2, allActive,
			"activate-tags aws backfill: requested from 2026-12-01, 2 Cost Explorer requests in this run"},
		{"a covering request succeeded", func() *clitest.CostExplorer {
			return history(request("SUCCEEDED", "2026-12-17T01:00:00Z", "CompletedAt", "2026-12-17T04:00:00Z"))
		}, "2026-12-17T06:30:00Z", "completed", 0, 2, allActive,
			"activate-tags aws backfill: completed from 2026-12-01 at 2026-12-17T04:00:00Z, 2 Cost Explorer requests in this run"},
		{"only a failed one, under 24 hours ago", func() *clitest.CostExplorer {
			return history(request("FAILED", "2026-12-17T01:00:00Z"))
		}, "2026-12-17T06:30:00Z", "waiting-failed", 0, 2, allActive,
			"activate-tags aws backfill: waiting, previous failed, next request after 2026-12-18T01:00:00Z, 2 Cost Explorer requests in this run"},
		{"the failed one, a day later", func() *clitest.CostExplorer {
			return history(request("FAILED", "2026-12-17T01:00:00Z"))
		}, "2026-12-18T06:30:00Z", "requested-after-failed", 0, 3, allActive,
			"activate-tags aws backfill: requested from 2026-12-01, previous failed, 3 Cost Explorer requests in this run"},
		{"a success before effective_by, under 24 hours ago", func() *clitest.CostExplorer {
			return history(request("SUCCEEDED", "2026-12-16T12:00:00Z", "CompletedAt", "2026-12-16T13:00:00Z"))
		}, "2026-12-17T06:30:00Z", "waiting", 0, 2, allActive,
			"activate-tags aws backfill: waiting, next request after 2026-12-17T12:00:00Z, 2 Cost Explorer requests in this run"},
		{"a success before effective_by, over 24 hours ago", func() *clitest.CostExplorer {
			return history(request("SUCCEEDED", "2026-12-16T05:00:00Z", "CompletedAt", "2026-12-16T06:00:00Z"))
		}, "2026-12-17T06:30:00Z", "requested-new", 0, 3, allActive,
			"activate-tags aws backfill: requested from 2026-12-01, 3 Cost Explorer requests in this run"},
		{"another backfill in progress", func() *clitest.CostExplorer {
			ce := history()
			ce.Fail[clitest.OpStart] = "BackfillLimitExceededException"
			return ce
		}, "2026-12-17T06:30:00Z", "waiting-limit", 0, 3, allActive,
			"activate-tags aws backfill: waiting, next request after 2026-12-18T06:30:00Z, 3 Cost Explorer requests in this run"},
		{"the request refused", func() *clitest.CostExplorer {
			ce := history()
			ce.Fail[clitest.OpStart] = "AccessDenied"
			return ce
		}, "2026-12-17T06:30:00Z", "error", 2, 3, allActive,
			"activate-tags aws backfill: error, aws ce start-cost-allocation-tag-backfill failed, code AccessDenied"},
		{"the history throttled", func() *clitest.CostExplorer {
			ce := history()
			ce.Fail[clitest.OpHistory] = "LimitExceededException"
			return ce
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive,
			"activate-tags aws backfill: error, aws ce list-cost-allocation-tag-backfill-history failed, code LimitExceededException"},
		{"a NextToken", func() *clitest.CostExplorer {
			ce := history()
			ce.NextToken = true
			return ce
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive, histErr + ": a NextToken, so the history is incomplete"},
		{"a RequestedAt without its T and offset", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17 01:00:00", "LastUpdatedAt", "2026-12-17T01:00:00Z"))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive,
			histErr + ", entry 1 of 1, field RequestedAt: not a Cost Explorer timestamp"},
		{"no RequestedAt", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17T01:00:00Z", "RequestedAt", ""))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive, histErr + ", entry 1 of 1, field RequestedAt: missing"},
		{"no BackfillFrom", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17T01:00:00Z", "BackfillFrom", ""))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive, histErr + ", entry 1 of 1, field BackfillFrom: missing"},
		{"no BackfillStatus", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17T01:00:00Z", "BackfillStatus", ""))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive, histErr + ", entry 1 of 1, field BackfillStatus: missing"},
		{"another BackfillStatus", func() *clitest.CostExplorer {
			return history(request("CANCELLED", "2026-12-17T01:00:00Z"))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive,
			histErr + ", entry 1 of 1, field BackfillStatus: not SUCCEEDED, PROCESSING or FAILED"},
		{"a success without CompletedAt", func() *clitest.CostExplorer {
			return history(request("SUCCEEDED", "2026-12-17T01:00:00Z"))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive,
			histErr + ", entry 1 of 1, field CompletedAt: missing on a SUCCEEDED request"},
		{"a bad time on a field otherwise ignored", func() *clitest.CostExplorer {
			return history(request("PROCESSING", "2026-12-17T01:00:00Z", "CompletedAt", "soon"))
		}, "2026-12-17T06:30:00Z", "error", 2, 2, allActive,
			histErr + ", entry 1 of 1, field CompletedAt: not a Cost Explorer timestamp"},
		{"LastUpdatedDate with an offset", func() *clitest.CostExplorer { return active("2026-12-15T01:00:00+02:00") },
			"2026-12-15T20:00:00Z", "offset", 0, 1, allActive,
			"activate-tags aws backfill: deferred until 2026-12-16T00:00:00Z, 1 Cost Explorer request in this run"},
		{"a LastUpdatedDate that is a date only", func() *clitest.CostExplorer {
			ce := active("2026-12-01T00:00:00Z")
			ce.LastUpdated["site"] = "2026-12-15"
			return ce
		}, "2026-12-17T06:30:00Z", "error-date", 2, 1, allActive,
			"activate-tags aws backfill: error, aws ce list-cost-allocation-tags answer, key site, field LastUpdatedDate: not a Cost Explorer timestamp"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			record := recordCopy(t)
			ce := c.ce()
			res, _ := activate(t, ce, c.run, record)
			if res.Exit != c.exit {
				t.Errorf("exit %d, want %d (%v %v)", res.Exit, c.exit, res.Lines, res.Errors)
			}
			if n := ce.Requests(); n != c.requests {
				t.Errorf("%d Cost Explorer requests, want %d", n, c.requests)
			}
			want := []string{c.keys, c.backfill}
			if strings.Join(res.Lines, "\n") != strings.Join(want, "\n") {
				t.Errorf("stdout\n%s\nwant\n%s", strings.Join(res.Lines, "\n"), strings.Join(want, "\n"))
			}
			if c.exit == 2 && len(res.Errors) == 0 {
				t.Error("no stderr message for an error")
			}
			checkTags(t, record, c.golden)
			public(t, "stdout and stderr", strings.Join(append(res.Lines, res.Errors...), "\n"))
		})
	}
}

// TestActivateTagsRuns: three runs in a row against one fake Cost Explorer (D4): no key has appeared; all seven
// appeared, inactive; all active, for a session that started after effective_by.
func TestActivateTagsRuns(t *testing.T) {
	record := recordCopy(t)
	ce := clitest.NewCostExplorer(clitest.Missing, "", "")

	res, f := activate(t, ce, "2026-12-13T09:00:00Z", record)
	if res.Exit != cost.ExitPending || ce.Requests() != 1 || f.Count("aws ce update") != 0 {
		t.Errorf("run 1: exit %d, %d requests, %v", res.Exit, ce.Requests(), res.Lines)
	}
	if res.Lines[0] != "activate-tags aws: pending, 0 active, 0 inactive, 7 missing, missing project session site tenant package stack expires" {
		t.Errorf("run 1: %q", res.Lines[0])
	}
	checkTags(t, record, "run1-none-appeared")

	for _, k := range clitest.TagKeys {
		ce.Keys[k] = clitest.Inactive
	}
	res, f = activate(t, ce, "2026-12-13T10:00:00Z", record)
	update := "aws ce update-cost-allocation-tags-status --cost-allocation-tags-status TagKey=project,Status=Active " +
		"TagKey=session,Status=Active TagKey=site,Status=Active TagKey=tenant,Status=Active TagKey=package,Status=Active " +
		"TagKey=stack,Status=Active TagKey=expires,Status=Active --region us-east-1 --output json --no-cli-pager"
	if res.Exit != cost.ExitPassed || ce.Requests() != 2 || f.Count(update) != 1 {
		t.Errorf("run 2: exit %d, %d requests, calls %v", res.Exit, ce.Requests(), f.Calls())
	}
	checkTags(t, record, "run2-activated")

	res, f = activate(t, ce, "2026-12-17T06:30:00Z", record)
	if res.Exit != cost.ExitPassed || ce.Requests() != 1 || f.Count("aws ce ") != 1 {
		t.Errorf("run 3: exit %d, %d requests, %v", res.Exit, ce.Requests(), res.Lines)
	}
	if res.Lines[1] != "activate-tags aws backfill: not-needed, 1 Cost Explorer request in this run" {
		t.Errorf("run 3: %q", res.Lines[1])
	}
	checkTags(t, record, "run3-active")
}

func TestActivateTagsKeys(t *testing.T) {
	updateOf := func(keys ...string) string {
		s := "aws ce update-cost-allocation-tags-status --cost-allocation-tags-status"
		for _, k := range keys {
			s += " TagKey=" + k + ",Status=Active"
		}
		return s + " --region us-east-1 --output json --no-cli-pager"
	}
	t.Run("three missing and four inactive", func(t *testing.T) {
		record := recordCopy(t)
		ce := clitest.NewCostExplorer(clitest.Inactive, "2026-11-20T00:00:00Z", "")
		ce.Keys["package"], ce.Keys["stack"], ce.Keys["expires"] = clitest.Missing, clitest.Missing, clitest.Missing
		res, f := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitPending || f.Count(updateOf("project", "session", "site", "tenant")) != 1 || ce.Requests() != 2 {
			t.Errorf("exit %d, calls %v", res.Exit, f.Calls())
		}
		if res.Lines[0] != "activate-tags aws: pending, 4 active, 0 inactive, 3 missing, 4 activated in this run, missing package stack expires" {
			t.Errorf("%q", res.Lines[0])
		}
		checkTags(t, record, "three-missing-four-inactive")
	})
	t.Run("four active and three inactive", func(t *testing.T) {
		record := recordCopy(t)
		ce := active("2026-11-20T00:00:00Z")
		ce.Keys["site"], ce.Keys["tenant"], ce.Keys["expires"] = clitest.Inactive, clitest.Inactive, clitest.Inactive
		res, f := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitPassed || f.Count(updateOf("site", "tenant", "expires")) != 1 || ce.Requests() != 2 {
			t.Errorf("exit %d, calls %v", res.Exit, f.Calls())
		}
		checkTags(t, record, "four-active-three-inactive")
	})
	t.Run("an Errors entry fails", func(t *testing.T) {
		record := recordCopy(t)
		ce := active("2026-11-20T00:00:00Z")
		ce.Keys["site"] = clitest.Inactive
		ce.UpdateErrors = []map[string]string{
			{"TagKey": "site", "Code": "TagKeysNotFound", "Message": "fixture-session"},
			{"TagKey": "pc-aws0-fixture-exports", "Code": "Not a code: 111122223333"},
		}
		res, _ := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitFailed {
			t.Errorf("exit %d", res.Exit)
		}
		want := "activate-tags aws: failed, 2 update errors: site TagKeysNotFound, another key unrecognised"
		if len(res.Lines) != 1 || res.Lines[0] != want {
			t.Errorf("stdout %q", res.Lines)
		}
		public(t, "stdout", strings.Join(res.Lines, "\n"))
		checkTags(t, record, "")
	})
	t.Run("a failed status call", func(t *testing.T) {
		record := recordCopy(t)
		ce := active("2026-11-20T00:00:00Z")
		ce.Fail[clitest.OpListTags] = "LimitExceededException"
		res, _ := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitError || res.Lines[0] != "activate-tags aws: error, aws ce list-cost-allocation-tags failed, code LimitExceededException" {
			t.Errorf("exit %d, %q", res.Exit, res.Lines)
		}
		checkTags(t, record, "")
	})
	t.Run("a failed update", func(t *testing.T) {
		record := recordCopy(t)
		ce := active("2026-11-20T00:00:00Z")
		ce.Keys["site"] = clitest.Inactive
		ce.Fail[clitest.OpUpdate] = "AccessDeniedException"
		res, _ := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitError || ce.Requests() != 2 {
			t.Errorf("exit %d, %v", res.Exit, res.Lines)
		}
		checkTags(t, record, "")
	})
	t.Run("a wrong identity makes no Cost Explorer request", func(t *testing.T) {
		record := recordCopy(t)
		ce := active("2026-12-01T00:00:00Z")
		f, env := lab(t)
		ce.Install(f)
		edit(t, f, setter("444455556666", "Account"), awsIdentity)
		res := ActivateTags(context.Background(), env, awsAccount(t), record, shared(t))
		if res.Exit != cost.ExitError || ce.Requests() != 0 || f.Count("aws ce ") != 0 {
			t.Errorf("exit %d, %d requests", res.Exit, ce.Requests())
		}
		public(t, "stdout and stderr", strings.Join(append(res.Lines, res.Errors...), "\n"))
		checkTags(t, record, "")
	})
	t.Run("a broken record makes no Cost Explorer request", func(t *testing.T) {
		record := filepath.Join(t.TempDir(), "run.yaml")
		if err := os.WriteFile(record, []byte("id: s-20261215-01\nkind: close\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		ce := active("2026-12-01T00:00:00Z")
		res, f := activate(t, ce, "2026-12-17T06:30:00Z", record)
		if res.Exit != cost.ExitError || f.Count("aws ce ") != 0 {
			t.Errorf("exit %d, %v", res.Exit, res.Lines)
		}
		checkTags(t, record, "")
	})
}

func TestReadTagState(t *testing.T) {
	s := ReadTagState(testdata + "records/s-20261215-01")
	if s == nil || !s.Read || !s.KeysActive || s.Backfill != cost.BackfillNotNeeded ||
		cost.FormatTime(s.EffectiveBy) != "2026-12-03T00:00:00Z" {
		t.Fatalf("the fixture's tag record: %+v", s)
	}
	if ReadTagState(t.TempDir()) != nil {
		t.Error("a missing file read")
	}
	for name, golden := range map[string]string{"waiting-failed": "waiting-failed", "completed": "completed", "two-missing": "two-missing"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			data, err := os.ReadFile(testdata + "golden/aws-tags/" + golden + ".json")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, TagsFile), data, 0o644); err != nil {
				t.Fatal(err)
			}
			s := ReadTagState(dir)
			if s == nil {
				t.Fatal("not read")
			}
			switch name {
			case "waiting-failed":
				if !s.PreviousFailed || cost.FormatTime(s.NextRequestAt) != "2026-12-18T01:00:00Z" || !s.KeysActive {
					t.Errorf("%+v", s)
				}
			case "completed":
				if cost.FormatTime(s.CompletedAt) != "2026-12-17T04:00:00Z" {
					t.Errorf("%+v", s)
				}
			case "two-missing":
				if s.KeysActive || s.Backfill != cost.BackfillDeferred {
					t.Errorf("%+v", s)
				}
			}
		})
	}
	base, err := os.ReadFile(testdata + "records/s-20261215-01/" + TagsFile)
	if err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string][2]string{
		"another state":        {`"state": "not-needed"`, `"state": "done"`},
		"another version":      {`"version": 1`, `"version": 2`},
		"a bad time":           {`"effective_by": "2026-12-03T00:00:00Z"`, `"effective_by": "2026-12-03"`},
		"an unknown key":       {`"stack",`, `"Name",`},
		"a repeated key":       {`"stack",`, `"site",`},
		"an unknown field":     {`"version": 1,`, `"version": 1, "extra": true,`},
		"not JSON":             {`{`, `[`},
		"a trailing value":     {"}\n}\n", "}\n}\n{}\n"},
		"waiting with no time": {`"state": "not-needed"`, `"state": "waiting"`},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(string(base), change[0], change[1], 1)
			if text == string(base) {
				t.Fatal("the change changed nothing")
			}
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, TagsFile), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			if s := ReadTagState(dir); s != nil {
				t.Errorf("read: %+v", s)
			}
		})
	}
	t.Run("a symbolic link", func(t *testing.T) {
		dir := t.TempDir()
		abs, err := filepath.Abs(testdata + "records/s-20261215-01/" + TagsFile)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(abs, filepath.Join(dir, TagsFile)); err != nil {
			t.Fatal(err)
		}
		if ReadTagState(dir) != nil {
			t.Error("a symbolic link read")
		}
	})
}

func TestWriteFile(t *testing.T) {
	dir := t.TempDir()
	if err := WriteFile(dir, "x.json", []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := WriteFile(filepath.Join(dir, "missing"), "x.json", []byte("two")); err == nil {
		t.Error("a write into a missing directory succeeded")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "x.json"))
	entries, _ := os.ReadDir(dir)
	if string(data) != "one" || len(entries) != 1 {
		t.Errorf("%q, %d entries", data, len(entries))
	}
}

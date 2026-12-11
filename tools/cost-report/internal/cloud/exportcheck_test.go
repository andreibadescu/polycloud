package cloud

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cli/clitest"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

var (
	countFocus    = bqQueryArgv("SELECT CAST(COUNT(*) AS STRING) AS n FROM `" + persist + "." + focusDS + "." + focusTbl + "`")
	countStandard = bqQueryArgv("SELECT CAST(COUNT(*) AS STRING) AS n FROM `" + persist + "." + stdDS + "." + stdTbl + "`")
)

// rows sets a count query's answer.
func rows(f *clitest.Fake, call []string, n string) {
	f.On(clitest.Answer{Stdout: `[{"n": "` + n + `"}]`}, call[0], call[1:]...)
}

// consoleStepAt sets the FOCUS dataset's creationTime.
func consoleStepAt(t *testing.T, f *clitest.Fake, when time.Time) {
	t.Helper()
	edit(t, f, setter(fmt.Sprint(when.UnixMilli()), "creationTime"), bqFocusShow)
}

// noFocusDataset removes the FOCUS dataset from bq ls.
func noFocusDataset(t *testing.T, f *clitest.Fake) {
	t.Helper()
	edit(t, f, func(v any) any { l := v.([]any); return append(l[:1], l[2:]...) }, bqDatasets)
}

// TestExportCheck is plan 3.17's export-check row (D5).
func TestExportCheck(t *testing.T) {
	const redo = "redo design 2.12 item 6"
	cases := []struct {
		name  string
		setup func(*testing.T, *clitest.Fake)
		exit  int
		line  string
	}{
		{"both tables with rows", nil, cost.ExitPassed, "export-check gcp: passed, focus and standard have rows"},
		{"no FOCUS rows yet", func(t *testing.T, f *clitest.Fake) { rows(f, countFocus, "0") },
			cost.ExitPending, "export-check gcp: pending, no rows yet in focus"},
		{"no standard rows yet", func(t *testing.T, f *clitest.Fake) { rows(f, countStandard, "0") },
			cost.ExitPending, "export-check gcp: pending, no rows yet in standard"},
		{"neither, console step 23 h 59 min 59 s ago", func(t *testing.T, f *clitest.Fake) {
			rows(f, countFocus, "0")
			rows(f, countStandard, "0")
			consoleStepAt(t, f, baseRun.Add(-24*time.Hour+time.Second))
		}, cost.ExitPending, "export-check gcp: pending, no rows yet in focus and standard, console step at 2026-12-16T06:30:01Z"},
		{"neither, exactly 24 h after the console step", func(t *testing.T, f *clitest.Fake) {
			rows(f, countFocus, "0")
			rows(f, countStandard, "0")
			consoleStepAt(t, f, baseRun.Add(-24*time.Hour))
		}, cost.ExitFailed, "export-check gcp: failed, neither focus nor standard has rows 24 h after the console step, " + redo},
		{"no FOCUS dataset while the standard table has rows", noFocusDataset,
			cost.ExitPending, "export-check gcp: pending, no rows yet in focus"},
		{"no FOCUS dataset and no standard rows", func(t *testing.T, f *clitest.Fake) {
			noFocusDataset(t, f)
			rows(f, countStandard, "0")
		}, cost.ExitFailed, "export-check gcp: failed, neither focus nor standard has rows and the focus dataset doesn't exist, " + redo},
		{"no FOCUS table counts as no rows", func(t *testing.T, f *clitest.Fake) {
			fail(f, "BigQuery error in show operation: Not found: Table "+persist+":"+focusDS+"."+focusTbl+"\n", bqFocusShema)
		}, cost.ExitPending, "export-check gcp: pending, no rows yet in focus"},
		{"no standard dataset counts as no rows", func(t *testing.T, f *clitest.Fake) {
			edit(t, f, setter("gcp1-network", "labels", "stack"), bqStdShow)
		}, cost.ExitPending, "export-check gcp: pending, no rows yet in standard"},
		{"a changed FOCUS schema still counts its rows", func(t *testing.T, f *clitest.Fake) {
			edit(t, f, setter("FLOAT", "0", "type"), bqFocusShema)
		}, cost.ExitPassed, "export-check gcp: passed, focus and standard have rows"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f, env := lab(t)
			if c.setup != nil {
				c.setup(t, f)
			}
			exit, line, err := ExportCheck(context.Background(), env, gcpAccount(t))
			if err != nil {
				t.Fatal(err)
			}
			if exit != c.exit || line != c.line {
				t.Errorf("exit %d, %q\nwant %d, %q", exit, line, c.exit, c.line)
			}
			public(t, "the line", line)
			for _, call := range f.Calls() {
				if strings.Contains(call, " query ") && !strings.Contains(call, "--maximum_bytes_billed=1073741824") {
					t.Errorf("a query without its cap: %s", call)
				}
			}
		})
	}
}

func TestExportCheckErrors(t *testing.T) {
	t.Run("a wrong identity", func(t *testing.T) {
		f, env := lab(t)
		f.On(clitest.Answer{Stdout: "[]\n"}, gcIdentity[0], gcIdentity[1:]...)
		_, _, err := ExportCheck(context.Background(), env, gcpAccount(t))
		wantErr(t, err, "unset, not the cost-read service account")
		if len(f.Calls()) != 1 {
			t.Errorf("%d calls", len(f.Calls()))
		}
	})
	t.Run("a failed count", func(t *testing.T) {
		f, env := lab(t)
		fail(f, "BigQuery error in query operation: Access Denied: Table "+persist+":"+stdDS+"\n", countStandard)
		_, _, err := ExportCheck(context.Background(), env, gcpAccount(t))
		wantErr(t, err, "bq query failed, code access_denied")
	})
	t.Run("a count that isn't one", func(t *testing.T) {
		f, env := lab(t)
		rows(f, countFocus, "six")
		_, _, err := ExportCheck(context.Background(), env, gcpAccount(t))
		wantErr(t, err, "gcp focus count query output, row 1, column n: not a count")
	})
	t.Run("a bad creationTime", func(t *testing.T) {
		f, env := lab(t)
		rows(f, countFocus, "0")
		rows(f, countStandard, "0")
		edit(t, f, setter("2026-12-16", "creationTime"), bqFocusShow)
		_, _, err := ExportCheck(context.Background(), env, gcpAccount(t))
		wantErr(t, err, "bq show answer for the FOCUS dataset, field creationTime: not epoch milliseconds")
	})
	t.Run("a table name outside its pattern", func(t *testing.T) {
		if _, ok := tableRef(tableOf("bad-project!", stdDS, stdTbl)); ok {
			t.Error("a bad project accepted")
		}
		if ref, ok := tableRef(tableOf(persist, stdDS, stdTbl)); !ok || ref != "`"+persist+"."+stdDS+"."+stdTbl+"`" {
			t.Errorf("%q", ref)
		}
	})
}

func tableOf(project, dataset, table string) source.Table {
	return source.Table{Project: project, Dataset: dataset, Table: table}
}

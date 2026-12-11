package cloud

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/andreibadescu/polycloud/tools/cost-report/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/cost"
	"github.com/andreibadescu/polycloud/tools/cost-report/internal/source"
)

// export-check (plan 3.14).

// consoleStepWait is how long after the console step both exports may still have no rows.
const consoleStepWait = 24 * time.Hour

// countSQL counts a table's rows. {table} is the only part filled in, with a validated, backticked identifier.
const countSQL = "SELECT CAST(COUNT(*) AS STRING) AS n FROM {table}"

// tableRef gives a table's reference in backticks, after checking each part against its pattern (plan 3.12).
func tableRef(t source.Table) (string, bool) {
	if !projectIDRe.MatchString(t.Project) || !source.ValidName(t.Dataset) || !source.ValidName(t.Table) {
		return "", false
	}
	return "`" + t.Project + "." + t.Dataset + "." + t.Table + "`", true
}

// hasRows counts a table's rows (plan 3.14 step 2). src names the table only as focus or standard.
func hasRows(ctx context.Context, env Env, persist string, t source.Table, src string) (bool, error) {
	ref, ok := tableRef(t)
	if !ok {
		return false, failf("gcp %s count query: a table name outside its pattern", src)
	}
	out, err := bqQuery(ctx, env, persist, strings.Replace(countSQL, "{table}", ref, 1))
	if err != nil {
		return false, err
	}
	var rows []struct {
		N string `json:"n"`
	}
	what := "gcp " + src + " count query output"
	if err := decode(out, &rows, what); err != nil {
		return false, err
	}
	if len(rows) != 1 {
		return false, failf("%s: not exactly one row", what)
	}
	n, err := strconv.ParseUint(rows[0].N, 10, 64)
	if err != nil {
		return false, failf("%s, row 1, column n: not a count", what)
	}
	return n > 0, nil
}

// consoleStep is plan 3.14 step 3: the FOCUS dataset's creationTime, in epoch milliseconds.
func consoleStep(ctx context.Context, env Env, x *gcpExports) (time.Time, error) {
	out, err := bqCall(ctx, env, x.persist, "show", x.persist+":"+x.focusDataset)
	if err != nil {
		return time.Time{}, err
	}
	var ds struct {
		CreationTime string `json:"creationTime"`
	}
	const what = "bq show answer for the FOCUS dataset"
	if err := decode(out, &ds, what); err != nil {
		return time.Time{}, err
	}
	ms, err := strconv.ParseInt(ds.CreationTime, 10, 64)
	if err != nil || ms <= 0 {
		return time.Time{}, failf("%s, field creationTime: not epoch milliseconds", what)
	}
	return time.UnixMilli(ms).UTC(), nil
}

// ExportCheck runs export-check (plan 3.14): it returns the exit code and the stdout line, or an error (exit 2).
// Each source is named only as focus or standard.
func ExportCheck(ctx context.Context, env Env, acct contracts.GCPAccount) (int, string, error) {
	x, err := findGCPExports(ctx, env, acct)
	if err != nil {
		return cost.ExitError, "", err
	}
	focusRows, standardRows := false, false
	if x.focusTable != "" {
		t := source.Table{Project: x.persist, Dataset: x.focusDataset, Table: x.focusTable}
		if focusRows, err = hasRows(ctx, env, x.persist, t, source.SourceFocus); err != nil {
			return cost.ExitError, "", err
		}
	}
	if x.standardTable != "" {
		t := source.Table{Project: x.persist, Dataset: x.standardDS, Table: x.standardTable}
		if standardRows, err = hasRows(ctx, env, x.persist, t, source.SourceStandard); err != nil {
			return cost.ExitError, "", err
		}
	}
	const prefix = "export-check gcp: "
	switch {
	case focusRows && standardRows:
		return cost.ExitPassed, prefix + "passed, focus and standard have rows", nil
	case focusRows:
		return cost.ExitPending, prefix + "pending, no rows yet in standard", nil
	case standardRows:
		return cost.ExitPending, prefix + "pending, no rows yet in focus", nil
	case x.focusDataset == "":
		return cost.ExitFailed, prefix + "failed, neither focus nor standard has rows and the focus dataset doesn't exist, " +
			"redo design 2.12 item 6", nil
	}
	created, err := consoleStep(ctx, env, x)
	if err != nil {
		return cost.ExitError, "", err
	}
	if !env.Now.Before(created.Add(consoleStepWait)) {
		return cost.ExitFailed, prefix + "failed, neither focus nor standard has rows 24 h after the console step, " +
			"redo design 2.12 item 6", nil
	}
	return cost.ExitPending, prefix + "pending, no rows yet in focus and standard, console step at " +
		cost.FormatTime(created), nil
}

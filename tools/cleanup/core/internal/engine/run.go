package engine

import (
	"bytes"
	"context"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/clock"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/ghapi"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
)

// RunOptions are run's inputs, checked by the command line (3.3).
type RunOptions struct {
	Clouds    []string  // the listed clouds, sorted: LAB_ACTIVE_CLOUDS, or --clouds in a dry run
	Malformed bool      // LAB_ACTIVE_CLOUDS isn't a list of clouds: no cloud is touched, and the run fails
	Clock     string    // the idle clock's value: LAB_LAST_SESSION_AT, or --clock in a dry run; "" when missing
	DryRun    bool      // the same decisions, deleting nothing in any cloud and never entering self-removal
	FailTest  bool      // a dry run that always fails
	GitHub    ghapi.Env // where the first-of-day check asks
}

// dryRunRows are the rows a dry run fails on (3.13): it deletes nothing, so the rows of deletions and of the wipe's
// progress don't apply.
var dryRunRows = []int{report.RowCloudList, report.RowContract, report.RowInventory, report.RowClockBad,
	report.RowWarning, report.RowFailTest, report.RowDeadline, report.RowClockMissing}

// cloudRun is one listed cloud's part of a run.
type cloudRun struct {
	cloud    string
	a        Adapter // nil when the cloud has no adapter or its contract is invalid
	contract *contracts.Cleanup
	early    bytes.Buffer       // what was reported before the header: an open failure, or the deciding inventory
	decided  *adapter.Inventory // the hourly inventory that decided the mode while the clock was missing
	reasons  []report.Reason    // the reasons found before the header
	empty    bool               // empty after the wipe's steps (3.10)
}

// Run is `cleanup run` (3.3, 3.8 to 3.11, 3.13). It reads the idle clock and decides the mode; runs the hourly
// classes or the wipe in every listed cloud, in sorted order; enters self-removal when the wipe found every listed
// cloud empty; asks GitHub for the first-of-day check when a daily condition holds; and prints the result line. It
// returns the exit code: 1 when any reason of 3.13 applies, else 0. No call starts whose limit would end after the
// run deadline.
func (e *Engine) Run(ctx context.Context, o RunOptions) int {
	e.deadline = e.Deadline
	if e.deadline.IsZero() {
		e.deadline = e.Now().Add(RunDeadline)
	}
	defer func() { e.deadline = time.Time{} }()

	now := e.Now()
	dry := o.DryRun || o.FailTest
	policy := e.Setup.Policy
	warning := time.Duration(policy.IdleWarningHours) * time.Hour
	clk := clock.Read(o.Clock, now, policy.IdlePeriodDays)
	var reasons []report.Reason
	if o.FailTest {
		reasons = append(reasons, report.Reason{Row: report.RowFailTest})
		// Its only line in $GITHUB_OUTPUT; the run fails whether or not the write works.
		_ = e.output("fail_test=true")
	}
	if clk.State == clock.Malformed {
		reasons = append(reasons, report.Reason{Row: report.RowClockBad})
	}
	if o.Malformed {
		reasons = append(reasons, report.Reason{Row: report.RowCloudList})
	}
	var clouds []*cloudRun
	if !o.Malformed {
		for _, c := range o.Clouds {
			cr := &cloudRun{cloud: c}
			cr.a, cr.contract, cr.reasons = e.open(report.New(&cr.early), c)
			clouds = append(clouds, cr)
		}
	}
	labResources := false
	if clk.State == clock.Missing {
		for _, cr := range clouds {
			labResources = e.decide(ctx, cr) || labResources
		}
	}
	mode := clock.Mode(clk, now, labResources)

	w := report.New(e.Out)
	h := report.Header{Command: "run", At: now, Clock: clk.String(), Mode: mode}
	if clk.State == clock.Valid {
		h.Due = clock.TS(clk.Due)
	}
	w.Header(h)
	var refusals []report.Reason
	for _, cr := range clouds {
		if cr.a != nil {
			w.Mode(cr.cloud, mode, cr.contract.DeleteEnabled, dry)
		}
		e.Out.Write(cr.early.Bytes())
		reasons = append(reasons, cr.reasons...)
		if cr.a == nil || cr.decided != nil && cr.decided.Outcome != adapter.OK {
			continue
		}
		var rs []report.Reason
		if mode == clock.Wipe {
			rs, cr.empty, _ = e.wipe(ctx, w, cr, modeWipe, dry)
		} else {
			rs = e.hourly(ctx, w, cr, dry)
		}
		for _, r := range rs {
			if r.Row == report.RowRefusal {
				refusals = append(refusals, r)
			} else {
				reasons = append(reasons, r)
			}
		}
	}
	if mode == clock.Wipe && clk.State == clock.Missing {
		reasons = append(reasons, report.Reason{Row: report.RowClockMissing})
	}

	allEmpty := len(clouds) > 0
	var overdue []report.Reason
	for _, cr := range clouds {
		allEmpty = allEmpty && cr.empty
		if !cr.empty {
			overdue = append(overdue, report.Reason{Row: report.RowOverdue, Cloud: cr.cloud})
		}
	}
	if mode == clock.Wipe && !dry && allEmpty {
		reasons = append(reasons, e.selfRemove(ctx, w, clouds)...)
	}

	// The daily conditions, each with the moment from which an earlier failed run already emailed for it (3.9).
	midnight := clock.Midnight(now)
	var sinces []time.Time
	var daily [][]report.Reason
	if clk.InWindow(now, warning) {
		sinces = append(sinces, clock.Later(midnight, clk.WindowStart(warning)))
		daily = append(daily, []report.Reason{{Row: report.RowWarning, Due: clock.TS(clk.Due)}})
	}
	if len(refusals) > 0 {
		sinces = append(sinces, midnight)
		daily = append(daily, refusals)
	}
	if mode == clock.Wipe && !dry && clk.Overdue(now, warning) && len(overdue) > 0 {
		sinces = append(sinces, clock.Later(midnight, clk.OverdueFrom(warning)))
		daily = append(daily, overdue)
	}
	if len(sinces) > 0 {
		firsts, skipped := e.firstOfDay(ctx, w, o.GitHub, sinces)
		for i, first := range firsts {
			if first {
				reasons = append(reasons, daily[i]...)
			}
		}
		if skipped {
			reasons = append(reasons, report.Reason{Row: report.RowDeadline})
		}
	}

	if dry {
		reasons = only(reasons, dryRunRows...)
	}
	w.Result(reasons)
	if len(reasons) > 0 {
		return 1
	}
	return 0
}

// decide takes the hourly inventory that decides the mode while the idle clock is missing, reporting it in the
// cloud's early lines, and reports whether it holds a non-excluded lab-marked record. A cloud whose deciding
// inventory failed or was skipped is decided and deleted nothing in this run.
func (e *Engine) decide(ctx context.Context, cr *cloudRun) bool {
	if cr.a == nil {
		return false
	}
	inv := e.inventory(ctx, report.New(&cr.early), cr.a, modeHourly)
	cr.decided = &inv
	switch inv.Outcome {
	case adapter.OK:
	case skippedOutcome:
		cr.reasons = append(cr.reasons, report.Reason{Row: report.RowDeadline})
		return false
	default:
		cr.reasons = append(cr.reasons, report.Reason{Row: report.RowInventory, Cloud: cr.cloud})
		return false
	}
	now := e.Now()
	for _, r := range inv.Records {
		if res := e.classify(r, cr.contract, now); res.Class != classify.Excluded && res.Marked {
			return true
		}
	}
	return false
}

// hourly runs the hourly classes in one cloud: its hourly inventory (the deciding one, if the clock was missing),
// each record's class, and one delete --mode hourly call for the class 3 and 4 records not already deleting, all at
// step 1. With deletion off, or in a dry run, it sends nothing and prints what it would delete. A failed or skipped
// inventory leaves the cloud undecided.
func (e *Engine) hourly(ctx context.Context, w *report.Writer, cr *cloudRun, dry bool) []report.Reason {
	c, contract := cr.cloud, cr.contract
	inv := cr.decided
	if inv == nil {
		taken := e.inventory(ctx, w, cr.a, modeHourly)
		inv = &taken
	}
	switch inv.Outcome {
	case adapter.OK:
	case skippedOutcome:
		return []report.Reason{{Row: report.RowDeadline}}
	default:
		return []report.Reason{{Row: report.RowInventory, Cloud: c}}
	}
	now := e.Now()
	counts := report.Counts{}
	var cands []candidate
	for _, r := range inv.Records {
		res := e.classify(r, contract, now)
		counts.Add(res.Class, r.Type, r.Region)
		switch res.Class {
		case classify.Excluded:
			w.Kept("excluded "+res.Rule, c, r)
		case classify.NotLab:
			w.Kept("not-lab", c, r)
		case classify.WithinGrace:
			w.Kept("unmarked-billable within grace", c, r)
		case classify.PersistentScope:
			w.Kept("unmarked-billable persistent scope", c, r)
		}
		if res.Class.Deleted() && !r.Deleting {
			cands = append(cands, candidate{r, res})
		}
	}
	var reasons []report.Reason
	switch {
	case len(cands) == 0:
	case !contract.DeleteEnabled || dry:
		for _, cd := range cands {
			w.WouldDelete(1, cd.rec, report.Who(c, cd.rec, cd.res))
		}
	default:
		reasons = e.deleteStep(ctx, w, cr.a, c, contract, modeHourly, 1, cands).reasons
	}
	w.Counts(counts)
	return reasons
}

// selfRemove is the self-removal stage (3.11), entered only in a wipe run, not dry, that found every listed cloud
// empty. It starts only when the deadline leaves every listed cloud its self-remove limit, so that once
// self_removal=true is written every call ends before the deadline; otherwise it is postponed and the run fails. It
// writes self_removal=true before any call, so the workflow's final job disables the workflow whatever happens next;
// if the write fails nothing is called. Then it calls self-remove in every cloud, in sorted order, continuing after
// a failure.
func (e *Engine) selfRemove(ctx context.Context, w *report.Writer, clouds []*cloudRun) []report.Reason {
	limit := e.Limits.Limit(e.Limits.SelfRemoveTimeout)
	if e.deadline.Sub(e.Now()) < time.Duration(len(clouds))*limit {
		w.Text("self-removal postponed: deadline")
		return []report.Reason{{Row: report.RowDeadline}}
	}
	var reasons []report.Reason
	if err := e.output("self_removal=true"); err != nil {
		w.Text("self-removal not started: self_removal=true could not be written")
		for _, cr := range clouds {
			reasons = append(reasons, report.Reason{Row: report.RowSelfRemoval, Cloud: cr.cloud})
		}
		return reasons
	}
	w.Text("self-removal started: self_removal=true written")
	for _, cr := range clouds {
		w.Text("cloud " + cr.cloud + ": self-removal")
		if !e.fits(limit) {
			w.Call("self-remove", "", 0, adapter.Call{Outcome: skippedOutcome}, 0)
			reasons = append(reasons, report.Reason{Row: report.RowDeadline},
				report.Reason{Row: report.RowSelfRemoval, Cloud: cr.cloud})
			continue
		}
		start := e.Now()
		sr := cr.a.SelfRemove(ctx)
		w.Call("self-remove", "", 0, sr.Call, e.Now().Sub(start))
		failed := sr.Outcome != adapter.OK
		for _, st := range sr.Steps {
			w.SelfRemovalStep(st.Name, st.Outcome, st.Code)
			failed = failed || st.Outcome != "ok"
		}
		if failed {
			reasons = append(reasons, report.Reason{Row: report.RowSelfRemoval, Cloud: cr.cloud})
		}
	}
	return reasons
}

// firstOfDay asks GitHub whether this run is the first since each start (3.9) and reports the calls. It returns,
// per start, whether the run counts as first, which it does whenever the check can't be made, and whether a call
// was skipped for the deadline.
func (e *Engine) firstOfDay(ctx context.Context, w *report.Writer, env ghapi.Env, sinces []time.Time) ([]bool, bool) {
	c := &ghapi.Checker{Env: env, Now: e.Now, Deadline: e.deadline}
	ans := c.Check(ctx, sinces)
	if ans.NotMade != "" {
		w.Text("first-of-day check not made: " + ans.NotMade)
	}
	for _, call := range ans.Calls {
		w.GitHubCall(call.What, call.Outcome, call.Duration)
	}
	return ans.Firsts, ans.Skipped
}

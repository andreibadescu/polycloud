// Package engine runs the cleanup core's commands over the adapters (docs/plans/cleanup-core.md 3.3 and 3.8 to
// 3.13): run (hourly, the wipe, self-removal and the run deadline), destroy, leftover, stack and check-inventory. It
// reaches adapters through the Adapter interface, so its tests can use an in-memory adapter.
package engine

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/contracts"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/schema"
)

// Adapter is one cloud's adapter (3.4).
type Adapter interface {
	Inventory(ctx context.Context, mode string) adapter.Inventory
	Delete(ctx context.Context, mode string, reqs []adapter.Request) adapter.Deletion
	SelfRemove(ctx context.Context) adapter.SelfRemoval
}

// Adapters finds a cloud's adapter.
type Adapters interface {
	Find(cloud string) (Adapter, bool)
}

// Processes finds the adapters as the executables cleanup-<cloud> in Dir, the core's own directory.
type Processes struct {
	Dir    string
	Root   string
	Schema *schema.Schema
	Opts   adapter.Options
}

// Find returns the cloud's adapter executable, if Dir holds one.
func (p Processes) Find(cloud string) (Adapter, bool) {
	path, ok := adapter.Find(p.Dir, cloud)
	if !ok {
		return nil, false
	}
	return &adapter.Process{Path: path, Root: p.Root, Schema: p.Schema, Opts: p.Opts}, true
}

// RunDeadline is how long after the core starts run's deadline falls: 5 minutes under its workflow step's limit
// (3.3, 3.17). No adapter or GitHub API call starts whose limit would end after it.
const RunDeadline = 45 * time.Minute

// Engine runs commands. Now is the clock: the real UTC clock in the binary, an injected one in tests.
type Engine struct {
	Setup    *contracts.Setup
	Adapters Adapters
	Now      func() time.Time
	Out      io.Writer       // stdout, the report
	Limits   adapter.Options // the adapters' call limits, which the run deadline counts with, and the line and output limits check-inventory reads its input with
	Deadline time.Time       // run's deadline: RunDeadline after the core started; other commands have none
	Outputs  io.Writer       // $GITHUB_OUTPUT, which only run writes to; nil when it isn't set

	deadline time.Time // the deadline in force: Deadline while run runs, else none
}

// The inventory modes (3.4): hourly makes no billed API call. The delete modes are hourly, wipe and destroy.
const (
	modeHourly  = "hourly"
	modeFull    = "full"
	modeWipe    = "wipe"
	modeDestroy = "destroy"
)

// skippedOutcome is a call that wasn't started because its limit would end after the run deadline.
const skippedOutcome = "skipped: deadline"

// fits reports whether a call with this limit, started now, ends by the deadline in force.
func (e *Engine) fits(limit time.Duration) bool {
	return e.deadline.IsZero() || !e.Now().Add(limit).After(e.deadline)
}

var errNoOutputs = errors.New("no outputs file")

// output appends `name=value` to $GITHUB_OUTPUT, in one write.
func (e *Engine) output(line string) error {
	if e.Outputs == nil {
		return errNoOutputs
	}
	data := []byte(line + "\n")
	n, err := e.Outputs.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	return err
}

func (e *Engine) grace() time.Duration {
	return time.Duration(e.Setup.Policy.GracePeriodHours) * time.Hour
}

// open finds a cloud's adapter and loads its contract. Without either the cloud fails: row 1 or 2 of 3.13.
func (e *Engine) open(w *report.Writer, c string) (Adapter, *contracts.Cleanup, []report.Reason) {
	a, ok := e.Adapters.Find(c)
	if !ok {
		w.NoAdapter(c)
		return nil, nil, []report.Reason{{Row: report.RowCloudList, Cloud: c}}
	}
	contract, problems := e.Setup.LoadCleanup(c)
	if problems != nil {
		w.ContractInvalid(c, problems)
		return nil, nil, []report.Reason{{Row: report.RowContract, Cloud: c}}
	}
	return a, contract, nil
}

// inventory runs an inventory call and reports it. A call the deadline doesn't leave room for isn't started: it
// ends skipped, with no records.
func (e *Engine) inventory(ctx context.Context, w *report.Writer, a Adapter, mode string) adapter.Inventory {
	if !e.fits(e.Limits.Limit(e.Limits.InventoryTimeout)) {
		inv := adapter.Inventory{Call: adapter.Call{Outcome: skippedOutcome, Reason: "deadline"}}
		w.Call("inventory", mode, 0, inv.Call, 0)
		return inv
	}
	start := e.Now()
	inv := a.Inventory(ctx, mode)
	w.Call("inventory", mode, 0, inv.Call, e.Now().Sub(start))
	w.Inventory(inv)
	return inv
}

// classify returns a record's class, with its marking decoded.
func (e *Engine) classify(r adapter.Record, c *contracts.Cleanup, now time.Time) classify.Result {
	m, marked := e.Setup.Marking.Check(r.Marking)
	return classify.Classify(r, c, m, marked, now, e.grace())
}

// candidate is a record to delete, with its class.
type candidate struct {
	rec adapter.Record
	res classify.Result
}

// stepResult is how one step's delete call left its candidates.
type stepResult struct {
	reasons []report.Reason
	pending int  // answered pending: still there, being deleted
	failed  int  // failed deletions, requests left unanswered included
	refused int  // unmarked records refused with a code the contract lists for their type: class 1 refused
	skipped bool // the call wasn't started for the run deadline; every candidate is still there
}

// held is how many candidates the step still holds after its call.
func (r stepResult) held() int { return r.pending + r.failed }

// deleteStep sends the candidates of one step in one delete call, reports each result, and returns how they ended
// with the reasons they give (3.10 step 2, 3.13): deleted, absent or pending on a class 3 or 4 record is a teardown
// missed (row 4); an error on an unmarked record whose code the contract lists for its type is a listed refusal (row
// 10), and the record is kept as refused; any other error, and a request left without a result, is a failed
// deletion (row 5). A call the deadline doesn't leave room for isn't started (row 12).
func (e *Engine) deleteStep(ctx context.Context, w *report.Writer, a Adapter, c string, contract *contracts.Cleanup,
	mode string, step int, cands []candidate) stepResult {
	var sr stepResult
	if !e.fits(e.Limits.Limit(e.Limits.DeleteTimeout)) {
		w.Call("delete", mode, step, adapter.Call{Outcome: skippedOutcome}, 0)
		sr.skipped = true
		sr.reasons = []report.Reason{{Row: report.RowDeadline}}
		return sr
	}
	reqs := make([]adapter.Request, len(cands))
	for i, cd := range cands {
		reqs[i] = adapter.Request{ID: cd.rec.ID, Type: cd.rec.Type, Region: cd.rec.Region, Step: step}
	}
	start := e.Now()
	del := a.Delete(ctx, mode, reqs)
	w.Call("delete", mode, step, del.Call, e.Now().Sub(start))
	for _, cd := range cands {
		who := report.Who(c, cd.rec, cd.res)
		res, ok := del.Results[cd.rec.ID]
		switch {
		case !ok:
			w.Delete(step, cd.rec, who, "adapter stopped", "")
			sr.failed++
			sr.reasons = append(sr.reasons, report.Reason{Row: report.RowDeletion, Cloud: c})
		case res.Outcome == "error":
			w.Delete(step, cd.rec, who, res.Outcome, res.Code)
			if !cd.res.Marked && contract.Refusals[cd.rec.Type][res.Code] {
				w.Kept("refused "+res.Code, c, cd.rec)
				sr.refused++
				sr.reasons = append(sr.reasons, report.Reason{Row: report.RowRefusal, Cloud: c})
			} else {
				sr.failed++
				sr.reasons = append(sr.reasons, report.Reason{Row: report.RowDeletion, Cloud: c})
			}
		default:
			w.Delete(step, cd.rec, who, res.Outcome, "")
			if res.Outcome == "pending" {
				sr.pending++
			}
			if cd.res.Class.Deleted() {
				sr.reasons = append(sr.reasons, report.Reason{Row: report.RowTeardown, Cloud: c})
			}
		}
	}
	return sr
}

// only keeps the reasons whose rows are listed: a command or a dry run fails only on some rows (3.12, 3.13).
func only(reasons []report.Reason, rows ...int) []report.Reason {
	var out []report.Reason
	for _, r := range reasons {
		for _, row := range rows {
			if r.Row == row {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

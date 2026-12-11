package engine

import (
	"context"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
)

// wipe runs the wipe's steps in one cloud whose adapter and contract are good (3.10), or destroy's (3.12, mode
// destroy): a full inventory; every record not in class 1 a candidate at its effective step; the steps in order, 1
// to 5 in a run (6 and 7 wait for self-removal) and 1 to 7 in destroy, each step's candidates not already deleting
// sent in one delete call; and a stop at the first step that still holds anything after its call (a pending result,
// a record with deleting: true, or a failed deletion), so later steps wait for a later run. With deletion off or in a
// dry run it sends nothing and prints every candidate it would send, in step order.
//
// It returns the reasons, whether the cloud is empty (3.10: complete inventory, deletion on, not dry, no record
// deleting, no call skipped, and every candidate at steps 1 to 5 refused with a listed code), and whether something
// is still pending or deleting, which destroy turns into exit 3.
func (e *Engine) wipe(ctx context.Context, w *report.Writer, cr *cloudRun, mode string, dry bool) ([]report.Reason, bool, bool) {
	c, contract := cr.cloud, cr.contract
	last := 5
	if mode == modeDestroy {
		last = 7
	}
	inv := e.inventory(ctx, w, cr.a, modeFull)
	switch inv.Outcome {
	case adapter.OK:
	case skippedOutcome:
		return []report.Reason{{Row: report.RowDeadline}}, false, false
	default:
		return []report.Reason{{Row: report.RowInventory, Cloud: c}}, false, false
	}
	now := e.Now()
	counts := report.Counts{}
	steps := make([][]candidate, last+1)
	candidates := 0          // every record not in class 1, steps 6 and 7 included
	var deletingOthers []int // the effective steps of records already deleting that aren't sent at all
	for _, r := range inv.Records {
		res := e.classify(r, contract, now)
		counts.Add(res.Class, r.Type, r.Region)
		step := classify.EffectiveStep(r, res)
		switch res.Class {
		case classify.Excluded:
			w.Kept("excluded "+res.Rule, c, r)
		case classify.NotLab:
			w.Kept("not-lab", c, r)
		default:
			candidates++
			if step <= last {
				steps[step] = append(steps[step], candidate{r, res})
				continue
			}
		}
		if r.Deleting {
			deletingOthers = append(deletingOthers, step)
		}
	}

	if !contract.DeleteEnabled || dry {
		for s := 1; s <= last; s++ {
			for _, cd := range steps[s] {
				if !cd.rec.Deleting {
					w.WouldDelete(s, cd.rec, report.Who(c, cd.rec, cd.res))
				}
			}
		}
		w.Counts(counts)
		// The wipe can't finish in a cloud with deletion off that holds a candidate; destroy fails on deletion off.
		if !contract.DeleteEnabled && !dry && (mode == modeDestroy || candidates > 0) {
			return []report.Reason{{Row: report.RowDeletionOff, Cloud: c}}, false, false
		}
		return nil, false, false
	}

	var reasons []report.Reason
	refused := make([]int, last+1)
	pending, skipped := false, false
	for s := 1; s <= last; s++ {
		var send []candidate
		held := 0
		for _, cd := range steps[s] {
			if cd.rec.Deleting {
				held++
				pending = true
			} else {
				send = append(send, cd)
			}
		}
		if len(send) > 0 {
			sr := e.deleteStep(ctx, w, cr.a, c, contract, mode, s, send)
			reasons = append(reasons, sr.reasons...)
			refused[s] = sr.refused
			held += sr.held()
			pending = pending || sr.pending > 0
			if sr.skipped {
				skipped = true
				break
			}
		}
		if held > 0 {
			break
		}
	}
	w.Counts(counts)

	// What this run's inventory found that keeps the cloud from being empty, and the lowest step among it.
	left, lowest := 0, 0
	note := func(step, n int) {
		if n > 0 {
			left += n
			if lowest == 0 || step < lowest {
				lowest = step
			}
		}
	}
	for s := 1; s <= last; s++ {
		note(s, len(steps[s])-refused[s])
	}
	for _, s := range deletingOthers {
		note(s, 1)
	}
	empty := left == 0 && !skipped
	if mode == modeWipe {
		w.Empty(left, lowest)
	}
	return reasons, empty, pending
}

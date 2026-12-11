package engine

import (
	"context"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
)

// DestroyOptions are destroy's inputs, checked by the command line (3.3).
type DestroyOptions struct {
	Clouds []string // --clouds, sorted, at least one
	DryRun bool     // --dry-run: the same inventories and decisions, no delete call
}

// Exit code of destroy (3.3).
const exitPending = 3

// The rows destroy fails on, and destroy --dry-run (3.3, 3.12).
var (
	destroyRows       = []int{report.RowCloudList, report.RowContract, report.RowInventory, report.RowDeletion, report.RowDeletionOff}
	destroyDryRunRows = []int{report.RowCloudList, report.RowContract, report.RowInventory}
)

// Destroy is `cleanup destroy` (3.12, REPO-8): a full inventory of each cloud, then the wipe's steps with 1 to 7 all
// sent to delete --mode destroy, the same stop at the first blocking step, the same refusal rule and the same switch:
// a cloud with deletion off deletes nothing and fails. No self-removal and no $GITHUB_OUTPUT, and no deadline. It
// returns 0 when every step's candidates were deleted, absent or refused with a listed code; 3 when something is
// pending or still deleting and nothing failed, so it is called again; 1 on a failure of rows 1, 2, 3, 5 or 6. With
// --dry-run, 1 only on rows 1 to 3, else 0, never 3.
func (e *Engine) Destroy(ctx context.Context, o DestroyOptions) int {
	w := report.New(e.Out)
	w.Header(report.Header{Command: "destroy", At: e.Now(), Mode: modeDestroy})
	var reasons []report.Reason
	pending := false
	for _, c := range o.Clouds {
		cr := &cloudRun{cloud: c}
		var rs []report.Reason
		if cr.a, cr.contract, rs = e.open(w, c); cr.a == nil {
			reasons = append(reasons, rs...)
			continue
		}
		w.Mode(c, modeDestroy, cr.contract.DeleteEnabled, o.DryRun)
		rs, _, p := e.wipe(ctx, w, cr, modeDestroy, o.DryRun)
		reasons = append(reasons, rs...)
		pending = pending || p
	}
	if o.DryRun {
		reasons = only(reasons, destroyDryRunRows...)
	} else {
		reasons = only(reasons, destroyRows...)
	}
	w.Result(reasons)
	switch {
	case len(reasons) > 0:
		return 1
	case pending && !o.DryRun:
		return exitPending
	}
	return 0
}

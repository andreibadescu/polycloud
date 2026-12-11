package engine

import (
	"context"
	"fmt"

	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/adapter"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/classify"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/marking"
	"github.com/andreibadescu/polycloud/tools/cleanup/core/internal/report"
)

// LeftoverOptions are leftover's inputs, checked by the command line (3.3): exactly one of Session and All.
type LeftoverOptions struct {
	Clouds  []string // --clouds, sorted, at least one
	Session string   // --session
	All     bool     // --all
	Out     string   // --out, leftover.json
}

// Exit codes of leftover and stack (3.3).
const (
	exitLeftovers  = 1
	exitCarried    = 3
	exitIncomplete = 4
)

// Leftover is `cleanup leftover` (3.12). With --session, an hourly inventory of each cloud: it reports, and fails
// on, every non-excluded record lab-marked with that session and every unmarked, non-excluded record of a billable
// type, in any region. With --all, a full inventory: it reports, and fails on, every non-excluded lab-marked record,
// and reports every unmarked non-excluded record without failing on it. It writes leftover.json to --out. A cloud
// without an adapter, with an invalid contract or a failed inventory makes the check incomplete (exit 4), unless
// leftovers were found elsewhere (exit 1). It never deletes anything.
func (e *Engine) Leftover(ctx context.Context, o LeftoverOptions) int {
	w := report.New(e.Out)
	now := e.Now()
	w.Header(report.Header{Command: "leftover", At: now, Mode: "leftover"})
	mode := modeHourly
	if o.All {
		mode = modeFull
	}
	doc := report.Leftover{Version: 1, Kind: "leftover", Session: o.Session, All: o.All,
		CheckedAt: now.UTC().Format(adapter.TimeLayout)}
	found, incomplete := false, false
	for _, c := range o.Clouds {
		lc := report.LeftoverCloud{Provider: c, Inventory: "failed", Lab: []report.LabObject{},
			Unmarked: []report.Unmarked{}, Counts: []report.Count{}}
		cloudFound, ok := e.leftoverCloud(ctx, w, c, mode, o, &lc)
		found = found || cloudFound
		incomplete = incomplete || !ok
		doc.Clouds = append(doc.Clouds, lc)
	}
	code := 0
	doc.Result = "clean"
	switch {
	case found:
		code, doc.Result = exitLeftovers, "leftovers"
	case incomplete:
		code, doc.Result = exitIncomplete, "incomplete"
	}
	if err := report.WriteLeftover(o.Out, doc); err != nil {
		w.Text("leftover.json not written")
		if code == 0 {
			code, doc.Result = exitIncomplete, "incomplete"
		}
	}
	w.Text("cleanup: leftover " + doc.Result)
	return code
}

// leftoverCloud checks one cloud into lc. It returns whether it found leftovers, and whether its check completed.
func (e *Engine) leftoverCloud(ctx context.Context, w *report.Writer, c, mode string, o LeftoverOptions,
	lc *report.LeftoverCloud) (bool, bool) {
	a, contract, _ := e.open(w, c)
	if a == nil {
		return false, false
	}
	w.Mode(c, "leftover", contract.DeleteEnabled, false)
	inv := e.inventory(ctx, w, a, mode)
	if inv.Outcome != adapter.OK {
		return false, false
	}
	lc.Inventory = "complete"
	now := e.Now()
	counts := report.Counts{}
	found := false
	for _, r := range inv.Records {
		res := e.classify(r, contract, now)
		counts.Add(res.Class, r.Type, r.Region)
		billable := contract.BillableTypes[r.Type]
		switch {
		case res.Class == classify.Excluded:
		case res.Marked && (o.All || res.Marking.Session == o.Session):
			found = true
			w.LeftoverLab(c, r, res.Marking)
			lc.Lab = append(lc.Lab, labObject(c, r, res.Marking))
		case !res.Marked && o.All:
			w.ReportedUnmarked(c, r, billable)
			lc.Unmarked = append(lc.Unmarked, report.Unmarked{Type: r.Type, Region: r.Region,
				Hash: report.Hash(c, r.ID), Billable: billable})
		case !res.Marked && billable:
			found = true
			w.LeftoverUnmarked(c, r)
			lc.Unmarked = append(lc.Unmarked, report.Unmarked{Type: r.Type, Region: r.Region,
				Hash: report.Hash(c, r.ID), Billable: true})
		}
	}
	w.Counts(counts)
	lc.Counts = counts.Sorted()
	return found, true
}

func labObject(c string, r adapter.Record, m marking.Marking) report.LabObject {
	o := report.LabObject{Type: r.Type, Region: r.Region, Hash: report.Hash(c, r.ID), Site: m.Site,
		Session: m.Session, Expires: m.Expires}
	if report.PrintableName(r.Name) {
		name := r.Name
		o.Name = &name
	}
	return o
}

// Stack is `cleanup stack` (3.12): an hourly inventory of the cloud, counting the non-excluded lab-marked records
// whose stack is the instance (the decoded <site>-<stack> for name-marked ones). Exit 0 for none, 3 for some, 4 when
// the check couldn't complete. It never deletes anything.
func (e *Engine) Stack(ctx context.Context, cloud, instance string) int {
	w := report.New(e.Out)
	w.Header(report.Header{Command: "stack", At: e.Now(), Mode: "stack"})
	a, contract, _ := e.open(w, cloud)
	if a == nil {
		w.Text("cleanup: stack check incomplete")
		return exitIncomplete
	}
	w.Mode(cloud, "stack", contract.DeleteEnabled, false)
	inv := e.inventory(ctx, w, a, modeHourly)
	if inv.Outcome != adapter.OK {
		w.Text("cleanup: stack check incomplete")
		return exitIncomplete
	}
	now := e.Now()
	n := 0
	for _, r := range inv.Records {
		res := e.classify(r, contract, now)
		if res.Class == classify.Excluded || !res.Marked || res.Marking.Stack != instance {
			continue
		}
		n++
		w.StackObject(cloud, r, res.Marking)
	}
	if n == 0 {
		w.Text("cleanup: stack clear")
		return 0
	}
	w.Text(fmt.Sprintf("cleanup: stack carried by %d objects", n))
	return exitCarried
}
